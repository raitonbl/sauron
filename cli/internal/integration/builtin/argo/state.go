package argo

import "github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"

// State is what the Argo engine of one scenario keeps beyond the shared State: the
// undo of the workflows it submitted.
type State struct {
	undo lifecycle.Undo
}
