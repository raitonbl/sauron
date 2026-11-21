package expect

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/workflow"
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

// Expectations implements the workflow and job expectations of workflow.Engine, and,
// negated, those of workflow.NegatedEngine, on top of a Source. A provider embeds it in
// its engine. Every error carries the provider's prefix.
type Expectations struct {
	prefix  string
	src     Source
	negated bool
	noStage error
	// noTriggerVariables is the error of triggering a job with variables, for a
	// provider that takes none.
	noTriggerVariables error
	// noStatus holds the statuses the provider does not have, with the error that
	// expecting one returns.
	noStatus map[workflow.Status]error
}

// New returns the positive expectations of src. prefix names the provider in errors.
func New(prefix string, src Source, opts ...Option) Expectations {
	x := Expectations{prefix: prefix, src: src}
	for _, opt := range opts {
		opt(&x)
	}
	return x
}

// Negated returns the negated form of x, reading the same source.
func (x Expectations) Negated() Expectations {
	x.negated = true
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
func (x Expectations) WorkflowShouldTakeAtMost(ctx context.Context, duration string) error {
	return x.workflowShouldTake(ctx, duration, AtMost)
}

// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least
// {{.duration}}`. It waits until the workflow has finished.
func (x Expectations) WorkflowShouldTakeAtLeast(ctx context.Context, duration string) error {
	return x.workflowShouldTake(ctx, duration, AtLeast)
}

func (x Expectations) workflowShouldTake(ctx context.Context, duration string, bound Bound) error {
	limit, err := time.ParseDuration(duration)
	if err != nil {
		return x.wrap(fmt.Errorf("duration %q: %w", duration, err))
	}
	return x.awaitRun(ctx, func(r Run) (string, bool, error) {
		st, err := r.state()
		if err != nil {
			return "", false, err
		}
		done, err := Finished("workflow", st)
		if err != nil || !done {
			return "the workflow is " + string(st), false, err
		}
		return "", true, bound.Check("workflow", r.Duration, limit)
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
func (x Expectations) JobsShouldBe(ctx context.Context, jobs *godog.Table) error {
	return x.jobsShouldBe(ctx, jobs, false)
}

// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may
// exist.
func (x Expectations) JobsShouldBeExactly(ctx context.Context, jobs *godog.Table) error {
	return x.jobsShouldBe(ctx, jobs, true)
}

func (x Expectations) jobsShouldBe(ctx context.Context, t *godog.Table, exactly bool) error {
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
		named := Select(jobs, ref, x.src.Match)
		if len(named) == 0 {
			return fmt.Sprintf("no job %q yet", ref), false, nil
		}
		return c(named)
	}))
}

func (x Expectations) allJobs(ctx context.Context) ([]Job, error) {
	return x.src.Jobs(ctx, false)
}

// JobShouldExist implements `Then job {{.job}} should exist`, and, negated, `Then no
// job {{.job}} should exist`. A provider creates a workflow's jobs with it, so once
// the workflow is found the negated form looks once instead of waiting for the
// timeout.
func (x Expectations) JobShouldExist(ctx context.Context, job string) error {
	if !x.negated {
		return x.AwaitJobs(ctx, job, func([]Job) (string, bool, error) { return "", true, nil })
	}
	if err := x.src.Require(); err != nil {
		return err //nolint:wrapcheck // the source's own error, already prefixed
	}
	return x.wrap(Await(ctx, x.allJobs, func(jobs []Job) (string, bool, error) {
		if named := Select(jobs, job, x.src.Match); len(named) > 0 {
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
		return AllReached(jobs, want)
	})
}

// JobShouldTakeAtMost implements `Then job {{.job}} should take at most
// {{.duration}}`. It waits until the job has finished.
func (x Expectations) JobShouldTakeAtMost(ctx context.Context, job, duration string) error {
	return x.jobShouldTake(ctx, job, duration, AtMost)
}

// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least
// {{.duration}}`. It waits until the job has finished.
func (x Expectations) JobShouldTakeAtLeast(ctx context.Context, job, duration string) error {
	return x.jobShouldTake(ctx, job, duration, AtLeast)
}

func (x Expectations) jobShouldTake(ctx context.Context, job, duration string, bound Bound) error {
	limit, err := time.ParseDuration(duration)
	if err != nil {
		return x.wrap(fmt.Errorf("duration %q: %w", duration, err))
	}
	return x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		if pending, done, err := AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		for _, j := range jobs {
			if err := bound.Check("job "+j.Name, j.Duration, limit); err != nil {
				return "", false, err
			}
		}
		return "", true, nil
	})
}

// JobLogShouldContain implements `Then job {{.job}} log should contain {{.text}}`,
// and, negated, `Then job {{.job}} log should not contain {{.text}}`.
func (x Expectations) JobLogShouldContain(ctx context.Context, job, text string) error {
	return x.jobLogShould(ctx, job, fmt.Sprintf("contain %q", text), func(log string) bool {
		return strings.Contains(log, text)
	})
}

// JobLogShouldMatch implements `Then job {{.job}} log should match {{.regex}}`, and,
// negated, `Then job {{.job}} log should not match {{.regex}}`.
func (x Expectations) JobLogShouldMatch(ctx context.Context, job, regex string) error {
	re, err := regexp.Compile(regex)
	if err != nil {
		return x.wrap(fmt.Errorf("regex %q: %w", regex, err))
	}
	return x.jobLogShould(ctx, job, fmt.Sprintf("match %q", regex), re.MatchString)
}

// jobLogShould checks every member's log with found. The positive form holds once
// found is true, and fails when the job finished without it. The negated form fails
// once found is true, and holds when the job finished without it.
func (x Expectations) jobLogShould(ctx context.Context, job, what string, found func(string) bool) error {
	return x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		for _, j := range jobs {
			if pending, err := x.checkLog(ctx, j, what, found); err != nil || pending != "" {
				return pending, false, err
			}
		}
		return "", true, nil
	})
}

// checkLog checks one job's log. It returns what it still waits for, or "" once the
// job's part of the expectation holds.
func (x Expectations) checkLog(ctx context.Context, j Job, what string, found func(string) bool) (string, error) {
	log, err := x.src.Log(ctx, j)
	if err != nil {
		return "", err //nolint:wrapcheck // the source's own error, already prefixed
	}
	if found(log) {
		if x.negated {
			return "", fmt.Errorf("%w: job %s log should not %s", ErrNotMet, j.Name, what)
		}
		return "", nil
	}
	if pending, done, err := AllFinished([]Job{j}); err != nil || !done {
		return pending, err
	}
	if !x.negated {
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
