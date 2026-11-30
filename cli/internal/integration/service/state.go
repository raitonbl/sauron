package service

import "github.com/raitonbl/sauron/plugin-sdk/step"

type RepositoryState interface {
	SetGitRef(ref step.GitRef) error
}

type ScenarioFolder interface {
	Dir() string
}

type EngineState interface {
	// The engine writes the job logs it reads to the folder.
	ScenarioFolder
	GitRef() (step.GitRef, bool)
	SetWorkflow(w step.Workflow) error
}

type CIState interface {
	RepositoryState
	EngineState
}

type FileState interface {
	ScenarioFolder
	GetFile(name string) (string, error)
	// The file at path must be written first.
	SetFile(name, path string) error
}

type ValueState interface {
	Set(key string, value any) error
}
