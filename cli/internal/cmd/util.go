package cmd

import (
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

func unitLabel(u orchestrator.Unit) string {
	if u.IsBook() {
		return fmt.Sprintf("book %s (%s)", u.Book, u.Path)
	}
	return "feature " + u.Path
}
