package provider

import "github.com/delfimarime/hecate/plugin-sdk/step"

// RepositoryState is the State a scenario's repository sees.
type RepositoryState interface {
	// WithGitRef records what the repository worked on.
	WithGitRef(ref step.GitRef) error
}

// EngineState is the State a scenario's engine sees.
type EngineState interface {
	// GitRef returns what the repository worked on, and false before it recorded any.
	GitRef() (step.GitRef, bool)
	// WithWorkflow records the workflow the last action started or caused.
	WithWorkflow(w step.Workflow) error
}

// CIState is the State of a repository's own CI, which is both the repository and the
// engine of its scenario.
type CIState interface {
	RepositoryState
	EngineState
}
