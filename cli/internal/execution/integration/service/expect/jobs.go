package expect

import (
	"fmt"
	"strings"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type Run struct {
	// StatusErr is set instead of Status when the native status has no equivalent.
	Status    service.Status
	StatusErr error
	// Read once the workflow has finished.
	Duration time.Duration
}

func (r Run) statusOrErr() (service.Status, error) {
	if r.StatusErr != nil {
		return "", r.StatusErr
	}
	return r.Status, nil
}

type Job struct {
	// Key is used instead of ID by a provider whose IDs are not numbers, such as Argo's
	// node IDs.
	ID  int64
	Key string
	// Carries a matrix member's values.
	Name string
	// StatusErr is set instead of Status when the native status has no equivalent.
	Status    service.Status
	StatusErr error
	// Empty on a provider without stages.
	Stage string
	// Empty while it is not known.
	Start                 service.StartMode
	StartedAt, FinishedAt *time.Time
	// Read once the job has finished.
	Duration time.Duration
}

func (j Job) statusOrErr() (service.Status, error) {
	if j.StatusErr != nil {
		return "", fmt.Errorf("%w (job %s)", j.StatusErr, j.Name)
	}
	return j.Status, nil
}

type JobRef struct {
	Name, MatrixValues string
	IsMatrixMember     bool
}

// Reads "name[values]", which names one member of a matrix job. Any other reference, a malformed
// one included, is a plain name.
func ParseJobRef(ref string) JobRef {
	if i := strings.IndexByte(ref, '['); i > 0 && strings.HasSuffix(ref, "]") {
		return JobRef{Name: ref[:i], MatrixValues: ref[i+1 : len(ref)-1], IsMatrixMember: true}
	}
	return JobRef{Name: ref}
}

// Each provider names matrix members its own way.
type jobRefMatcher func(ref, name string) bool

func (x Expectations[ID]) selectJobs(jobs []Job, ref string, match jobRefMatcher) []Job {
	var out []Job
	for _, j := range jobs {
		if match(ref, j.Name) {
			out = append(out, j)
		}
	}
	return out
}

func (x Expectations[ID]) allFinished(jobs []Job) error {
	return x.allJobs(jobs, service.Finished)
}

// It returns an ErrNotYet error naming the first job done does not hold for.
func (x Expectations[ID]) allJobs(jobs []Job, done func(service.Status) (bool, error)) error {
	for _, j := range jobs {
		st, err := j.statusOrErr()
		if err != nil {
			return err
		}
		ok, err := done(st)
		if err != nil {
			return fmt.Errorf("job %s: %w", j.Name, err)
		}
		if !ok {
			return watch.NotYet(fmt.Sprintf("job %q is %s", j.Name, st))
		}
	}
	return nil
}

func (x Expectations[ID]) reached(want service.Status) func(service.Status) (bool, error) {
	return func(got service.Status) (bool, error) { return service.Reached(got, want) }
}
