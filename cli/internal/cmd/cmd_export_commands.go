package cmd

import (
	"bytes"
	"io"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func newExportCommandsCmd(build config.BuildInfo) *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:   "commands [path]",
		Short: "Write every command, with its synopsis, help and flags, as JSON or YAML",
		Long: `Write every command the help lists, with its synopsis, help and flags, to path, or to the
standard output when no path is given. A missing folder is not created.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := appusecase.CheckDocumentFormat(format); err != nil {
				return err
			}
			return exportCommands(c.OutOrStdout(), c.Root(), build, format, exportPath(args))
		},
	}
	bindFormat(c.Flags(), &format)
	return c
}

func exportCommands(out io.Writer, root *cobra.Command, build config.BuildInfo, format, path string) error {
	var b bytes.Buffer
	if err := appusecase.EncodeDocument(&b, newCommandsDocument(root, build), format); err != nil {
		return asFailure(err)
	}
	return asFailure(writeExport(out, "commands", b.Bytes(), path))
}

type commandsDocument struct {
	APIVersion string         `json:"apiVersion" yaml:"apiVersion"`
	Kind       string         `json:"kind"       yaml:"kind"`
	Metadata   exportMetadata `json:"metadata"   yaml:"metadata"`
	Spec       commandsSpec   `json:"spec"       yaml:"spec"`
}

type commandsSpec struct {
	Commands []commandEntry `json:"commands" yaml:"commands"`
}

type commandEntry struct {
	Path           string      `json:"path"           yaml:"path"`
	Synopsis       string      `json:"synopsis"       yaml:"synopsis"`
	Short          string      `json:"short"          yaml:"short"`
	Long           string      `json:"long,omitempty" yaml:"long,omitempty"`
	Flags          []flagEntry `json:"flags"          yaml:"flags"`
	InheritedFlags []flagEntry `json:"inheritedFlags" yaml:"inheritedFlags"`
}

type flagEntry struct {
	Name      string `json:"name"                yaml:"name"`
	Shorthand string `json:"shorthand,omitempty" yaml:"shorthand,omitempty"`
	Type      string `json:"type"                yaml:"type"`
	Default   string `json:"default,omitempty"   yaml:"default,omitempty"`
	Usage     string `json:"usage"               yaml:"usage"`
}

// The root, then the commands its help lists, depth first, each one's children by name.
func newCommandsDocument(root *cobra.Command, build config.BuildInfo) commandsDocument {
	return commandsDocument{
		APIVersion: exportAPIVersion,
		Kind:       "Commands",
		Metadata:   newExportMetadata(build),
		Spec:       commandsSpec{Commands: appendCommandEntries(nil, root)},
	}
}

func appendCommandEntries(entries []commandEntry, c *cobra.Command) []commandEntry {
	entries = append(entries, newCommandEntry(c))
	for _, child := range c.Commands() {
		if child.IsAvailableCommand() {
			entries = appendCommandEntries(entries, child)
		}
	}
	return entries
}

// The help flag is added to every command first, as cobra adds it only to the one it runs, so that
// every synopsis reads the same whichever command wrote the document. The flags are read before the
// synopsis: reading them merges the inherited ones, which the synopsis counts.
func newCommandEntry(c *cobra.Command) commandEntry {
	c.InitDefaultHelpFlag()
	flags, inherited := flagEntries(c.LocalFlags()), flagEntries(c.InheritedFlags())
	return commandEntry{
		Path:           c.CommandPath(),
		Synopsis:       c.UseLine(),
		Short:          c.Short,
		Long:           c.Long,
		Flags:          flags,
		InheritedFlags: inherited,
	}
}

// By name, without help. A default is the declared one (DefValue), never the value parsed since.
func flagEntries(set *pflag.FlagSet) []flagEntry {
	entries := []flagEntry{}
	set.VisitAll(func(f *pflag.Flag) {
		if f.Name == "help" {
			return
		}
		e := flagEntry{Name: f.Name, Shorthand: f.Shorthand, Type: f.Value.Type(), Usage: f.Usage}
		if f.DefValue != "[]" {
			e.Default = f.DefValue
		}
		entries = append(entries, e)
	})
	return entries
}
