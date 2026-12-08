package runtime

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type RunContext struct {
	// The values of the scenarios with no preset.
	Parameters map[string]string
	// By preset name, the values of the scenarios tagged with it.
	PresetParameters map[string]map[string]string
	Configuration    map[string]any
	Repository       Repository
	Engine           Engine
	// The execution's date, cfg's pinned one; every scenario of it sees the same date.
	Date time.Time
	// The URL of each http.servers entry, by name; never its security.
	HTTPServers map[string]string
}

type Repository struct {
	Kind string
	URL  string
}

// Workflow engine of the run. Namespace is set for Argo Workflows only.
type Engine struct {
	Name      string
	Kind      string
	URL       string
	Namespace string
}

// The values a scenario with preset reads; "" for none.
func (rc RunContext) ParametersOf(preset string) map[string]string {
	if preset == "" {
		return rc.Parameters
	}
	return rc.PresetParameters[preset]
}

// The configuration holds no credential: no token, and no plugin settings, which may hold some.
// It reads the clock only when cfg pins no date.
func NewRunContext(cfg config.Configuration) RunContext {
	rc := RunContext{
		Parameters:       cfg.Parameters,
		PresetParameters: cfg.PresetParameters,
		Configuration:    cfg.PublicWithEmpty(),
		Repository:       Repository{Kind: cfg.Repository.Kind, URL: cfg.Repository.URL},
		Engine:           Engine{Name: cfg.EngineName},
		Date:             cfg.Date.UTC(),
		HTTPServers:      make(map[string]string, len(cfg.HTTP.Servers)),
	}
	if cfg.Date.IsZero() {
		rc.Date = time.Now().UTC()
	}
	for name, s := range cfg.HTTP.Servers {
		rc.HTTPServers[name] = s.URL
	}
	if e, ok := cfg.Engine(); ok {
		rc.Engine.Kind, rc.Engine.URL, rc.Engine.Namespace = e.Kind, e.URL, e.Namespace
		if e.IsRepositoryCI() {
			rc.Engine.Kind, rc.Engine.URL = cfg.Repository.Kind, cfg.Repository.URL
		}
	}
	return rc
}
