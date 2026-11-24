package service

import "github.com/delfimarime/sauron/plugin-sdk/step"

type RepositoryState interface {
	WithGitRef(ref step.GitRef) error
}

// Folder is the scenario's folder, set before its first step.
type Folder interface {
	Dir() string
}

type EngineState interface {
	// The engine writes the job logs it reads to the folder.
	Folder
	// GitRef is false before the repository recorded any.
	GitRef() (step.GitRef, bool)
	WithWorkflow(w step.Workflow) error
}

type CIState interface {
	RepositoryState
	EngineState
}

type FileState interface {
	Folder
	GetFile(name string) (string, error)
	// SetFile names the file at path, which is written first.
	SetFile(name, path string) error
}

type ValueState interface {
	Set(key string, value any) error
}
