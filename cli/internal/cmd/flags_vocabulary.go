package cmd

import (
	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func bindVocabularyFormat(flags *pflag.FlagSet, format *string) {
	flags.StringVar(format, "format", usecase.VocabularyFormatJSON, "format of the vocabulary: json or yaml")
}
