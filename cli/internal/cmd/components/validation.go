package components

import (
	"fmt"
	"io"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

var oneLine = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// WriteValidation prints the state word, then one line per problem: "<path>:<line> <TYPE> <reason>",
// or "<path> <TYPE> <reason>" when the problem has no line.
func WriteValidation(w io.Writer, r *usecase.ValidateResult) error {
	var b strings.Builder
	b.WriteString(r.State + "\n")
	for _, f := range r.Feature {
		for _, p := range f.Problem {
			b.WriteString(f.Path)
			if p.Line > 0 {
				fmt.Fprintf(&b, ":%d", p.Line)
			}
			fmt.Fprintf(&b, " %s %s\n", p.Type, oneLine.Replace(p.Reason))
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("print validation: %w", err)
	}
	return nil
}
