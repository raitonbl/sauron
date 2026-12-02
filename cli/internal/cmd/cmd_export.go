package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

// cli/api/<kind>/<version>/ holds each exported document's JSON Schema.
const exportAPIVersion = "sauron.raitonbl.github.io/v1"

func newExportCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "export",
		Short: "Write a document to a file, or to the standard output without one",
	}
	c.AddCommand(newExportVocabularyCmd(build), newExportCommandsCmd(build), newExportConfigurationCmd(build))
	return c
}

// Every exported document's envelope; Spec is its kind's.
type exportDocument[S any] struct {
	APIVersion string         `json:"apiVersion" yaml:"apiVersion"`
	Kind       string         `json:"kind"       yaml:"kind"`
	Metadata   exportMetadata `json:"metadata"   yaml:"metadata"`
	Spec       S              `json:"spec"       yaml:"spec"`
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

// Encodes doc whole before writing it, so a failed encode writes nothing.
func encodeExport(out io.Writer, name string, doc any, format, path string) error {
	b, err := appusecase.EncodeDocument(doc, format)
	if err != nil {
		return asFailure(err)
	}
	return asFailure(writeExport(out, name, b, path))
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
