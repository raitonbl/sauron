package step

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	// ErrNoValue is returned by Values.Get for a key no step has set.
	ErrNoValue = errors.New("step: no value")
	// ErrKey is returned for a key that is not a name of letters, digits and
	// underscores that does not start with a digit.
	ErrKey = errors.New("step: invalid key")
)

var key = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// CheckKey returns ErrKey, naming k, unless k can be read as {{ .Values.k }} or {{ .Files.k }}.
func CheckKey(k string) error {
	if !key.MatchString(k) {
		return fmt.Errorf("%w: %q", ErrKey, k)
	}
	return nil
}

// Event is the Git event a repository action caused.
type Event string

const (
	// EventNone means the repository caused no event yet: the context only named a
	// branch or a merge request.
	EventNone Event = ""
	// EventPush is a push of the scenario's commit.
	EventPush Event = "push"
	// EventMergeRequest is the opening of, or a push to, a merge request.
	EventMergeRequest Event = "merge_request"
)

// MergeRequest is the merge request of a scenario; the zero value is none.
type MergeRequest struct {
	ID  int64
	URL string
}

// GitRef is what the repository worked on, as the engine needs it: the branch, the
// commit the scenario made, the merge request, and the last Git event with the time
// it happened by the host's clock.
type GitRef struct {
	// Branch is the branch the scenario works on.
	Branch string
	// SHA is the commit the scenario made; empty until it makes one.
	SHA string
	// MergeRequest is the merge request of the scenario; zero when there is none.
	MergeRequest MergeRequest
	// Event is the last Git event the repository caused.
	Event Event
	// At is when Event happened, by the host's clock.
	At time.Time
}

// Workflow is the workflow the scenario's last action started or caused.
type Workflow struct {
	ID  string
	URL string
	// IID is the run's number within its project (GitLab's iid) or its workflow (GitHub's
	// run_number); 0 when the engine numbers none, as Argo Workflows does not.
	IID int64
}

// Values are the values the steps and plugins of a scenario share. Keys are flat and
// the last value set under a key wins. A value has a placeholder's type: a string, an
// int64, a float64, a bool, a time.Duration, a time.Time, a Date, a
// Size, or a slice of one of them.
//
// Get and the writes return an error so that a State served over RPC fits the same
// contract.
type Values interface {
	// Get stores the value under key in out, a pointer to its type, as Convert gives
	// it: a value set as a named string or int is kept as a string or an int64, and a
	// defined type takes it back only by unmarshalling its text. It returns ErrNoValue
	// when no value is stored.
	Get(key string, out any) error
	// Set stores value under key.
	Set(key string, value any) error
	// Unset removes the value under key, if any.
	Unset(key string) error
	// Snapshot returns a copy of every value.
	Snapshot() map[string]any
}
