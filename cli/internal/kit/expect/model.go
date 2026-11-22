package expect

import (
	"fmt"
	"time"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// Run is the workflow the expectations refer to, as a provider reads it.
type Run struct {
	// Status is the workflow's status in the model; StatusErr is set instead when the
	// native status has no equivalent.
	Status    workflow.Status
	StatusErr error
	// Duration is how long the workflow ran; read once it has finished.
	Duration time.Duration
}

// state returns the run's status, or why it has none.
func (r Run) state() (workflow.Status, error) {
	if r.StatusErr != nil {
		return "", fmt.Errorf("workflow: %w", r.StatusErr)
	}
	return r.Status, nil
}

// Job is one job of the workflow, as a provider reads it: the latest attempt.
type Job struct {
	// ID is the provider's ID, for the provider's own calls. Key is used instead by a
	// provider whose IDs are not numbers, such as Argo's node IDs.
	ID  int64
	Key string
	// Name is the provider's name; a matrix member carries its values in it.
	Name string
	// Status is the job's status in the model; StatusErr is set instead when the
	// native status has no equivalent.
	Status    workflow.Status
	StatusErr error
	// Stage is the job's stage; empty on a provider without stages.
	Stage string
	// Start is how the job starts; empty while it is not known.
	Start workflow.StartMode
	// StartedAt and FinishedAt are nil until the job started or finished.
	StartedAt, FinishedAt *time.Time
	// Duration is how long the job ran; read once it has finished.
	Duration time.Duration
}

// state returns the job's status, or why it has none.
func (j Job) state() (workflow.Status, error) {
	if j.StatusErr != nil {
		return "", fmt.Errorf("job %s: %w", j.Name, j.StatusErr)
	}
	return j.Status, nil
}

// matcher reports whether a job reference names the job called name. Each provider
// names matrix members its own way.
type matcher func(ref, name string) bool

// selectJobs returns the jobs ref names.
func selectJobs(jobs []Job, ref string, match matcher) []Job {
	var out []Job
	for _, j := range jobs {
		if match(ref, j.Name) {
			out = append(out, j)
		}
	}
	return out
}

// finished reports whether what, seen with st, has stopped for good. A WAITING one
// never will without a user, so it fails at once.
func finished(what string, st workflow.Status) (bool, error) {
	if st == workflow.StatusWaiting {
		return false, fmt.Errorf("%s: %w: %s, waiting for a user", what, workflow.ErrUnexpectedStatus, st)
	}
	return st.IsFinal(), nil
}

// AllFinished reports whether every job has stopped for good, and names the first
// that has not.
func AllFinished(jobs []Job) (string, bool, error) {
	for _, j := range jobs {
		st, err := j.state()
		if err != nil {
			return "", false, err
		}
		done, err := finished("job "+j.Name, st)
		if err != nil {
			return "", false, err
		}
		if !done {
			return fmt.Sprintf("job %q is %s", j.Name, st), false, nil
		}
	}
	return "", true, nil
}

// allReached reports whether every job has reached want, as workflow.Reached defines
// it, and names the first that has not.
func allReached(jobs []Job, want workflow.Status) (string, bool, error) {
	for _, j := range jobs {
		got, err := j.state()
		if err != nil {
			return "", false, err
		}
		done, err := workflow.Reached(got, want)
		if err != nil {
			return "", false, fmt.Errorf("job %s: %w", j.Name, err)
		}
		if !done {
			return fmt.Sprintf("job %q is %s", j.Name, got), false, nil
		}
	}
	return "", true, nil
}
