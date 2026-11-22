package runtime

import (
	"github.com/delfimarime/hecate/cli/internal/app/config"
)

// RunContext is what dynamic values read of the run: the same for each of its scenarios.
type RunContext struct {
	// Parameters are the test parameters given on the command line.
	Parameters map[string]string
	// Configuration is the CLI configuration, without credentials.
	Configuration map[string]any
	Repository    Repository
	Engine        Engine
}

// Repository is the Git host of the run.
type Repository struct {
	Kind string
	URL  string
}

// Engine is the workflow engine of the run. Namespace is set for Argo Workflows only.
type Engine struct {
	Name      string
	Kind      string
	URL       string
	Namespace string
}

// NewRunContext is the run's context. Its configuration holds no credential: no token,
// and no plugin settings, which may hold some.
func NewRunContext(cfg config.Configuration) RunContext {
	rc := RunContext{
		Parameters:    cfg.Parameters,
		Configuration: cfg.Public(),
		Repository:    Repository{Kind: cfg.Repository.Kind, URL: cfg.Repository.URL},
		Engine:        Engine{Name: cfg.EngineName},
	}
	if e, ok := cfg.Engine(); ok {
		rc.Engine.Kind, rc.Engine.URL, rc.Engine.Namespace = e.Kind, e.URL, e.Namespace
		if e.IsRepository() {
			rc.Engine.Kind, rc.Engine.URL = cfg.Repository.Kind, cfg.Repository.URL
		}
	}
	return rc
}
