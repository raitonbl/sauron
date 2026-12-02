// Package expect asserts on the run a scenario's expectations refer to, in the model of package service.
package expect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

var ErrNotMet = errors.New("expectation not met")

var (
	errNoFolder    = errors.New("the scenario has no folder")
	errLogTooLarge = errors.New("more than execution.logs.max_size")
)

// The errors of a RunLocator carry the provider's prefix.
type RunLocator[ID comparable] interface {
	RequireRun() error
	// Returns an ErrNotYet error while the run has not appeared.
	CurrentRun(ctx context.Context) (ID, error)
}

// The errors of a RunSource carry the provider's prefix.
type RunSource[ID comparable] interface {
	Run(ctx context.Context, run ID) (Run, error)
	// The latest attempt of every job; Job.Start is read only when withStart is set.
	Jobs(ctx context.Context, run ID, withStart bool) ([]Job, error)
	// Only for a finished job; w's errors are wrapped.
	Log(ctx context.Context, run ID, job Job, w io.Writer) error
	Match(ref, name string) bool
}

type options struct {
	noStage            error
	noTriggerVariables error
	noStatus           map[service.Status]error
	maxLog             int64
	poll               []watch.Option
}

type Option func(*options)

// A jobs table that checks a stage fails with err.
func WithoutStages(err error) Option {
	return func(o *options) { o.noStage = err }
}

// An expectation of one of them fails with err at once, instead of waiting for a status
// that never comes.
func WithoutStatuses(err error, statuses ...service.Status) Option {
	return func(o *options) {
		if o.noStatus == nil {
			o.noStatus = make(map[service.Status]error, len(statuses))
		}
		for _, st := range statuses {
			o.noStatus[st] = err
		}
	}
}

// Fails a job's log longer than limit bytes; 0 is no limit.
func WithLogLimit(limit int64) Option {
	return func(o *options) { o.maxLog = limit }
}

// Sets how a wait probes: after initial, then doubling up to max.
func WithPoll(initial, max time.Duration) Option {
	return WithWatch(watch.WithInterval(initial, max))
}

// Every wait also takes opts, such as how it reports its progress.
func WithWatch(opts ...watch.Option) Option {
	return func(o *options) { o.poll = append(o.poll, opts...) }
}

// Every error carries the provider's prefix.
type Expectations[ID comparable] struct {
	prefix  string
	locator RunLocator[ID]
	src     RunSource[ID]
	folder  service.ScenarioFolder
	opts    options
}

func New[ID comparable](prefix string, locator RunLocator[ID], src RunSource[ID], folder service.ScenarioFolder, opts ...Option) Expectations[ID] {
	x := Expectations[ID]{prefix: prefix, locator: locator, src: src, folder: folder}
	for _, opt := range opts {
		opt(&x.opts)
	}
	return x
}

// An error of the RunSource or of the RunLocator carries the prefix already.
func (x Expectations[ID]) withPrefix(err error) error {
	if err == nil || strings.HasPrefix(err.Error(), x.prefix+": ") {
		return err
	}
	return fmt.Errorf("%s: %w", x.prefix, err)
}

func (x Expectations[ID]) WorkflowStatusShouldBe(ctx context.Context, want service.Status) error {
	if err := x.supports(want); err != nil {
		return err
	}
	return await(ctx, x, x.src.Run, func(_ ID, r Run) error {
		got, err := r.statusOrErr()
		if err != nil {
			return err
		}
		done, err := service.Reached(got, want)
		if err != nil {
			return fmt.Errorf("workflow: %w", err)
		}
		if !done {
			return watch.NotYet("the workflow is " + string(got))
		}
		return nil
	})
}

func (x Expectations[ID]) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atMost)
}

func (x Expectations[ID]) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atLeast)
}

func (x Expectations[ID]) workflowShouldTake(ctx context.Context, limit time.Duration, bound durationBound) error {
	return x.awaitFinishedWorkflow(ctx, func(_ ID, r Run) error {
		return bound.check("workflow", r.Duration, limit)
	})
}

func (x Expectations[ID]) awaitFinishedWorkflow(ctx context.Context, c func(ID, Run) error) error {
	return await(ctx, x, x.src.Run, func(run ID, r Run) error {
		st, err := r.statusOrErr()
		if err != nil {
			return err
		}
		done, err := service.Finished(st)
		if err != nil {
			return fmt.Errorf("workflow: %w", err)
		}
		if !done {
			return watch.NotYet("the workflow is " + string(st))
		}
		return c(run, r)
	})
}

func (x Expectations[ID]) WorkflowShouldBeTriggered(ctx context.Context) error {
	return x.workflowShouldBeTriggered(ctx, true)
}

func (x Expectations[ID]) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return x.workflowShouldBeTriggered(ctx, false)
}

func (x Expectations[ID]) workflowShouldBeTriggered(ctx context.Context, want bool) error {
	if err := x.locator.RequireRun(); err != nil {
		return err
	}
	err := watch.Await(ctx, x.locator.CurrentRun, func(id ID) error {
		if !want {
			return &step.MismatchError{Expected: "no workflow", Actual: fmt.Sprintf("run %v", id), Err: fmt.Errorf("%w: run %v was triggered", ErrNotMet, id)}
		}
		return nil
	}, x.opts.poll...)
	if err == nil || !want && errors.Is(err, watch.ErrExpired) {
		return nil
	}
	return x.withPrefix(err)
}

func (x Expectations[ID]) JobsShouldBe(ctx context.Context, jobs []service.JobRow) error {
	return x.jobsShouldBe(ctx, jobs, false)
}

func (x Expectations[ID]) JobsShouldBeExactly(ctx context.Context, jobs []service.JobRow) error {
	return x.jobsShouldBe(ctx, jobs, true)
}

func (x Expectations[ID]) jobsShouldBe(ctx context.Context, rows []service.JobRow, exactly bool) error {
	if x.opts.noStage != nil && x.readsStage(rows) {
		return x.opts.noStage
	}
	for _, r := range rows {
		if err := x.supports(r.Status); err != nil {
			return err
		}
	}
	return x.awaitAllJobs(ctx, x.readsStart(rows), func(_ ID, jobs []Job) error {
		return x.checkJobRows(rows, jobs, x.src.Match, exactly)
	})
}

func (x Expectations[ID]) awaitAllJobs(ctx context.Context, withStart bool, c func(ID, []Job) error) error {
	read := func(ctx context.Context, run ID) ([]Job, error) { return x.src.Jobs(ctx, run, withStart) }
	return await(ctx, x, read, c)
}

// It keeps waiting while the workflow has not appeared, no job matches ref, or c's error
// is ErrNotYet.
func (x Expectations[ID]) AwaitJobs(ctx context.Context, ref string, c func(ID, []Job) error) error {
	return x.awaitAllJobs(ctx, false, func(run ID, jobs []Job) error {
		named := x.selectJobs(jobs, ref, x.src.Match)
		if len(named) == 0 {
			return watch.NotYet(fmt.Sprintf("no job %q yet", ref))
		}
		return c(run, named)
	})
}

// c runs once every job ref names has finished: a job uploads what it produced at its end.
func (x Expectations[ID]) AwaitFinishedJobs(ctx context.Context, ref string, c func(ID, []Job) error) error {
	return x.AwaitJobs(ctx, ref, func(run ID, jobs []Job) error {
		if err := x.allFinished(jobs); err != nil {
			return err
		}
		return c(run, jobs)
	})
}

func (x Expectations[ID]) JobShouldExist(ctx context.Context, job string) error {
	return x.AwaitJobs(ctx, job, func(ID, []Job) error { return nil })
}

// A provider creates a workflow's jobs with it, so once the workflow is found it looks once
// instead of waiting for the timeout.
func (x Expectations[ID]) NoJobShouldExist(ctx context.Context, job string) error {
	return x.awaitAllJobs(ctx, false, func(_ ID, jobs []Job) error {
		if named := x.selectJobs(jobs, job, x.src.Match); len(named) > 0 {
			return &step.MismatchError{Expected: "no job", Actual: fmt.Sprintf("job %q", named[0].Name), Err: fmt.Errorf("%w: job %q exists", ErrNotMet, named[0].Name)}
		}
		return nil
	})
}

// For a matrix job, every member must reach the status.
func (x Expectations[ID]) JobStatusShouldBe(ctx context.Context, job string, want service.Status) error {
	if err := x.supports(want); err != nil {
		return err
	}
	return x.AwaitJobs(ctx, job, func(_ ID, jobs []Job) error {
		return x.allJobs(jobs, x.reached(want))
	})
}

func (x Expectations[ID]) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atMost)
}

func (x Expectations[ID]) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atLeast)
}

func (x Expectations[ID]) jobShouldTake(ctx context.Context, job string, limit time.Duration, bound durationBound) error {
	return x.AwaitFinishedJobs(ctx, job, func(_ ID, jobs []Job) error {
		for _, j := range jobs {
			if err := bound.check("job "+j.Name, j.Duration, limit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (x Expectations[ID]) JobLogShouldContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, true)
}

func (x Expectations[ID]) JobLogShouldNotContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, false)
}

func (x Expectations[ID]) jobLogShouldContain(ctx context.Context, job, text string, want bool) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("contain %q", text), want, func(r io.Reader) (bool, error) {
		return workspace.Contains(r, text)
	})
}

func (x Expectations[ID]) JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return x.jobLogShouldMatch(ctx, job, re, true)
}

func (x Expectations[ID]) JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return x.jobLogShouldMatch(ctx, job, re, false)
}

func (x Expectations[ID]) jobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp, want bool) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("match %q", re), want, func(r io.Reader) (bool, error) {
		return workspace.Matches(r, re)
	})
}

func (x Expectations[ID]) jobLogShould(ctx context.Context, job, what string, want bool, found func(io.Reader) (bool, error)) error {
	return x.AwaitFinishedJobs(ctx, job, func(run ID, jobs []Job) error {
		for _, j := range jobs {
			ok, err := x.readLog(ctx, run, j, found)
			switch {
			case err != nil:
				return err
			case ok && !want:
				return &step.MismatchError{Expected: "log does not " + what, Actual: "log does " + what, Err: fmt.Errorf("%w: job %s log should not %s", ErrNotMet, j.Name, what)}
			case !ok && want:
				return &step.MismatchError{Expected: "log does " + what, Actual: "log does not " + what, Err: fmt.Errorf("%w: job %s finished and its log does not %s", ErrNotMet, j.Name, what)}
			}
		}
		return nil
	})
}

// The log is streamed to a temporary file in the scenario's folder, never held in memory,
// and removed once read.
func (x Expectations[ID]) readLog(ctx context.Context, run ID, j Job, found func(io.Reader) (bool, error)) (bool, error) {
	dir := x.folder.Dir()
	if dir == "" {
		return false, errNoFolder
	}
	f, err := os.CreateTemp(dir, "job-*.log")
	if err != nil {
		return false, fmt.Errorf("job %s log: %w", j.Name, err)
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	err = x.src.Log(ctx, run, j, workspace.LimitWriter(f, x.opts.maxLog))
	if errors.Is(err, workspace.ErrTooLarge) {
		return false, fmt.Errorf("job %s log: %w (%d bytes)", j.Name, errLogTooLarge, x.opts.maxLog)
	}
	if err != nil {
		return false, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, fmt.Errorf("job %s log: %w", j.Name, err)
	}
	ok, err := found(f)
	if err != nil {
		return false, fmt.Errorf("job %s log: %w", j.Name, err)
	}
	return ok, nil
}

func (x Expectations[ID]) supports(st service.Status) error {
	if err, ok := x.opts.noStatus[st]; ok {
		return fmt.Errorf("%w: %s", err, st)
	}
	return nil
}

// It keeps waiting while the run has not appeared.
func await[ID comparable, T any](ctx context.Context, x Expectations[ID], read func(context.Context, ID) (T, error), c func(ID, T) error) error {
	if err := x.locator.RequireRun(); err != nil {
		return err
	}
	var run ID
	probe := func(ctx context.Context) (T, error) {
		id, err := x.locator.CurrentRun(ctx)
		if err != nil {
			var zero T
			return zero, err
		}
		run = id
		return read(ctx, id)
	}
	return x.withPrefix(watch.Await(ctx, probe, func(v T) error { return c(run, v) }, x.opts.poll...))
}
