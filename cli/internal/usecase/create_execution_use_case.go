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
	"github.com/raitonbl/sauron/cli/internal/service"
)

type CreateExecutionRequest struct {
	Name               string            `json:"name"`
	Collection         string            `json:"collection"`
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
// A parameter the collection uses needs a value; the others are dropped.
func newCreateExecutionUseCase(executions service.ExecutionService, validate UseCase[ValidateRequest, *ValidateResult], parameters UseCase[ListCollectionParametersRequest, *ListCollectionParametersResult], cfg config.Configuration) UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return newUseCase(func(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
		req = normaliseCreateRequest(req)
		problems, path, err := createRequestProblems(ctx, validate, parameters, cfg.Web.WorkDirectory, req)
		if err != nil {
			return nil, err
		}
		if len(problems.detail) > 0 {
			conflicts, err := executions.Conflicts(req.Name)
			if err != nil {
				return nil, executionErrorOf("", err)
			}
			return nil, invalidRequest(createRefused, append(problems.detail, conflictDetails(conflicts)...), problems.validation)
		}
		snapshot, err := executions.Schedule(ctx, service.ExecutionSpec{
			Name:               req.Name,
			Path:               path,
			WorkDirectory:      cfg.Web.WorkDirectory,
			Parameters:         problems.parameters,
			MaximumConcurrency: req.MaximumConcurrency,
			Tags:               req.Tags,
			Description:        req.Description,
		})
		if conflict, ok := errors.AsType[*service.ConflictError](err); ok {
			return nil, invalidRequest(createRefused, conflictDetails(conflict.Conflicts), nil)
		}
		if err != nil {
			return nil, executionErrorOf("", err)
		}
		execution := executionOf(snapshot)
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
	detail     []FieldError
	validation *ValidateResult
	parameters map[string]string
}

// Only a collection that is refused or cannot be read is the request's problem; any other validation error is
// returned. path is the collection's, set when it resolved.
func createRequestProblems(ctx context.Context, validate UseCase[ValidateRequest, *ValidateResult], parameters UseCase[ListCollectionParametersRequest, *ListCollectionParametersResult], workDirectory string, req CreateExecutionRequest) (requestProblems, string, error) {
	var details []FieldError
	if req.Name == "" {
		details = append(details, FieldError{Field: "name", Code: CodeInvalidRequest, Reason: "is required"})
	}
	switch limit := config.MachineConcurrencyLimit(); {
	case req.MaximumConcurrency < 0:
		details = append(details, FieldError{Field: "maximumConcurrency", Code: CodeInvalidRequest, Reason: "must be at least 1"})
	case req.MaximumConcurrency > limit:
		details = append(details, FieldError{Field: "maximumConcurrency", Code: CodeConcurrencyAboveLimit, Reason: fmt.Sprintf("more than this machine's limit of %d", limit)})
	}
	for _, name := range slices.Sorted(maps.Keys(req.Parameters)) {
		if !config.ValidParameterName(name) {
			details = append(details, FieldError{Field: "parameters." + name, Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"})
		}
	}
	details = append(details, tagProblems(req.Tags)...)
	if utf8.RuneCountInString(req.Description) > maxDescriptionLength {
		details = append(details, FieldError{Field: "description", Code: CodeInvalidRequest, Reason: fmt.Sprintf("more than %d characters", maxDescriptionLength)})
	}
	root, path, refusal := resolveCollection(workDirectory, req.Collection)
	if refusal != nil {
		return requestProblems{detail: append(details, *refusal)}, "", nil
	}
	_ = root.Close()
	result, err := validate.Execute(ctx, ValidateRequest{Collection: req.Collection})
	var e *Error
	switch {
	case errors.As(err, &e) && e.Code == CodePathNotFound:
		return requestProblems{detail: append(details, FieldError{Field: "collection", Code: CodePathNotFound, Reason: err.Error()})}, "", nil
	case err != nil:
		return requestProblems{}, "", err
	case result != nil && !result.Valid():
		return requestProblems{detail: append(details, FieldError{Field: "collection", Code: CodeInvalidCollection, Reason: problemFileCountReason(result)}), validation: result}, "", nil
	}
	used, err := parameters.Execute(ctx, ListCollectionParametersRequest{Collection: req.Collection})
	if err != nil {
		return requestProblems{}, "", err
	}
	values := map[string]string{}
	for _, p := range used.Items {
		if value := req.Parameters[p.Name]; strings.TrimSpace(value) != "" {
			values[p.Name] = value
			continue
		}
		details = append(details, FieldError{Field: "parameters." + p.Name, Code: CodeInvalidRequest, Reason: "needs a value"})
	}
	return requestProblems{detail: details, parameters: values}, path, nil
}

func tagProblems(tags []string) []FieldError {
	var details []FieldError
	if len(tags) > maxTags {
		details = append(details, FieldError{Field: "tags", Code: CodeInvalidRequest, Reason: fmt.Sprintf("more than %d tags", maxTags)})
	}
	for i, tag := range tags {
		field := "tags." + strconv.Itoa(i)
		switch {
		case !tagPattern.MatchString(tag):
			details = append(details, FieldError{Field: field, Code: CodeInvalidRequest, Reason: "1 to 32 lowercase letters, digits and dashes"})
		case slices.Index(tags, tag) < i:
			details = append(details, FieldError{Field: field, Code: CodeInvalidRequest, Reason: "appears more than once"})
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
