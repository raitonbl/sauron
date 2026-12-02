package cmd

import (
	"bytes"
	"io"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func newExportConfigurationCmd(build config.BuildInfo) *cobra.Command {
	var format string
	c := &cobra.Command{
		Use:   "configuration [path]",
		Short: "Write every configuration key, with its type, default and environment variable, as JSON or YAML",
		Long: `Write every configuration key, with its type, default and environment variable, to path, or to
the standard output when no path is given. A missing folder is not created. It reads no configuration,
and a secret key never has a default.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := appusecase.CheckDocumentFormat(format); err != nil {
				return err
			}
			return exportConfiguration(c.OutOrStdout(), build, format, exportPath(args))
		},
	}
	bindFormat(c.Flags(), &format)
	return c
}

// The keys come from the configuration's declaration, never from a loaded one, so no secret value can
// reach the document.
func exportConfiguration(out io.Writer, build config.BuildInfo, format, path string) error {
	doc := configurationKeysDocument{
		APIVersion: exportAPIVersion,
		Kind:       "ConfigurationKeys",
		Metadata:   newExportMetadata(build),
		Spec:       configurationKeysSpec{Keys: config.Keys(build.EnvPrefix())},
	}
	var b bytes.Buffer
	if err := appusecase.EncodeDocument(&b, doc, format); err != nil {
		return asFailure(err)
	}
	return asFailure(writeExport(out, "configuration", b.Bytes(), path))
}

type configurationKeysDocument struct {
	APIVersion string                `json:"apiVersion" yaml:"apiVersion"`
	Kind       string                `json:"kind"       yaml:"kind"`
	Metadata   exportMetadata        `json:"metadata"   yaml:"metadata"`
	Spec       configurationKeysSpec `json:"spec"       yaml:"spec"`
}

type configurationKeysSpec struct {
	Keys []config.Key `json:"keys" yaml:"keys"`
}
