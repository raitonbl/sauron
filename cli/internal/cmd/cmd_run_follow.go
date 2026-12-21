package cmd

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

const (
	// The longest a follower waits for a change before it reads the execution again.
	followPoll = time.Second
	// The shortest gap between two reads: many changes at once are read once.
	followGap = 200 * time.Millisecond
)

// What a run reads of its execution while it follows it, in the web API's representation: from the server that runs
// it, or from the command's own process.
type runDriver interface {
	execution(ctx context.Context, id string) (client.Execution, error)
	scenarios(ctx context.Context, id string) ([]client.Item[client.Scenario], error)
	// One scenario with its steps, which a list of them leaves out.
	scenario(ctx context.Context, id, scenarioID string) (client.Scenario, error)
	// Signals each change of the execution, until ctx ends; nil when changes cannot be followed, so the follower reads
	// on its poll alone.
	changes(ctx context.Context, id string) <-chan struct{}
	cancel(ctx context.Context, id string) error
}

type remoteDriver struct {
	client *client.Client
}

func (d remoteDriver) execution(ctx context.Context, id string) (client.Execution, error) {
	item, err := d.client.Execution(ctx, id)
	return item.Value, err
}

func (d remoteDriver) scenarios(ctx context.Context, id string) ([]client.Item[client.Scenario], error) {
	return d.client.Scenarios(ctx, id)
}

func (d remoteDriver) scenario(ctx context.Context, id, scenarioID string) (client.Scenario, error) {
	item, err := d.client.Scenario(ctx, id, scenarioID)
	return item.Value, err
}

func (d remoteDriver) changes(ctx context.Context, id string) <-chan struct{} {
	ch, err := d.client.Changes(ctx, id)
	if err != nil {
		return nil
	}
	return ch
}

func (d remoteDriver) cancel(ctx context.Context, id string) error {
	_, err := d.client.StopExecution(ctx, id)
	return err
}

// The use cases the server's web API calls, in the command's own graph.
type localDriver struct {
	executions service.ExecutionService
	get        appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	list       appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	one        appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	stop       appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
}

func (d localDriver) execution(ctx context.Context, id string) (client.Execution, error) {
	e, err := d.get.Execute(ctx, executionusecase.GetExecutionRequest{ID: id})
	if err != nil {
		return client.Execution{}, err
	}
	var out client.Execution
	return out, asAPI(e, &out)
}

func (d localDriver) scenarios(ctx context.Context, id string) ([]client.Item[client.Scenario], error) {
	page, err := d.list.Execute(ctx, executionusecase.ListScenariosRequest{ExecutionID: id})
	if err != nil {
		return nil, err
	}
	out := make([]client.Item[client.Scenario], len(page.Items))
	for i, s := range page.Items {
		if err := asAPI(s, &out[i].Value); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (d localDriver) scenario(ctx context.Context, id, scenarioID string) (client.Scenario, error) {
	s, err := d.one.Execute(ctx, executionusecase.GetScenarioRequest{ExecutionID: id, ScenarioID: scenarioID})
	if err != nil {
		return client.Scenario{}, err
	}
	var out client.Scenario
	return out, asAPI(s, &out)
}

func (d localDriver) changes(ctx context.Context, id string) <-chan struct{} {
	sub := d.executions.Subscribe("", func(e model.APIEvent) bool { return e.ExecutionID == id })
	changes := make(chan struct{}, 1)
	go func() {
		defer close(changes)
		defer sub.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-sub.C():
				if !ok {
					return
				}
				select {
				case changes <- struct{}{}:
				default:
				}
			}
		}
	}()
	return changes
}

func (d localDriver) cancel(ctx context.Context, id string) error {
	_, err := d.stop.Execute(ctx, executionusecase.CancelExecutionRequest{ID: id, State: model.ExecutionStateCancelling})
	return err
}

// The use case's value as the web API sends it.
func asAPI(in, out any) error {
	data, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("follow: %w", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("follow: %w", err)
	}
	return nil
}

// Prints the execution as it changes until it ends. When ctx ends first, a signal did: the execution is asked to stop,
// as the web app's Stop does, and followed until it ends; the next signal ends the process.
func followRun(ctx context.Context, d runDriver, id string, p *runPrinter) (client.Execution, []client.Item[client.Scenario], error) {
	e, items, err := followUntilEnd(ctx, d, id, p)
	if err == nil || ctx.Err() == nil {
		return e, items, err
	}
	detached := context.WithoutCancel(ctx)
	// An execution that ended meanwhile refuses the stop: the follow below reads how it ended.
	_ = d.cancel(detached, id)
	p.stopping(items)
	return followUntilEnd(detached, d, id, p)
}

func followUntilEnd(ctx context.Context, d runDriver, id string, p *runPrinter) (client.Execution, []client.Item[client.Scenario], error) {
	changes := d.changes(ctx, id)
	poll := time.NewTicker(followPoll)
	defer poll.Stop()
	for {
		e, err := d.execution(ctx, id)
		if err != nil {
			return client.Execution{}, nil, err
		}
		items, err := d.scenarios(ctx, id)
		if err != nil {
			return e, nil, err
		}
		if model.ExecutionState(e.State).Finished() {
			return e, withSteps(ctx, d, id, items), nil
		}
		p.update(e, items)
		select {
		case <-ctx.Done():
			return e, items, fmt.Errorf("follow: %w", ctx.Err())
		case _, ok := <-changes:
			if !ok {
				changes = nil
			}
		case <-poll.C:
		}
		select {
		case <-ctx.Done():
			return e, items, fmt.Errorf("follow: %w", ctx.Err())
		case <-time.After(followGap):
		}
	}
}

// The scenarios that failed or errored, read again with their steps, so the failures table names the step that did
// not pass and why. One that cannot be read keeps its row as listed.
func withSteps(ctx context.Context, d runDriver, id string, items []client.Item[client.Scenario]) []client.Item[client.Scenario] {
	for i, item := range items {
		if item.Value.State != "FAILED" && item.Value.State != "ERRORED" {
			continue
		}
		if s, err := d.scenario(ctx, id, item.Value.ID); err == nil {
			items[i].Value = s
		}
	}
	return items
}
