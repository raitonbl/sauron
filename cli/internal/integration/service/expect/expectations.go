package expect

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
)

// Locator locates the run the expectations refer to. lifecycle.Runs is one. Its errors
// carry the provider's prefix.
type Locator[ID comparable] interface {
	// Require fails at once when no run can ever be found: no project, or no action
	// created or caused one.
	Require() error
	// Current returns the run. It returns an ErrNotYet error while the run has not
	// appeared.
	Current(ctx context.Context) (ID, error)
}

// Source is what a provider's engine reads of a run the Locator located. Its errors
// carry the provider's prefix.
type Source[ID comparable] interface {
	// Run reads the workflow of run.
	Run(ctx context.Context, run ID) (Run, error)
	// Jobs reads the latest attempt of every job of run, with Job.Start when withStart
	// is set.
	Jobs(ctx context.Context, run ID, withStart bool) ([]Job, error)
	// Log reads the log of a job of run as far as the provider has it.
	Log(ctx context.Context, run ID, job Job) (string, error)
	// Match reports whether a job reference names the job called name.
	Match(ref, name string) bool
}

// options is what Options change.
type options struct {
	noStage error
	// noTriggerVariables is the error of triggering a job with variables, for a
	// provider that takes none.
	noTriggerVariables error
	// noStatus holds the statuses the provider does not have, with the error that
	// expecting one returns.
	noStatus map[service.Status]error
}

// Option changes what Expectations accept.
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

// Expectations implements the workflow and job expectations of service.Engine, and
// the triggered ones of service.GitEngine, on the run a Locator locates, read through
// a Source. A provider embeds it in its engine. Every error carries the provider's
// prefix.
type Expectations[ID comparable] struct {
	prefix  string
	locator Locator[ID]
	src     Source[ID]
	opts    options
}

// New returns the expectations of the run locator locates, read through src. prefix
// names the provider in errors.
func New[ID comparable](prefix string, locator Locator[ID], src Source[ID], opts ...Option) Expectations[ID] {
	x := Expectations[ID]{prefix: prefix, locator: locator, src: src}
	for _, opt := range opts {
		opt(&x.opts)
	}
	return x
}

// wrap adds the provider's prefix.
func (x Expectations[ID]) wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", x.prefix, err)
}

// await watches what read reads of the run the locator locates until c, given the run
// and what was read, is done or fails. It keeps waiting while the run has not
// appeared.
func await[ID comparable, T any](ctx context.Context, x Expectations[ID], read func(context.Context, ID) (T, error), c func(ID, T) (string, bool, error)) error {
	if err := x.locator.Require(); err != nil {
		return err //nolint:wrapcheck // the locator's own error, already prefixed
	}
	var run ID
	probe := func(ctx context.Context) (T, error) {
		id, err := x.locator.Current(ctx)
		if err != nil {
			var zero T
			return zero, err //nolint:wrapcheck // the locator's own error, already prefixed
		}
		run = id
		return read(ctx, id)
	}
	return x.wrap(watch.Await(ctx, probe, func(v T) (string, bool, error) { return c(run, v) }))
}

// WorkflowStatusShouldBe implements `Then the workflow status should be {status}`.
func (x Expectations[ID]) WorkflowStatusShouldBe(ctx context.Context, want service.Status) error {
	if err := x.supports(want); err != nil {
		return err
	}
	return await(ctx, x, x.src.Run, func(_ ID, r Run) (string, bool, error) {
		got, err := r.state()
		if err != nil {
			return "", false, err
		}
		done, err := service.Reached(got, want)
		if err != nil {
			return "", false, fmt.Errorf("expect: workflow: %w", err)
		}
		return "the workflow is " + string(got), done, nil
	})
}

// WorkflowShouldTakeAtMost implements `Then the workflow should take at most
// {duration}`. It waits until the workflow has finished.
func (x Expectations[ID]) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atMost)
}

// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least
// {duration}`. It waits until the workflow has finished.
func (x Expectations[ID]) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atLeast)
}

func (x Expectations[ID]) workflowShouldTake(ctx context.Context, limit time.Duration, bound bound) error {
	return await(ctx, x, x.src.Run, func(_ ID, r Run) (string, bool, error) {
		st, err := r.state()
		if err != nil {
			return "", false, err
		}
		done, err := workflowFinished(st)
		if err != nil || !done {
			return "the workflow is " + string(st), false, err
		}
		return "", true, bound.check("workflow", r.Duration, limit)
	})
}

// workflowFinished reports whether the workflow, seen with st, has stopped for good.
func workflowFinished(st service.Status) (bool, error) {
	done, err := service.Finished(st)
	if err != nil {
		return false, fmt.Errorf("expect: workflow: %w", err)
	}
	return done, nil
}

// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`.
func (x Expectations[ID]) WorkflowShouldBeTriggered(ctx context.Context) error {
	return x.workflowShouldBeTriggered(ctx, true)
}

// NoWorkflowShouldBeTriggered implements `Then no workflow should be triggered`, which
// holds if none appears before ctx ends.
func (x Expectations[ID]) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return x.workflowShouldBeTriggered(ctx, false)
}

func (x Expectations[ID]) workflowShouldBeTriggered(ctx context.Context, want bool) error {
	if err := x.locator.Require(); err != nil {
		return err //nolint:wrapcheck // the locator's own error, already prefixed
	}
	err := watch.Await(ctx, x.locator.Current, func(id ID) (string, bool, error) {
		if !want {
			return "", false, fmt.Errorf("%w: run %v was triggered", ErrNotMet, id)
		}
		return "", true, nil
	})
	if err == nil || !want && errors.Is(err, watch.ErrExpired) {
		return nil
	}
	return x.wrap(err)
}

// JobsShouldBe implements `Then the jobs should be:`: every listed job exists and
// matches; other jobs may exist.
func (x Expectations[ID]) JobsShouldBe(ctx context.Context, jobs []service.JobRow) error {
	return x.jobsShouldBe(ctx, jobs, false)
}

// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may
// exist.
func (x Expectations[ID]) JobsShouldBeExactly(ctx context.Context, jobs []service.JobRow) error {
	return x.jobsShouldBe(ctx, jobs, true)
}

func (x Expectations[ID]) jobsShouldBe(ctx context.Context, rows []service.JobRow, exactly bool) error {
	if x.opts.noStage != nil && readsStage(rows) {
		return x.opts.noStage
	}
	for _, r := range rows {
		if err := x.supports(r.Status); err != nil {
			return err
		}
	}
	return x.awaitJobs(ctx, readsStart(rows), func(_ ID, jobs []Job) (string, bool, error) {
		return checkJobRows(rows, jobs, x.src.Match, exactly)
	})
}

// awaitJobs watches the jobs of the run, with their start when withStart is set, until
// c, given the run and its jobs, is done or fails.
func (x Expectations[ID]) awaitJobs(ctx context.Context, withStart bool, c func(ID, []Job) (string, bool, error)) error {
	read := func(ctx context.Context, run ID) ([]Job, error) { return x.src.Jobs(ctx, run, withStart) }
	return await(ctx, x, read, c)
}

// AwaitJobs watches the jobs ref names until c, given the run and those jobs, is done
// or fails. It keeps waiting while the workflow has not appeared or no job matches
// ref. Providers use it for their own job sentences.
func (x Expectations[ID]) AwaitJobs(ctx context.Context, ref string, c func(ID, []Job) (string, bool, error)) error {
	return x.awaitJobs(ctx, false, func(run ID, jobs []Job) (string, bool, error) {
		named := selectJobs(jobs, ref, x.src.Match)
		if len(named) == 0 {
			return fmt.Sprintf("no job %q yet", ref), false, nil
		}
		return c(run, named)
	})
}

// JobShouldExist implements `Then job "{string}" should exist`.
func (x Expectations[ID]) JobShouldExist(ctx context.Context, job string) error {
	return x.AwaitJobs(ctx, job, func(ID, []Job) (string, bool, error) { return "", true, nil })
}

// NoJobShouldExist implements `Then no job "{string}" should exist`. A provider creates a
// workflow's jobs with it, so once the workflow is found it looks once instead of
// waiting for the timeout.
func (x Expectations[ID]) NoJobShouldExist(ctx context.Context, job string) error {
	return x.awaitJobs(ctx, false, func(_ ID, jobs []Job) (string, bool, error) {
		if named := selectJobs(jobs, job, x.src.Match); len(named) > 0 {
			return "", false, fmt.Errorf("%w: job %q exists", ErrNotMet, named[0].Name)
		}
		return "", true, nil
	})
}

// JobStatusShouldBe implements `Then job "{string}" status should be {status}`. For a
// matrix job, every member must reach the status.
func (x Expectations[ID]) JobStatusShouldBe(ctx context.Context, job string, want service.Status) error {
	if err := x.supports(want); err != nil {
		return err
	}
	return x.AwaitJobs(ctx, job, func(_ ID, jobs []Job) (string, bool, error) {
		return allReached(jobs, want)
	})
}

// JobShouldTakeAtMost implements `Then job "{string}" should take at most
// {duration}`. It waits until the job has finished.
func (x Expectations[ID]) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atMost)
}

// JobShouldTakeAtLeast implements `Then job "{string}" should take at least
// {duration}`. It waits until the job has finished.
func (x Expectations[ID]) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atLeast)
}

func (x Expectations[ID]) jobShouldTake(ctx context.Context, job string, limit time.Duration, bound bound) error {
	return x.AwaitJobs(ctx, job, func(_ ID, jobs []Job) (string, bool, error) {
		if pending, done, err := AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		for _, j := range jobs {
			if err := bound.check("job "+j.Name, j.Duration, limit); err != nil {
				return "", false, err
			}
		}
		return "", true, nil
	})
}

// JobLogShouldContain implements `Then job "{string}" log should contain "{string}"`.
func (x Expectations[ID]) JobLogShouldContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, true)
}

// JobLogShouldNotContain implements `Then job "{string}" log should not contain "{string}"`.
func (x Expectations[ID]) JobLogShouldNotContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, false)
}

func (x Expectations[ID]) jobLogShouldContain(ctx context.Context, job, text string, want bool) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("contain %q", text), want, func(log string) bool {
		return strings.Contains(log, text)
	})
}

// JobLogShouldMatch implements `Then job "{string}" log should match "{regexp}"`.
func (x Expectations[ID]) JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("match %q", re), true, re.MatchString)
}

// JobLogShouldNotMatch implements `Then job "{string}" log should not match "{regexp}"`.
func (x Expectations[ID]) JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("match %q", re), false, re.MatchString)
}

// jobLogShould checks every member's log with found. When want is set it holds once
// found is true, and fails when the job finished without it; otherwise it fails once
// found is true, and holds when the job finished without it.
func (x Expectations[ID]) jobLogShould(ctx context.Context, job, what string, want bool, found func(string) bool) error {
	return x.AwaitJobs(ctx, job, func(run ID, jobs []Job) (string, bool, error) {
		for _, j := range jobs {
			if pending, err := x.checkLog(ctx, run, j, what, want, found); err != nil || pending != "" {
				return pending, false, err
			}
		}
		return "", true, nil
	})
}

// checkLog checks one job's log. It returns what it still waits for, or "" once the
// job's part of the expectation holds.
func (x Expectations[ID]) checkLog(ctx context.Context, run ID, j Job, what string, want bool, found func(string) bool) (string, error) {
	log, err := x.src.Log(ctx, run, j)
	if err != nil {
		return "", err //nolint:wrapcheck // the source's own error, already prefixed
	}
	if found(log) {
		if !want {
			return "", fmt.Errorf("%w: job %s log should not %s", ErrNotMet, j.Name, what)
		}
		return "", nil
	}
	if pending, done, err := AllFinished([]Job{j}); err != nil || !done {
		return pending, err
	}
	if want {
		return "", fmt.Errorf("%w: job %s finished and its log does not %s", ErrNotMet, j.Name, what)
	}
	return "", nil
}

// supports fails when the provider does not have the status st.
func (x Expectations[ID]) supports(st service.Status) error {
	if err, ok := x.opts.noStatus[st]; ok {
		return fmt.Errorf("%w: %s", err, st)
	}
	return nil
}
