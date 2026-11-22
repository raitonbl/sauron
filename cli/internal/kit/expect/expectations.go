package expect

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// Source is what a provider's engine reads of the workflow the expectations refer to.
type Source interface {
	// Require fails at once when no workflow can ever be found: no project, or no
	// action created or caused one.
	Require() error
	// Run reads the workflow. It returns an ErrNotYet error while the workflow has not
	// appeared.
	Run(ctx context.Context) (Run, error)
	// Jobs reads the latest attempt of every job of the workflow, with Job.Start when
	// withStart is set. It returns an ErrNotYet error while the workflow has not
	// appeared.
	Jobs(ctx context.Context, withStart bool) ([]Job, error)
	// Log reads a job's log as far as the provider has it.
	Log(ctx context.Context, job Job) (string, error)
	// Match reports whether a job reference names the job called name.
	Match(ref, name string) bool
}

// Option changes what Expectations accept.
type Option func(*Expectations)

// WithoutStages is for a provider whose jobs have no stage: a jobs table that checks
// one fails with err.
func WithoutStages(err error) Option {
	return func(x *Expectations) { x.noStage = err }
}

// WithoutStatuses is for a provider that has no such statuses: an expectation of one
// fails with err at once, instead of waiting for a status that never comes.
func WithoutStatuses(err error, statuses ...workflow.Status) Option {
	return func(x *Expectations) {
		if x.noStatus == nil {
			x.noStatus = make(map[workflow.Status]error, len(statuses))
		}
		for _, st := range statuses {
			x.noStatus[st] = err
		}
	}
}

// Expectations implements the workflow and job expectations of workflow.Engine on top
// of a Source. A provider embeds it in its engine. Every error carries the provider's
// prefix.
type Expectations struct {
	prefix  string
	src     Source
	noStage error
	// noTriggerVariables is the error of triggering a job with variables, for a
	// provider that takes none.
	noTriggerVariables error
	// noStatus holds the statuses the provider does not have, with the error that
	// expecting one returns.
	noStatus map[workflow.Status]error
}

// New returns the expectations of src. prefix names the provider in errors.
func New(prefix string, src Source, opts ...Option) Expectations {
	x := Expectations{prefix: prefix, src: src}
	for _, opt := range opts {
		opt(&x)
	}
	return x
}

// wrap adds the provider's prefix.
func (x Expectations) wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", x.prefix, err)
}

// WorkflowStatusShouldBe implements `Then the workflow status should be {{.status}}`.
func (x Expectations) WorkflowStatusShouldBe(ctx context.Context, status string) error {
	want, err := x.parseStatus(status)
	if err != nil {
		return err
	}
	return x.awaitRun(ctx, func(r Run) (string, bool, error) {
		got, err := r.state()
		if err != nil {
			return "", false, err
		}
		done, err := workflow.Reached(got, want)
		if err != nil {
			return "", false, fmt.Errorf("workflow: %w", err)
		}
		return "the workflow is " + string(got), done, nil
	})
}

// WorkflowShouldTakeAtMost implements `Then the workflow should take at most
// {{.duration}}`. It waits until the workflow has finished.
func (x Expectations) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atMost)
}

// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least
// {{.duration}}`. It waits until the workflow has finished.
func (x Expectations) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return x.workflowShouldTake(ctx, limit, atLeast)
}

func (x Expectations) workflowShouldTake(ctx context.Context, limit time.Duration, bound bound) error {
	return x.awaitRun(ctx, func(r Run) (string, bool, error) {
		st, err := r.state()
		if err != nil {
			return "", false, err
		}
		done, err := finished("workflow", st)
		if err != nil || !done {
			return "the workflow is " + string(st), false, err
		}
		return "", true, bound.check("workflow", r.Duration, limit)
	})
}

// awaitRun watches the workflow until c is done or fails.
func (x Expectations) awaitRun(ctx context.Context, c Check[Run]) error {
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	return x.wrap(Await(ctx, x.src.Run, c))
}

// JobsShouldBe implements `Then the jobs should be:`: every listed job exists and
// matches; other jobs may exist.
func (x Expectations) JobsShouldBe(ctx context.Context, jobs notation.Table) error {
	return x.jobsShouldBe(ctx, jobs, false)
}

// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may
// exist.
func (x Expectations) JobsShouldBeExactly(ctx context.Context, jobs notation.Table) error {
	return x.jobsShouldBe(ctx, jobs, true)
}

func (x Expectations) jobsShouldBe(ctx context.Context, t notation.Table, exactly bool) error {
	rows, err := readJobRows(t)
	if err != nil {
		return x.wrap(err)
	}
	if x.noStage != nil && readsStage(rows) {
		return x.noStage
	}
	for _, r := range rows {
		if err := x.supports(r.status); err != nil {
			return err
		}
	}
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	withStart := readsStart(rows)
	probe := func(ctx context.Context) ([]Job, error) { return x.src.Jobs(ctx, withStart) }
	return x.wrap(Await(ctx, probe, func(jobs []Job) (string, bool, error) {
		return checkJobRows(rows, jobs, x.src.Match, exactly)
	}))
}

// AwaitJobs watches the jobs ref names until c is done or fails. It keeps waiting
// while the workflow has not appeared or no job matches ref. Providers use it for
// their own job sentences.
func (x Expectations) AwaitJobs(ctx context.Context, ref string, c Check[[]Job]) error {
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	return x.wrap(Await(ctx, x.allJobs, func(jobs []Job) (string, bool, error) {
		named := selectJobs(jobs, ref, x.src.Match)
		if len(named) == 0 {
			return fmt.Sprintf("no job %q yet", ref), false, nil
		}
		return c(named)
	}))
}

func (x Expectations) allJobs(ctx context.Context) ([]Job, error) {
	return x.src.Jobs(ctx, false)
}

// JobShouldExist implements `Then job {{.job}} should exist`.
func (x Expectations) JobShouldExist(ctx context.Context, job string) error {
	return x.AwaitJobs(ctx, job, func([]Job) (string, bool, error) { return "", true, nil })
}

// NoJobShouldExist implements `Then no job {{.job}} should exist`. A provider creates a
// workflow's jobs with it, so once the workflow is found it looks once instead of
// waiting for the timeout.
func (x Expectations) NoJobShouldExist(ctx context.Context, job string) error {
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	return x.wrap(Await(ctx, x.allJobs, func(jobs []Job) (string, bool, error) {
		if named := selectJobs(jobs, job, x.src.Match); len(named) > 0 {
			return "", false, fmt.Errorf("%w: job %q exists", ErrNotMet, named[0].Name)
		}
		return "", true, nil
	}))
}

// JobStatusShouldBe implements `Then job {{.job}} status should be {{.status}}`. For a
// matrix job, every member must reach the status.
func (x Expectations) JobStatusShouldBe(ctx context.Context, job, status string) error {
	want, err := x.parseStatus(status)
	if err != nil {
		return err
	}
	return x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		return allReached(jobs, want)
	})
}

// JobShouldTakeAtMost implements `Then job {{.job}} should take at most
// {{.duration}}`. It waits until the job has finished.
func (x Expectations) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atMost)
}

// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least
// {{.duration}}`. It waits until the job has finished.
func (x Expectations) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return x.jobShouldTake(ctx, job, limit, atLeast)
}

func (x Expectations) jobShouldTake(ctx context.Context, job string, limit time.Duration, bound bound) error {
	return x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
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

// JobLogShouldContain implements `Then job {{.job}} log should contain {{.text}}`.
func (x Expectations) JobLogShouldContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, true)
}

// JobLogShouldNotContain implements `Then job {{.job}} log should not contain {{.text}}`.
func (x Expectations) JobLogShouldNotContain(ctx context.Context, job, text string) error {
	return x.jobLogShouldContain(ctx, job, text, false)
}

func (x Expectations) jobLogShouldContain(ctx context.Context, job, text string, want bool) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("contain %q", text), want, func(log string) bool {
		return strings.Contains(log, text)
	})
}

// JobLogShouldMatch implements `Then job {{.job}} log should match {{.regex}}`.
func (x Expectations) JobLogShouldMatch(ctx context.Context, job, regex string) error {
	return x.jobLogShouldMatch(ctx, job, regex, true)
}

// JobLogShouldNotMatch implements `Then job {{.job}} log should not match {{.regex}}`.
func (x Expectations) JobLogShouldNotMatch(ctx context.Context, job, regex string) error {
	return x.jobLogShouldMatch(ctx, job, regex, false)
}

func (x Expectations) jobLogShouldMatch(ctx context.Context, job, regex string, want bool) error {
	re, err := regexp.Compile(regex)
	if err != nil {
		return x.wrap(fmt.Errorf("regex %q: %w", regex, err))
	}
	return x.jobLogShould(ctx, job, fmt.Sprintf("match %q", regex), want, re.MatchString)
}

// jobLogShould checks every member's log with found. When want is set it holds once
// found is true, and fails when the job finished without it; otherwise it fails once
// found is true, and holds when the job finished without it.
func (x Expectations) jobLogShould(ctx context.Context, job, what string, want bool, found func(string) bool) error {
	return x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		for _, j := range jobs {
			if pending, err := x.checkLog(ctx, j, what, want, found); err != nil || pending != "" {
				return pending, false, err
			}
		}
		return "", true, nil
	})
}

// checkLog checks one job's log. It returns what it still waits for, or "" once the
// job's part of the expectation holds.
func (x Expectations) checkLog(ctx context.Context, j Job, what string, want bool, found func(string) bool) (string, error) {
	log, err := x.src.Log(ctx, j)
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

// parseStatus parses an expected status, which the provider must have.
func (x Expectations) parseStatus(status string) (workflow.Status, error) {
	st, err := workflow.ParseStatus(status)
	if err != nil {
		return "", x.wrap(err)
	}
	return st, x.supports(st)
}

// supports fails when the provider does not have the status st.
func (x Expectations) supports(st workflow.Status) error {
	if err, ok := x.noStatus[st]; ok {
		return fmt.Errorf("%w: %s", err, st)
	}
	return nil
}
