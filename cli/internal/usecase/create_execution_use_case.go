package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type CreateExecutionRequest struct {
	Name               string            `json:"name"`
	Collection         string            `json:"collection"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency"`
	ReportDirectory    string            `json:"reportDirectory"`
}

type CreateExecutionResult = Execution

const createRefused = "the execution cannot be created"

// Reports every problem at once. A request with a problem of its own is never
// scheduled, so it reserves no name: its conflicts are only listed.
func newCreateExecutionUseCase(executions service.ExecutionService, validate UseCase[ValidateRequest, *ValidateResult], cfg config.Configuration) UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return newUseCase(func(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
		req, err := normaliseCreateRequest(req)
		if err != nil {
			return nil, err
		}
		problems, path, err := createRequestProblems(ctx, validate, cfg.Web.WorkDirectory, req)
		if err != nil {
			return nil, err
		}
		if len(problems.detail) > 0 {
			conflicts, err := executions.Conflicts(req.Name, req.ReportDirectory)
			if err != nil {
				return nil, executionErrorOf("", err)
			}
			return nil, invalidRequest(createRefused, append(problems.detail, conflictDetails(conflicts)...), problems.validation)
		}
		snapshot, err := executions.Schedule(ctx, service.ExecutionSpec{
			Name:               req.Name,
			Path:               path,
			ReportDirectory:    req.ReportDirectory,
			Parameters:         req.Parameters,
			MaximumConcurrency: req.MaximumConcurrency,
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

func normaliseCreateRequest(req CreateExecutionRequest) (CreateExecutionRequest, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.ReportDirectory != "" {
		abs, err := filepath.Abs(req.ReportDirectory)
		if err != nil {
			return req, fmt.Errorf("resolve %s: %w", req.ReportDirectory, err)
		}
		req.ReportDirectory = abs
	}
	if req.MaximumConcurrency == 0 {
		req.MaximumConcurrency = 1
	}
	return req, nil
}

// validation is set only when the collection has problems.
type requestProblems struct {
	detail     []FieldError
	validation *ValidateResult
}

// Only a collection that is refused or cannot be read is the request's problem; any other validation error is
// returned. path is the collection's, set when it resolved.
func createRequestProblems(ctx context.Context, validate UseCase[ValidateRequest, *ValidateResult], workDirectory string, req CreateExecutionRequest) (requestProblems, string, error) {
	var details []FieldError
	for _, f := range []struct{ field, value string }{{"name", req.Name}, {"reportDirectory", req.ReportDirectory}} {
		if f.value == "" {
			details = append(details, FieldError{Field: f.field, Code: CodeInvalidRequest, Reason: "is required"})
		}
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
	path, refusal := resolveCollection(workDirectory, req.Collection)
	if refusal != nil {
		return requestProblems{detail: append(details, *refusal)}, "", nil
	}
	result, err := validate.Execute(ctx, ValidateRequest{Path: path})
	var e *Error
	switch {
	case errors.As(err, &e) && e.Code == CodePathNotFound:
		return requestProblems{detail: append(details, FieldError{Field: "collection", Code: CodePathNotFound, Reason: err.Error()})}, "", nil
	case err != nil:
		return requestProblems{}, "", err
	case result != nil && !result.Valid():
		return requestProblems{detail: append(details, FieldError{Field: "collection", Code: CodeInvalidCollection, Reason: problemFileCountReason(result)}), validation: result}, "", nil
	}
	return requestProblems{detail: details}, path, nil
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
