package extension

import "context"

// Extension adds Then sentences that check a workflow's side effects on other
// systems. Draft: the gRPC contract is derived from it.
type Extension interface {
	// Describe returns the extension's Gherkin expressions and the operation each one
	// calls. Hecate calls it before any scenario runs, to build the closed vocabulary.
	Describe(ctx context.Context) (Description, error)
	// Configure receives the extension's settings before any scenario runs.
	Configure(ctx context.Context, req ConfigureRequest) error
	// Check evaluates one sentence once; the engine repeats it until it holds, fails
	// for good or its time runs out.
	Check(ctx context.Context, req CheckRequest) (*CheckResult, error)
	// Cleanup removes the side effects a scenario checked, when cleanup is enabled.
	Cleanup(ctx context.Context, req CleanupRequest) error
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
