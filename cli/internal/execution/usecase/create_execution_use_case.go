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
	// As service.ParseSelection takes them; none runs every scenario.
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

// Reports every problem at once. A request with a problem of its own is never
// scheduled, so it reserves no name: its conflicts are only listed.
// A parameter the collection uses needs a value, given or its default, that its schema takes; the others are dropped.
func newCreateExecutionUseCase(executions service.ExecutionService, validate appusecase.UseCase[ValidateRequest, *ValidateResult], parameters appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult], cfg config.Configuration) appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
		req = normaliseCreateRequest(req)
		problems, path, err := createRequestProblems(ctx, validate, parameters, cfg.Web.WorkDirectory, req)
		if err != nil {
			return nil, err
		}
		if len(problems.detail) > 0 {
			conflicts, err := executions.Conflicts(req.Project, req.Name)
			if err != nil {
				return nil, executionErrorOf("", err)
			}
			return nil, invalidRequest(createRefused, append(problems.detail, conflictDetails(conflicts)...), problems.validation)
		}
		snapshot, err := executions.Schedule(ctx, service.ExecutionSpec{
			Name:               req.Name,
			Path:               path,
			Project:            req.Project,
			WorkDirectory:      cfg.Web.WorkDirectory,
			Parameters:         problems.parameters,
			MaximumConcurrency: req.MaximumConcurrency,
			Tags:               req.Tags,
			Description:        req.Description,
		})
		if conflict, ok := errors.AsType[*model.ConflictError](err); ok {
			return nil, invalidRequest(createRefused, conflictDetails(conflict.Conflicts), nil)
		}
		if err != nil {
			return nil, executionErrorOf("", err)
		}
		execution := NewExecution(snapshot)
		return &execution, nil
	})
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

// validation is set only when the collection has problems; parameters, the values of those the collection uses, only
// when it has none.
type requestProblems struct {
	detail     []appusecase.FieldError
	validation *ValidateResult
	parameters map[string]string
}

// Only a collection that is refused or cannot be read is the request's problem; any other validation error is
// returned. path is the collection's, set when it resolved.
func createRequestProblems(ctx context.Context, validate appusecase.UseCase[ValidateRequest, *ValidateResult], parameters appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult], workDirectory string, req CreateExecutionRequest) (requestProblems, string, error) {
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
	root, path, refusal := resolveCollection(workDirectory, req.Project)
	if refusal != nil {
		return requestProblems{detail: append(details, *refusal)}, "", nil
	}
	_ = root.Close()
	result, err := validate.Execute(ctx, ValidateRequest{Project: req.Project})
	var e *appusecase.Error
	switch {
	case errors.As(err, &e) && e.Code == appusecase.CodePathNotFound:
		return requestProblems{detail: append(details, appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: err.Error()})}, "", nil
	case err != nil:
		return requestProblems{}, "", err
	case result != nil && !result.Valid():
		return requestProblems{detail: append(details, appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidProject, Reason: problemFileCountReason(result)}), validation: result}, "", nil
	}
	used, err := parameters.Execute(ctx, ListProjectParametersRequest{Project: req.Project, unmasked: true})
	if err != nil {
		return requestProblems{}, "", err
	}
	values, refused := parameterValues(used.Items, req.Parameters)
	return requestProblems{detail: append(details, refused...), parameters: values}, path, nil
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
		if len(f.Problem) > 0 {
			n++
		}
	}
	if n == 1 {
		return "1 file has problems"
	}
	return fmt.Sprintf("%d files have problems", n)
}
