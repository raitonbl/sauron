package usecase

import (
	"context"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type RunRequest struct {
	// ID and Name may be empty: the run then makes its own id.
	ID        string
	Name      string
	Path      string
	ReportDir string
	// Monitor and Drain may be nil.
	Monitor service.Monitor
	Drain   <-chan struct{}
}

type RunResult = service.ExecutionResult

type runUseCase struct {
	executions service.ExecutionService
	plugins    plugin.Descriptors
	cfg        config.Configuration
}

func NewRunUseCase(executions service.ExecutionService, plugins plugin.Descriptors, cfg config.Configuration) UseCase[RunRequest, *RunResult] {
	return &runUseCase{executions: executions, plugins: plugins, cfg: cfg}
}

// Execute returns what ran together with the run's error.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (*RunResult, error) {
	plan := service.ExecutionPlan{ID: req.ID, Name: req.Name, Path: req.Path, ReportDir: req.ReportDir, Monitor: req.Monitor, Drain: req.Drain, Plugins: u.reportedPlugins()}
	result, err := u.executions.Run(ctx, plan)
	if err != nil {
		return result, fmt.Errorf("run: %w", err)
	}
	return result, nil
}

// reportedPlugins reads the descriptors on each run, once the plugins have started.
func (u *runUseCase) reportedPlugins() []service.ReportedPlugin {
	var out []service.ReportedPlugin
	for _, d := range u.plugins() {
		out = append(out, service.ReportedPlugin{Alias: d.Alias, Name: d.Name, Version: d.Version, File: u.cfg.Plugins[d.Alias].File})
	}
	return out
}
