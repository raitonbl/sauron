package cmd

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// -o, -q, -v and --no-color: how much a command prints, and how.
type outputFlags struct {
	output  string
	quiet   bool
	verbose bool
	noColor bool
}

// Binds -o only for a command that prints in more than one format.
func (f *outputFlags) bind(flags *pflag.FlagSet, formats ...components.Format) {
	if len(formats) > 1 {
		names := make([]string, len(formats))
		for i, format := range formats {
			names[i] = string(format)
		}
		flags.StringVarP(&f.output, "output", "o", string(formats[0]), "the output format: "+strings.Join(names, ", "))
	}
	flags.BoolVarP(&f.quiet, "quiet", "q", false, "print nothing but errors")
	flags.BoolVarP(&f.verbose, "verbose", "v", false, "print more: the server asked, on the error output")
	flags.BoolVar(&f.noColor, "no-color", false, "words only, no colour (NO_COLOR does the same)")
}

// The format -o names, refused unless the command prints it: a usage error.
func (f outputFlags) format(formats ...components.Format) (components.Format, error) {
	if f.output == "" {
		return formats[0], nil
	}
	format, err := components.ParseFormat(f.output)
	if err != nil {
		return "", err
	}
	if !slices.Contains(formats, format) {
		names := make([]string, len(formats))
		for i, format := range formats {
			names[i] = string(format)
		}
		return "", fmt.Errorf("-o %s: this command prints %s", format, strings.Join(names, ", "))
	}
	return format, nil
}

// Where the result goes: nowhere with -q.
func (f outputFlags) writer(out io.Writer) io.Writer {
	if f.quiet {
		return io.Discard
	}
	return out
}
