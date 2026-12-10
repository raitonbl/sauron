package usecase

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type RunRequest struct {
	// What the run reads, already open: cmd closes it, and so does the execution once its run ends.
	Source *service.ProjectSource
	// As shown and reported: the path or the URI as given.
	Path string
	// As model.ParseSelection takes them.
	Scenario []string
	// The execution's name; "" names it after the project, else after the path's last element.
	Name            string
	ReportDirectory string
	// Nil means the run never drains.
	Drain     <-chan struct{}
	Observers []service.Observer
}

// ExecutionID is set once the execution is scheduled.
type RunResult struct {
	ExecutionID string
	FinalState  model.ExecutionState
}

const runRefused = "the run cannot start"

var errNoSource = errors.New("run: no project source")

type runUseCase struct {
	executions          service.ExecutionService
	reader              projectReader
	cfg                 config.Configuration
	submitToAppPondPool func(task func()) error
}

type runUseCaseParams struct {
	fx.In
	Executions  service.ExecutionService
	Parser      service.FeatureParser
	Discovery   service.DiscoveryService
	Cfg         config.Configuration
	AppPondPool pond.Pool `name:"appPondPool"`
}

func newRunUseCase(in runUseCaseParams) appusecase.UseCase[RunRequest, RunResult] {
	return &runUseCase{executions: in.Executions, reader: projectReader{parser: in.Parser, discovery: in.Discovery}, cfg: in.Cfg, submitToAppPondPool: in.AppPondPool.Go}
}

// Returns only once the execution has ended, even when ctx ends first: ctx cancels the execution, it does not abandon it.
// A project's parameters are checked first, the configuration holding their values (model.Project.ParameterValues):
// a refused one starts no execution. Nothing is kept in Sauron's home: the command line's graph has no store.
func (u *runUseCase) Execute(ctx context.Context, req RunRequest) (RunResult, error) {
	if req.Source == nil {
		return RunResult{}, errNoSource
	}
	if err := u.checkParameters(ctx, req); err != nil {
		return RunResult{}, err
	}
	snapshot, err := u.executions.Schedule(ctx, service.ExecutionSpec{
		Name:      u.executionName(req),
		Path:      req.Path,
		Project:   req.Source.Name,
		Commit:    req.Source.Commit,
		Ref:       req.Source.Ref,
		Scenarios: req.Scenario,
		Open: func(context.Context, string) (*service.ProjectSource, error) {
			return req.Source, nil
		},
		ReportDirectory:    req.ReportDirectory,
		Parameters:         u.cfg.Parameters,
		PresetParameters:   u.cfg.PresetParameters,
		Date:               u.cfg.Date,
		MaximumConcurrency: u.cfg.Concurrency,
		Observers:          req.Observers,
	})
	if err != nil {
		return RunResult{}, fmt.Errorf("run: %w", err)
	}
	done, watched := make(chan struct{}), make(chan struct{})
	if err := u.submitToAppPondPool(func() {
		defer close(watched)
		u.forwardDrainAndCancel(ctx, snapshot.ID, req.Drain, done)
	}); err != nil {
		// Nothing would forward the cancel: the execution is cancelled now, and Wait still reports how it ended.
		_, _ = u.executions.Cancel(snapshot.ID)
		final, _ := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
		return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	final, err := u.executions.Wait(context.WithoutCancel(ctx), snapshot.ID)
	close(done)
	// No Drain or Cancel may follow Execute.
	<-watched
	if err != nil {
		return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, fmt.Errorf("run: %w", err)
	}
	return RunResult{ExecutionID: snapshot.ID, FinalState: final.State}, nil
}

// A feature file's run, whose source has no project name, checks none.
func (u *runUseCase) checkParameters(ctx context.Context, req RunRequest) error {
	if req.Source.Name == "" {
		return nil
	}
	selection, err := model.ParseSelection(req.Scenario)
	if err != nil {
		return invalidRequest(runRefused, scenarioDetails(err), nil)
	}
	valuesOf := func(preset string) map[string]string {
		if preset == "" {
			return u.cfg.Parameters
		}
		return u.cfg.PresetParameters[preset]
	}
	if _, refused := presetParameterValues(u.reader.usedParametersByPreset(ctx, req.Source, selection), valuesOf); len(refused) > 0 {
		return invalidRequest(runRefused, refused, nil)
	}
	return nil
}

// The request's name, else the project's, else a Git source's sub-path's or URI's last element (without .git), else
// the last element of the path's absolute path, so "." names the current folder.
func (u *runUseCase) executionName(req RunRequest) string {
	switch {
	case req.Name != "":
		return req.Name
	case req.Source.Name != "":
		return req.Source.Name
	case req.Source.SubPath != "":
		return path.Base(req.Source.SubPath)
	case req.Source.URI != "":
		uri := strings.TrimSuffix(strings.TrimRight(req.Source.URI, "/"), ".git")
		return uri[strings.LastIndexAny(uri, "/:")+1:]
	}
	abs, err := filepath.Abs(req.Path)
	if err != nil {
		abs = filepath.Clean(req.Path)
	}
	return filepath.Base(abs)
}

func (u *runUseCase) forwardDrainAndCancel(ctx context.Context, id string, drain, done <-chan struct{}) {
	for {
		// Drain and Cancel fail only for a finished or forgotten execution, and Wait reports the run.
		select {
		case <-drain:
			_ = u.executions.Drain(id)
			drain = nil
		case <-ctx.Done():
			_, _ = u.executions.Cancel(id)
			return
		case <-done:
			return
		}
	}
}
