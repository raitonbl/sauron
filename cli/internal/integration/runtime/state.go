package runtime

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// ErrSealed is returned by a write while no step runs: the State of a scenario changes
// only while one of its steps runs.
var ErrSealed = errors.New("runtime: sealed: no step is running")

// State is the State of one scenario. It is sealed when it is made: a write succeeds
// only between Open and Seal, which the binder calls around each step, so nothing
// changes it once a step has ended.
type State struct {
	open     bool
	mu       sync.Mutex
	values   map[string]any
	ref      *step.GitRef
	workflow *step.Workflow
	// dir is the scenario's folder; files name the files in it.
	dir   string
	files map[string]string
}

// New returns the empty, sealed State of a scenario.
func NewState() *State {
	return &State{values: map[string]any{}, files: map[string]string{}}
}

// Open lets a step write. It never fails; it has an error for WithStepScope.
func (s *State) Open() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open = true
	return nil
}

// Seal refuses every write until the next Open.
func (s *State) Seal() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open = false
}

// write runs f under the lock, once the State is open.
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
		out[k] = clone(reflect.ValueOf(v)).Interface()
	}
	return out
}

// clone copies a list, so that no one changes a value through the slice they got.
func clone(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Slice || v.IsNil() {
		return v
	}
	out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
	reflect.Copy(out, v)
	return out
}

func (s *State) WithGitRef(ref step.GitRef) error {
	return s.write(func() error {
		s.ref = &ref
		return nil
	})
}

func (s *State) GitRef() (step.GitRef, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ref == nil {
		return step.GitRef{}, false
	}
	return *s.ref, true
}

func (s *State) WithWorkflow(w step.Workflow) error {
	return s.write(func() error {
		s.workflow = &w
		return nil
	})
}

func (s *State) Workflow() (step.Workflow, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workflow == nil {
		return step.Workflow{}, false
	}
	return *s.workflow, true
}

// WithDir sets the scenario's folder, where its files are written. It is the scenario's
// setup, made before its first step, so it is not sealed.
func (s *State) WithDir(dir string) {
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
