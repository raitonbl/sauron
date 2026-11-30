package cmd

import (
	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func bindFormat(flags *pflag.FlagSet, format *string) {
	flags.StringVar(format, "format", usecase.DocumentFormatJSON, "format of the document: json or yaml")
}
