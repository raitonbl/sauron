package components

import (
	"fmt"
	"io"
	"strings"

	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var oneLine = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

// After the state word, one line per problem: "<path>[:<line>] <TYPE> <reason>".
func WriteValidation(w io.Writer, r *executionusecase.ValidateResult) error {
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
