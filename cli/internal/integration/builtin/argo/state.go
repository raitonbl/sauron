package argo

import "github.com/delfimarime/hecate/cli/internal/integration/provider/undo"

// State is what the Argo engine of one scenario keeps beyond the shared State: the
// undo of the workflows it submitted.
type State struct {
	undo undo.Stack
}
