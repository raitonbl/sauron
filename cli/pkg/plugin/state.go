package plugin

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	// ErrNoValue is returned by Values.Get for a key no step has set.
	ErrNoValue = errors.New("plugin: no value")
	// ErrStateSealed is returned by a write while no step runs: the State of a scenario
	// changes only while one of its steps runs.
	ErrStateSealed = errors.New("plugin: the state is sealed: no step is running")
	// ErrKey is returned for a key that is not a name of letters, digits and
	// underscores that does not start with a digit.
	ErrKey = errors.New("plugin: invalid key")
)

var key = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidKey returns ErrKey, naming k, unless k can be read as {{ .Values.k }}.
func ValidKey(k string) error {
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
}

// Values are the values the steps and plugins of a scenario share. Keys are flat and
// the last value set under a key wins. A value has a placeholder's type: a string, an
// int64, a float64, a bool, a time.Duration, a time.Time, a notation.Date, a
// notation.Size, or a slice of one of them.
//
// Every method returns an error so that a State served over RPC fits the same
// contract.
type Values interface {
	// Get stores the value under key in out, a pointer to its type. It returns
	// ErrNoValue when no value is stored.
	Get(key string, out any) error
	// Set stores value under key.
	Set(key string, value any) error
	// Unset removes the value under key, if any.
	Unset(key string) error
	// Snapshot returns a copy of every value.
	Snapshot() (map[string]any, error)
}

// GitRefReader reads what the repository worked on.
type GitRefReader interface {
	// GitRef returns what the repository worked on, and false before it recorded any.
	GitRef() (GitRef, bool, error)
}

// RepositoryState is the State a scenario's repository sees.
type RepositoryState interface {
	Values
	GitRefReader
	// WithGitRef records what the repository worked on.
	WithGitRef(ref GitRef) error
}

// EngineState is the State a scenario's engine sees.
type EngineState interface {
	Values
	GitRefReader
	// WithWorkflow records the workflow the last action started or caused.
	WithWorkflow(w Workflow) error
	// Workflow returns the workflow the last action started or caused, and false
	// before one was recorded.
	Workflow() (Workflow, bool, error)
}

// CIState is the State of a repository's own CI, which is both the repository and the
// engine of its scenario.
type CIState interface {
	RepositoryState
	EngineState
}
