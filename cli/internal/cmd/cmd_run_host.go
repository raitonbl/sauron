package cmd

import (
	"context"
	"encoding/json/v2"
	"fmt"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

// Where an execution of a project of home runs, in the web API's representation: the server that answers, or the
// command's own process, which holds home meanwhile and calls the use cases the server's web API calls.
type runHost interface {
	runDriver
	validate(ctx context.Context, project string) (*executionusecase.ValidateResult, error)
	// The executions of project, or of every project when project is empty.
	executions(ctx context.Context, project string) ([]client.Item[client.Execution], error)
	features(ctx context.Context, id string) ([]client.Item[client.Feature], error)
	// Schedules the execution and returns its id.
	create(ctx context.Context, req client.CreateExecution) (string, error)
	// What the printer masks a line with; nil when the server masked it already.
	mask() func(string) string
}

type remoteHost struct {
	remoteDriver
}

func (h remoteHost) validate(ctx context.Context, project string) (*executionusecase.ValidateResult, error) {
	raw, err := h.client.Validate(ctx, client.Validate{Project: project})
	if err != nil {
		return nil, err
	}
	var validation executionusecase.ValidateResult
	if err := json.Unmarshal(raw, &validation); err != nil {
		return nil, fmt.Errorf("check: %w", err)
	}
	return &validation, nil
}

func (h remoteHost) executions(ctx context.Context, project string) ([]client.Item[client.Execution], error) {
	return h.client.Executions(ctx, project)
}

func (h remoteHost) features(ctx context.Context, id string) ([]client.Item[client.Feature], error) {
	return h.client.Features(ctx, id)
}

func (h remoteHost) create(ctx context.Context, req client.CreateExecution) (string, error) {
	created, err := h.client.CreateExecution(ctx, req)
	return created.Value.ID, err
}

func (remoteHost) mask() func(string) string { return nil }

type localHost struct {
	localDriver
	deps recorderDeps
}

func newLocalHost(d recorderDeps) localHost {
	return localHost{localDriver: localDriver{executions: d.Executions, get: d.Get, list: d.List, one: d.One, stop: d.Cancel}, deps: d}
}

func (h localHost) validate(ctx context.Context, project string) (*executionusecase.ValidateResult, error) {
	return h.deps.Validate.Execute(ctx, executionusecase.ValidateRequest{Project: project})
}

func (h localHost) executions(ctx context.Context, project string) ([]client.Item[client.Execution], error) {
	page, err := h.deps.ListExecutions.Execute(ctx, executionusecase.ListExecutionsRequest{Project: project})
	if err != nil {
		return nil, err
	}
	return itemsOf[executionusecase.Execution, client.Execution](page)
}

func (h localHost) features(ctx context.Context, id string) ([]client.Item[client.Feature], error) {
	page, err := h.deps.ListFeatures.Execute(ctx, executionusecase.ListFeaturesRequest{ExecutionID: id})
	if err != nil {
		return nil, err
	}
	return itemsOf[executionusecase.Feature, client.Feature](page)
}

func (h localHost) create(ctx context.Context, req client.CreateExecution) (string, error) {
	created, err := h.deps.Create.Execute(ctx, executionusecase.CreateExecutionRequest{
		Name: req.Name, Project: req.Project, Scenario: req.Scenario, Parameters: req.Parameters, Preset: req.Preset, MaximumConcurrency: req.MaximumConcurrency,
	})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func (h localHost) mask() func(string) string { return h.deps.Mask.Mask }

// A page of a use case's values, as the web API sends them.
func itemsOf[In, Out any](page *appusecase.Page[In]) ([]client.Item[Out], error) {
	out := make([]client.Item[Out], len(page.Items))
	for i, v := range page.Items {
		if err := asAPI(v, &out[i].Value); err != nil {
			return nil, err
		}
	}
	return out, nil
}
