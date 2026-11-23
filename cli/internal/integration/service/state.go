package service

import "github.com/delfimarime/sauron/plugin-sdk/step"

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

// FileState is the State's scenario files a built-in tool sees.
type FileState interface {
	// Dir is the scenario's folder, set before its first step.
	Dir() string
	GetFile(name string) (string, error)
	// SetFile names the file at path, which is written first.
	SetFile(name, path string) error
}

// ValueState is the State's values a built-in tool writes.
type ValueState interface {
	Set(key string, value any) error
}
