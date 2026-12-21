package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type CreateExecutionRequest struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	// The commit New execution's fetch read; "" for a local project.
	Commit string `json:"commit"`
	// As model.ParseSelection takes them; none runs every scenario.
	Scenario   []string          `json:"scenario"`
	Parameters map[string]string `json:"parameters"`
	// A preset of the project for every selected scenario that names none of its own; "" for none.
	Preset             string   `json:"preset"`
	MaximumConcurrency int      `json:"maximumConcurrency"`
	Tags               []string `json:"tags"`
	Description        string   `json:"description"`
}

type CreateExecutionResult = Execution

const createRefused = "the execution cannot be created"

// Reports every problem at once. A request with a problem of its own is never scheduled, so it reserves no name:
// its conflicts are only listed. The project is opened once, at the request's commit, for its validation and its
// values; the execution then runs a checkout at the commit that validation read.
// A parameter the selected scenarios use needs a value its schema takes: the one given, else the scenario's preset's,
// else the values file's, else the index default; the others are dropped. A run-wide Preset stands in for the
// scenario's own preset when it names none.
// The execution's date is pinned here, at creation: its presets are filled with it, and every step's .Date reads it,
// however long the execution waits before it starts.
func newCreateExecutionUseCase(in createExecutionUseCaseParams) appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return newClockedCreateExecutionUseCase(in, time.Now)
}

func newClockedCreateExecutionUseCase(in createExecutionUseCaseParams, now func() time.Time) appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	reader := projectReader{parser: in.Parser, discovery: in.Discovery}
	return appusecase.NewUseCase(func(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
		cfg := in.Cfg
		cfg.Date = now().UTC()
		validator := &validateUseCase{parser: in.Parser, discovery: in.Discovery, catalog: in.Catalog, mask: in.Mask, cfg: cfg}
		req = normaliseCreateRequest(req)
		details := createRequestDetails(req)
		opened, err := openNamedProject(ctx, in.Resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		var checked projectCheck
		if opened.refusal != nil {
			details = append(details, *opened.refusal)
		} else {
			checked, err = checkProject(ctx, validator, reader, opened.source, req)
			// Closed before Schedule: reading a Git project holds its clone's lock, which Checkout takes again.
			_ = opened.source.Close()
			if err != nil {
				return nil, err
			}
			details = append(details, checked.detail...)
		}
		if len(details) > 0 {
			conflicts, err := in.Executions.Conflicts(req.Project, req.Name)
			if err != nil {
				return nil, executionErrorOf("", err)
			}
			return nil, invalidRequest(createRefused, append(details, conflictDetails(conflicts)...), checked.validation)
		}
		return scheduleExecution(ctx, in.Executions, in.Resolver, opened.source.Project, req, checked, cfg.Date)
	})
}

type createExecutionUseCaseParams struct {
	fx.In
	Executions service.ExecutionService
	Resolver   service.ProjectResolver
	Parser     service.FeatureParser
	Discovery  service.DiscoveryService
	Catalog    integration.SentenceCatalog
	Mask       *config.SecretMask
	Cfg        config.Configuration
}

// Schedules a checkout of project at the commit its validation read.
func scheduleExecution(ctx context.Context, executions service.ExecutionService, resolver service.ProjectResolver, project model.Project, req CreateExecutionRequest, checked projectCheck, date time.Time) (*CreateExecutionResult, error) {
	snapshot, err := executions.Schedule(ctx, service.ExecutionSpec{
		Name:                      req.Name,
		Path:                      project.Location(),
		Project:                   req.Project,
		Commit:                    project.Commit,
		Ref:                       project.Ref,
		Scenarios:                 req.Scenario,
		NumberOfFeatures:          checked.numberOfFeatures,
		NumberOfSelectedScenarios: checked.numberOfSelectedScenarios,
		Open: func(ctx context.Context, dir string) (*service.ProjectSource, error) {
			return resolver.Checkout(ctx, req.Project, project.Commit, dir)
		},
		Parameters:         checked.parameters.Parameters,
		PresetParameters:   checked.parameters.PresetParameters,
		Date:               date,
		MaximumConcurrency: req.MaximumConcurrency,
		Tags:               req.Tags,
		Description:        req.Description,
	})
	if conflict, ok := errors.AsType[*model.ConflictError](err); ok {
		return nil, invalidRequest(createRefused, conflictDetails(conflict.Conflicts), nil)
	}
	if errors.Is(err, service.ErrProjectNotFound) {
		return nil, invalidRequest(createRefused, []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonProjectNotFound}}, nil)
	}
	if err != nil {
		return nil, executionErrorOf("", err)
	}
	execution := NewExecution(snapshot)
	return &execution, nil
}

func normaliseCreateRequest(req CreateExecutionRequest) CreateExecutionRequest {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.Tags = appusecase.NormaliseTags(req.Tags)
	if req.MaximumConcurrency == 0 {
		req.MaximumConcurrency = 1
	}
	return req
}

// validation is set only when the project has problems; parameters, the values of those the selected scenarios
// use, and the counts, only when it has none.
type projectCheck struct {
	detail     []appusecase.FieldError
	validation *ValidateResult
	parameters scenarioParameters
	// As ExecutionSpec's.
	numberOfFeatures, numberOfSelectedScenarios int
}

// The request's own problems, the project aside.
func createRequestDetails(req CreateExecutionRequest) []appusecase.FieldError {
	var details []appusecase.FieldError
	if req.Name == "" {
		details = append(details, appusecase.InvalidField("name", "is required"))
	}
	switch limit := config.MachineConcurrencyLimit(); {
	case req.MaximumConcurrency < 0:
		details = append(details, appusecase.InvalidField("maximumConcurrency", "must be at least 1"))
	case req.MaximumConcurrency > limit:
		details = append(details, appusecase.FieldError{Field: "maximumConcurrency", Code: appusecase.CodeConcurrencyAboveLimit, Reason: fmt.Sprintf("more than this machine's limit of %d", limit)})
	}
	for _, name := range slices.Sorted(maps.Keys(req.Parameters)) {
		if !config.ValidParameterName(name) {
			details = append(details, appusecase.FieldError{Field: "parameters." + name, Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"})
		}
	}
	details = append(details, appusecase.TagProblems(req.Tags)...)
	return append(details, appusecase.DescriptionProblems(req.Description)...)
}

// A folder that cannot be read, a refused selection and an invalid project are the request's problems; the only error
// is ctx's end.
func checkProject(ctx context.Context, validator *validateUseCase, reader projectReader, src *service.ProjectSource, req CreateExecutionRequest) (projectCheck, error) {
	const named = true
	v, err := validator.check(ctx, src, named, req.Scenario)
	switch {
	case err != nil:
		return projectCheck{}, err
	case v.refusal != nil:
		return projectCheck{detail: v.refusal}, nil
	case !v.result.Valid():
		return projectCheck{detail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidProject, Reason: problemFileCountReason(v.result)}}, validation: v.result}, nil
	}
	// The check above refused a selection that does not parse.
	selection, _ := model.ParseSelection(req.Scenario)
	presets := src.PresetParameterValues(req.Parameters)
	if _, ok := presets[req.Preset]; req.Preset != "" && !ok {
		return projectCheck{detail: []appusecase.FieldError{{Field: "preset", Code: appusecase.CodeNotFound, Reason: "no preset file of the project holds it"}}}, nil
	}
	valuesOf := func(preset string) map[string]string {
		switch {
		case preset != "":
			return presets[preset]
		case req.Preset != "":
			return presets[req.Preset]
		}
		return src.ParameterValues(req.Parameters)
	}
	values, refusedValues := presetParameterValues(reader.usedParametersByPreset(ctx, src, selection), valuesOf)
	features, scenarios := reader.selectedFeatureCounts(ctx, src, selection)
	return projectCheck{detail: refusedValues, parameters: values, numberOfFeatures: features, numberOfSelectedScenarios: scenarios}, nil
}

func problemFileCountReason(result *ValidateResult) string {
	n := 0
	for _, f := range result.Feature {
		if f.Selected && len(f.Problem) > 0 {
			n++
		}
	}
	if n == 1 {
		return "1 file has problems"
	}
	return fmt.Sprintf("%d files have problems", n)
}
