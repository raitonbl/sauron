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

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
)

var ErrNotMet = errors.New("expectation not met")

var (
	errNoFolder    = errors.New("the scenario has no folder")
	errLogTooLarge = errors.New("more than execution.logs.max_size")
)

// The errors of a Locator carry the provider's prefix.
type Locator[ID comparable] interface {
	Require() error
	// Current returns an ErrNotYet error while the run has not appeared.
	Current(ctx context.Context) (ID, error)
}

// The errors of a Source carry the provider's prefix.
type Source[ID comparable] interface {
	Run(ctx context.Context, run ID) (Run, error)
	// Jobs reads the latest attempt of every job of run, with Job.Start when withStart
	// is set.
	Jobs(ctx context.Context, run ID, withStart bool) ([]Job, error)
	// Log writes the log of a finished job of run to w, wrapping w's errors.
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

// WithoutStages is for a provider whose jobs have no stage: a jobs table that checks
// one fails with err.
func WithoutStages(err error) Option {
	return func(o *options) { o.noStage = err }
}

// WithoutStatuses is for a provider that has no such statuses: an expectation of one
// fails with err at once, instead of waiting for a status that never comes.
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

// WithLogLimit fails a job's log longer than limit bytes; 0 is no limit.
func WithLogLimit(limit int64) Option {
	return func(o *options) { o.maxLog = limit }
}

// WithPoll sets how a wait probes: after initial, then doubling up to max.
func WithPoll(initial, max time.Duration) Option {
	return func(o *options) { o.poll = []watch.Option{watch.WithInterval(initial, max)} }
}

// A provider embeds Expectations in its engine. Every error carries the provider's prefix.
type Expectations[ID comparable] struct {
	prefix  string
	locator Locator[ID]
	src     Source[ID]
	folder  service.Folder
	opts    options
}

func New[ID comparable](prefix string, locator Locator[ID], src Source[ID], folder service.Folder, opts ...Option) Expectations[ID] {
	x := Expectations[ID]{prefix: prefix, locator: locator, src: src, folder: folder}
	for _, opt := range opts {
		opt(&x.opts)
	}
	return x
}

// wrap adds the provider's prefix, unless err carries it already, as the errors of the
// provider's Source and of the Locator do.
func (x Expectations[ID]) wrap(err error) error {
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
		got, err := r.state()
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

// It waits until the workflow has finished.
func (x Expectations[ID]) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atMost)
}

// It waits until the workflow has finished.
func (x Expectations[ID]) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atLeast)
}

func (x Expectations[ID]) workflowShouldTake(ctx context.Context, limit time.Duration, bound bound) error {
	return x.awaitFinished(ctx, func(_ ID, r Run) error {
		return bound.check("workflow", r.Duration, limit)
	})
}

// awaitFinished waits until the workflow has finished, then applies c to the run.
func (x Expectations[ID]) awaitFinished(ctx context.Context, c func(ID, Run) error) error {
	return await(ctx, x, x.src.Run, func(run ID, r Run) error {
		st, err := r.state()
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

// It holds if no workflow appears before ctx ends.
func (x Expectations[ID]) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return x.workflowShouldBeTriggered(ctx, false)
}

func (x Expectations[ID]) workflowShouldBeTriggered(ctx context.Context, want bool) error {
	if err := x.locator.Require(); err != nil {
		return err
	}
	err := watch.Await(ctx, x.locator.Current, func(id ID) error {
		if !want {
			return fmt.Errorf("%w: run %v was triggered", ErrNotMet, id)
		}
		return nil
	}, x.opts.poll...)
	if err == nil || !want && errors.Is(err, watch.ErrExpired) {
		return nil
	}
	return x.wrap(err)
}

// Every listed job exists and matches; other jobs may exist.
func (x Expectations[ID]) JobsShouldBe(ctx context.Context, jobs []service.JobRow) error {
	return x.jobsShouldBe(ctx, jobs, false)
}

// No other jobs may exist.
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
	return x.awaitJobs(ctx, x.readsStart(rows), func(_ ID, jobs []Job) error {
		return x.checkJobRows(rows, jobs, x.src.Match, exactly)
	})
}

func (x Expectations[ID]) awaitJobs(ctx context.Context, withStart bool, c func(ID, []Job) error) error {
	read := func(ctx context.Context, run ID) ([]Job, error) { return x.src.Jobs(ctx, run, withStart) }
	return await(ctx, x, read, c)
}

// AwaitJobs watches the jobs ref names until c, given the run and those jobs, is done
// or fails. It keeps waiting while the workflow has not appeared, no job matches ref,
// or c's error is ErrNotYet. Providers use it for their own job sentences.
func (x Expectations[ID]) AwaitJobs(ctx context.Context, ref string, c func(ID, []Job) error) error {
	return x.awaitJobs(ctx, false, func(run ID, jobs []Job) error {
		named := x.selectJobs(jobs, ref, x.src.Match)
		if len(named) == 0 {
			return watch.NotYet(fmt.Sprintf("no job %q yet", ref))
		}
		return c(run, named)
	})
}

// AwaitFinishedJobs is AwaitJobs once every job ref names has finished: c then gets those
// jobs. Providers use it for the sentences that read what a job produced, since a job
// uploads it at its end.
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
	return x.awaitJobs(ctx, false, func(_ ID, jobs []Job) error {
		if named := x.selectJobs(jobs, job, x.src.Match); len(named) > 0 {
			return fmt.Errorf("%w: job %q exists", ErrNotMet, named[0].Name)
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

// It waits until the job has finished.
func (x Expectations[ID]) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atMost)
}

// It waits until the job has finished.
func (x Expectations[ID]) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atLeast)
}

func (x Expectations[ID]) jobShouldTake(ctx context.Context, job string, limit time.Duration, bound bound) error {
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

// jobLogShould reads each member's log once every member has finished, and requires
// found to be want for each.
func (x Expectations[ID]) jobLogShould(ctx context.Context, job, what string, want bool, found func(io.Reader) (bool, error)) error {
	return x.AwaitFinishedJobs(ctx, job, func(run ID, jobs []Job) error {
		for _, j := range jobs {
			ok, err := x.readLog(ctx, run, j, found)
			switch {
			case err != nil:
				return err
			case ok && !want:
				return fmt.Errorf("%w: job %s log should not %s", ErrNotMet, j.Name, what)
			case !ok && want:
				return fmt.Errorf("%w: job %s finished and its log does not %s", ErrNotMet, j.Name, what)
			}
		}
		return nil
	})
}

// readLog streams j's log to a file in the scenario's folder, so no log is held in
// memory, and removes it once found has read it.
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

// await watches what read reads of the run the locator locates until c, given the run
// and what was read, is done or fails. It keeps waiting while the run has not
// appeared.
func await[ID comparable, T any](ctx context.Context, x Expectations[ID], read func(context.Context, ID) (T, error), c func(ID, T) error) error {
	if err := x.locator.Require(); err != nil {
		return err
	}
	var run ID
	probe := func(ctx context.Context) (T, error) {
		id, err := x.locator.Current(ctx)
		if err != nil {
			var zero T
			return zero, err
		}
		run = id
		return read(ctx, id)
	}
	return x.wrap(watch.Await(ctx, probe, func(v T) error { return c(run, v) }, x.opts.poll...))
}
