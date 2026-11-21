package plugin

import (
	"errors"
	"time"
)

// ErrNoValue is returned by State.Get for a key no step has set.
var ErrNoValue = errors.New("plugin: no value")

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

// GitRef is what the repository worked on, as the engine needs it: the branch, the
// commit the scenario made, the merge request, and the last Git event with the time
// it happened by the host's clock.
type GitRef struct {
	// Branch is the branch the scenario works on.
	Branch string
	// SHA is the commit the scenario made; empty until it makes one.
	SHA string
	// MergeRequest is the merge request of the scenario; zero when there is none.
	MergeRequest int64
	// Event is the last Git event the repository caused.
	Event Event
	// At is when Event happened, by the host's clock.
	At time.Time
}

// State is what a scenario's repository and engine share. Hecate gives the same State
// to both when it builds them, one per scenario, so scenarios never share it.
//
// Every method returns an error so that a State served over RPC fits the same
// contract.
type State interface {
	// Set stores value under key.
	Set(key string, value any) error
	// Get decodes the value stored under key into out, a pointer. It returns
	// ErrNoValue when no value is stored.
	Get(key string, out any) error
	// WithGitRef records what the repository worked on.
	WithGitRef(ref GitRef) error
	// GitRef returns what the repository worked on, and false before it recorded any.
	GitRef() (GitRef, bool, error)
}
