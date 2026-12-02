package cmd

import (
	"github.com/spf13/pflag"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func bindFormat(flags *pflag.FlagSet, format *string) {
	flags.StringVar(format, "format", appusecase.DocumentFormatJSON, "format of the document: json or yaml")
}
