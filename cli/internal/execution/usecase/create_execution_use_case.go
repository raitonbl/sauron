package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type CreateExecutionRequest struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	// The commit New execution's fetch read; "" for a local project.
	Commit string `json:"commit"`
	// As model.ParseSelection takes them; none runs every scenario.
	Scenario           []string          `json:"scenario"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency"`
	Tags               []string          `json:"tags"`
	Description        string            `json:"description"`
}

type CreateExecutionResult = Execution

const createRefused = "the execution cannot be created"

const (
	maxTags              = 5
	maxDescriptionLength = 280
)

var tagPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// Reports every problem at once. A request with a problem of its own is never scheduled, so it reserves no name:
// its conflicts are only listed. The project is opened once, at the request's commit, for its validation and its
// values; the execution then runs a checkout at the commit that validation read.
// A parameter the selected scenarios use needs a value its schema takes: the one given, else the values file's, else
// the index default; the others are dropped.
func newCreateExecutionUseCase(executions service.ExecutionService, resolver service.ProjectResolver, validate appusecase.UseCase[ValidateRequest, *ValidateResult], parameters appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult]) appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
		req = normaliseCreateRequest(req)
		details := createRequestDetails(req)
		src, refusal, err := openNamedProject(ctx, resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		var checked projectCheck
		if refusal != nil {
			details = append(details, *refusal)
		} else {
			checked, err = checkProject(ctx, validate, parameters, src, req)
			// Closed before Schedule: reading a Git project holds its clone's lock, which Checkout takes again.
			_ = src.Close()
			if err != nil {
				return nil, err
			}
			details = append(details, checked.detail...)
		}
		if len(details) > 0 {
			conflicts, err := executions.Conflicts(req.Project, req.Name)
			if err != nil {
				return nil, executionErrorOf("", err)
			}
			return nil, invalidRequest(createRefused, append(details, conflictDetails(conflicts)...), checked.validation)
		}
		return scheduleExecution(ctx, executions, resolver, src.Project, req, checked.parameters)
	})
}

// Schedules a checkout of project at the commit its validation read.
func scheduleExecution(ctx context.Context, executions service.ExecutionService, resolver service.ProjectResolver, project model.Project, req CreateExecutionRequest, parameters map[string]string) (*CreateExecutionResult, error) {
	snapshot, err := executions.Schedule(ctx, service.ExecutionSpec{
		Name:      req.Name,
		Path:      project.Location(),
		Project:   req.Project,
		Commit:    project.Commit,
		Scenarios: req.Scenario,
		Open: func(ctx context.Context, dir string) (*service.ProjectSource, error) {
			return resolver.Checkout(ctx, req.Project, project.Commit, dir)
		},
		Parameters:         parameters,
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
	tags := make([]string, 0, len(req.Tags))
	for _, tag := range req.Tags {
		tags = append(tags, strings.ToLower(strings.TrimSpace(tag)))
	}
	req.Tags = tags
	if req.MaximumConcurrency == 0 {
		req.MaximumConcurrency = 1
	}
	return req
}

// validation is set only when the project has problems; parameters, the values of those the selected scenarios
// use, only when it has none.
type projectCheck struct {
	detail     []appusecase.FieldError
	validation *ValidateResult
	parameters map[string]string
}

// The request's own problems, the project aside.
func createRequestDetails(req CreateExecutionRequest) []appusecase.FieldError {
	var details []appusecase.FieldError
	if req.Name == "" {
		details = append(details, appusecase.FieldError{Field: "name", Code: appusecase.CodeInvalidRequest, Reason: "is required"})
	}
	switch limit := config.MachineConcurrencyLimit(); {
	case req.MaximumConcurrency < 0:
		details = append(details, appusecase.FieldError{Field: "maximumConcurrency", Code: appusecase.CodeInvalidRequest, Reason: "must be at least 1"})
	case req.MaximumConcurrency > limit:
		details = append(details, appusecase.FieldError{Field: "maximumConcurrency", Code: appusecase.CodeConcurrencyAboveLimit, Reason: fmt.Sprintf("more than this machine's limit of %d", limit)})
	}
	for _, name := range slices.Sorted(maps.Keys(req.Parameters)) {
		if !config.ValidParameterName(name) {
			details = append(details, appusecase.FieldError{Field: "parameters." + name, Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"})
		}
	}
	details = append(details, tagProblems(req.Tags)...)
	if utf8.RuneCountInString(req.Description) > maxDescriptionLength {
		details = append(details, appusecase.FieldError{Field: "description", Code: appusecase.CodeInvalidRequest, Reason: fmt.Sprintf("more than %d characters", maxDescriptionLength)})
	}
	return details
}

// A folder that cannot be read, a refused selection and an invalid project are the request's problems; any other
// error is returned.
func checkProject(ctx context.Context, validate appusecase.UseCase[ValidateRequest, *ValidateResult], parameters appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult], src *service.ProjectSource, req CreateExecutionRequest) (projectCheck, error) {
	result, err := validate.Execute(ctx, ValidateRequest{Source: src, Scenario: req.Scenario, named: true})
	e, refused := errors.AsType[*appusecase.Error](err)
	switch {
	case refused && e.Code == appusecase.CodePathNotFound:
		return projectCheck{detail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: err.Error()}}}, nil
	case refused && len(e.Detail) > 0:
		return projectCheck{detail: e.Detail}, nil
	case err != nil:
		return projectCheck{}, err
	case !result.Valid():
		return projectCheck{detail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidProject, Reason: problemFileCountReason(result)}}, validation: result}, nil
	}
	used, err := parameters.Execute(ctx, ListProjectParametersRequest{Source: src, Scenario: req.Scenario, unmasked: true})
	if err != nil {
		return projectCheck{}, err
	}
	values, refusedValues := parameterValues(used.Items, src.ParameterValues(req.Parameters))
	return projectCheck{detail: refusedValues, parameters: values}, nil
}

func tagProblems(tags []string) []appusecase.FieldError {
	var details []appusecase.FieldError
	if len(tags) > maxTags {
		details = append(details, appusecase.FieldError{Field: "tags", Code: appusecase.CodeInvalidRequest, Reason: fmt.Sprintf("more than %d tags", maxTags)})
	}
	for i, tag := range tags {
		field := "tags." + strconv.Itoa(i)
		switch {
		case !tagPattern.MatchString(tag):
			details = append(details, appusecase.FieldError{Field: field, Code: appusecase.CodeInvalidRequest, Reason: "1 to 32 lowercase letters, digits and dashes"})
		case slices.Index(tags, tag) < i:
			details = append(details, appusecase.FieldError{Field: field, Code: appusecase.CodeInvalidRequest, Reason: "appears more than once"})
		}
	}
	return details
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
