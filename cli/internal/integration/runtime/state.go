package runtime

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

var ErrSealed = errors.New("runtime: sealed: no step is running")

// Sealed when made: a write succeeds only between Open and Seal, which the binder calls
// around each step, so nothing changes it once a step has ended.
type State struct {
	open          bool
	mu            sync.Mutex
	values        map[string]any
	ref           *step.GitRef
	workflow      *step.Workflow
	commitMessage string
	// The commit the scenario made and its page on the host.
	commitSHA, commitURL string
	activityChanged      func()
	dir                  string
	files                map[string]string
}

func NewState() *State {
	return &State{values: map[string]any{}, files: map[string]string{}}
}

func (s *State) Open() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open = true
}

func (s *State) Seal() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open = false
}

func (s *State) write(f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.open {
		return ErrSealed
	}
	return f()
}

func (s *State) Get(key string, out any) error {
	s.mu.Lock()
	v, ok := s.values[key]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %q", step.ErrNoValue, key)
	}
	return step.Assign(key, v, out)
}

func (s *State) Set(key string, value any) error {
	v, err := step.Normalize(key, value)
	if err != nil {
		return err
	}
	return s.write(func() error {
		s.values[key] = v
		return nil
	})
}

func (s *State) Unset(key string) error {
	return s.write(func() error {
		delete(s.values, key)
		return nil
	})
}

func (s *State) Snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]any, len(s.values))
	for k, v := range s.values {
		out[k] = s.clone(reflect.ValueOf(v)).Interface()
	}
	return out
}

func (s *State) clone(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Slice || v.IsNil() {
		return v
	}
	out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
	reflect.Copy(out, v)
	return out
}

func (s *State) SetGitRef(ref step.GitRef) error {
	return s.writeActivity(func() { s.ref = &ref })
}

// Set before the first step, so it is not sealed.
func (s *State) SetCommitMessage(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commitMessage = message
}

func (s *State) CommitMessage() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commitMessage
}

// Recorded before the Git ref that names sha, so the activity it reports holds both.
func (s *State) SetCommit(sha, url string) error {
	return s.write(func() error {
		s.commitSHA, s.commitURL = sha, url
		return nil
	})
}

// The message and the URL of the commit the scenario made, when sha is that commit's; empty otherwise.
func (s *State) Commit(sha string) (message, url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sha == "" || sha != s.commitSHA {
		return "", ""
	}
	return s.commitMessage, s.commitURL
}

func (s *State) GitRef() (step.GitRef, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ref == nil {
		return step.GitRef{}, false
	}
	return *s.ref, true
}

func (s *State) SetWorkflow(w step.Workflow) error {
	return s.writeActivity(func() { s.workflow = &w })
}

// Sets what is called after each write of the Git ref or the workflow. It is called outside the
// lock, so it may read the State back. Set before the first step.
func (s *State) OnActivityChange(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activityChanged = f
}

func (s *State) writeActivity(set func()) error {
	if err := s.write(func() error {
		set()
		return nil
	}); err != nil {
		return err
	}
	s.mu.Lock()
	changed := s.activityChanged
	s.mu.Unlock()
	if changed != nil {
		changed()
	}
	return nil
}

func (s *State) Workflow() (step.Workflow, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workflow == nil {
		return step.Workflow{}, false
	}
	return *s.workflow, true
}

// Made before the first step, so it is not sealed.
func (s *State) SetDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = dir
}

func (s *State) Dir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir
}

func (s *State) GetFile(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, ok := s.files[name]
	if !ok {
		return "", fmt.Errorf("%w: %q", step.ErrNoFile, name)
	}
	return path, nil
}

func (s *State) SetFile(name, path string) error {
	return s.write(func() error {
		resolved, err := step.ResolveFile(s.dir, name, path)
		if err != nil {
			return err
		}
		s.files[name] = resolved
		return nil
	})
}

func (s *State) UnsetFile(name string) error {
	return s.write(func() error {
		delete(s.files, name)
		return nil
	})
}

func (s *State) Files() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.files)
}
