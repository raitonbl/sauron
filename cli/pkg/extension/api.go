package extension

import (
	"context"
	"io"
)

type Factory interface {
	New(ConfigureRequest) (Extension, error)
	Capabilities(ctx context.Context) ([]Expression, error)
}

type Extension interface {
	io.Closer
	Execute(ctx context.Context, req CheckRequest) (*CheckResult, error)
}

type Request interface {
	Scenario() string
}

// Description is what an extension contributes to the vocabulary.
type Description struct {
	Name        string
	Expressions []Expression
}

// Expression maps one Gherkin sentence pattern to the operation that checks it.
type Expression struct {
	Pattern   string
	Operation string
}

// ConfigureRequest carries the extension's settings. Where they come from in the
// CLI configuration is decided with the first extension.
type ConfigureRequest struct {
	Settings map[string]any
}

// CheckRequest is one sentence to evaluate.
type CheckRequest struct {
	Operation string
	// Arguments are the values the pattern captured, dynamic values already filled in.
	Arguments []string
	// Values are the scenario's dynamic values the extension may read.
	Values map[string]string
}

// CheckResult is the answer to one check.
type CheckResult struct {
	Outcome Outcome
	Message string
	// Values are added to .Execution.Values under the extension's name.
	Values map[string]string
}

// CleanupRequest names the scenario whose side effects to remove.
type CleanupRequest struct {
	Scenario string
}
