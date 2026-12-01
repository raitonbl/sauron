package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// cli/api/<kind>/<version>/ holds each exported document's JSON Schema.
const exportAPIVersion = "sauron.raitonbl.github.io/v1alpha1"

func newExportCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "export",
		Short: "Write a document to a file, or to the standard output without one",
	}
	c.AddCommand(newExportVocabularyCmd(build), newExportCommandsCmd(build), newExportConfigurationCmd(build))
	return c
}

type exportMetadata struct {
	CLI exportCLI `json:"cli" yaml:"cli"`
}

type exportCLI struct {
	Version string `json:"version" yaml:"version"`
	Hash    string `json:"hash"    yaml:"hash"`
}

func newExportMetadata(build config.BuildInfo) exportMetadata {
	return exportMetadata{CLI: exportCLI{Version: build.Version, Hash: build.Hash}}
}

// Writes doc to path, or to out without one. A missing folder is not created.
func writeExport(out io.Writer, name string, doc []byte, path string) error {
	if path == "" {
		if _, err := out.Write(doc); err != nil {
			return fmt.Errorf("print %s: %w", name, err)
		}
		return nil
	}
	if err := os.WriteFile(path, doc, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// The optional path argument of an export command.
func exportPath(args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	return ""
}
