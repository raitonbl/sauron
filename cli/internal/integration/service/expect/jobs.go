package expect

import (
	"fmt"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
)

type Run struct {
	// Status is the workflow's status in the model; StatusErr is set instead when the
	// native status has no equivalent.
	Status    service.Status
	StatusErr error
	// Duration is how long the workflow ran; read once it has finished.
	Duration time.Duration
}

func (r Run) state() (service.Status, error) {
	if r.StatusErr != nil {
		return "", r.StatusErr
	}
	return r.Status, nil
}

// Job is one job of the workflow, as a provider reads it: the latest attempt.
type Job struct {
	// ID is the provider's ID, for the provider's own calls. Key is used instead by a
	// provider whose IDs are not numbers, such as Argo's node IDs.
	ID  int64
	Key string
	// Name carries a matrix member's values.
	Name string
	// Status is the job's status in the model; StatusErr is set instead when the
	// native status has no equivalent.
	Status    service.Status
	StatusErr error
	// Stage is the job's stage; empty on a provider without stages.
	Stage string
	// Start is how the job starts; empty while it is not known.
	Start service.StartMode
	// StartedAt and FinishedAt are nil until the job started or finished.
	StartedAt, FinishedAt *time.Time
	// Duration is how long the job ran; read once it has finished.
	Duration time.Duration
}

func (j Job) state() (service.Status, error) {
	if j.StatusErr != nil {
		return "", fmt.Errorf("%w (job %s)", j.StatusErr, j.Name)
	}
	return j.Status, nil
}

// JobRef is a job reference: a plain name, or Member with the Values of one member of
// the matrix job Name.
type JobRef struct {
	Name, Values string
	Member       bool
}

// ParseJobRef reads "name[values]", which names one member of a matrix job. Any other
// reference, a malformed one included, is a plain name.
func ParseJobRef(ref string) JobRef {
	if i := strings.IndexByte(ref, '['); i > 0 && strings.HasSuffix(ref, "]") {
		return JobRef{Name: ref[:i], Values: ref[i+1 : len(ref)-1], Member: true}
	}
	return JobRef{Name: ref}
}

// matcher reports whether a job reference names the job called name. Each provider
// names matrix members its own way.
type matcher func(ref, name string) bool

func (x Expectations[ID]) selectJobs(jobs []Job, ref string, match matcher) []Job {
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

// allJobs is nil once done holds for the status of every job, and an ErrNotYet error
// naming the first job it does not hold for until then.
func (x Expectations[ID]) allJobs(jobs []Job, done func(service.Status) (bool, error)) error {
	for _, j := range jobs {
		st, err := j.state()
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
