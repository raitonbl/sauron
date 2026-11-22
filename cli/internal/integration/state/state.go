// Package state is the State of a scenario: what its repository, engine and plugins
// share. It is the only implementation of the State roles of internal/workflow.
package state

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

// State is the State of one scenario. It is sealed when it is made: a write succeeds
// only between Open and Seal, which the binder calls around each step, so nothing
// changes it once a step has ended.
type State struct {
	open     bool
	mu       sync.Mutex
	values   map[string]any
	ref      *scenario.GitRef
	workflow *scenario.Workflow
}

// New returns the empty, sealed State of a scenario.
func New() *State {
	return &State{values: map[string]any{}}
}

// Open lets a step write. It never fails; it has an error for binding.WithStepScope.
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
		return scenario.ErrStateSealed
	}
	return f()
}

func (s *State) Get(key string, out any) error {
	s.mu.Lock()
	v, ok := s.values[key]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %q", scenario.ErrNoValue, key)
	}
	return scenario.Assign(key, v, out)
}

func (s *State) Set(key string, value any) error {
	v, err := scenario.Normalize(key, value)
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

func (s *State) WithGitRef(ref scenario.GitRef) error {
	return s.write(func() error {
		s.ref = &ref
		return nil
	})
}

func (s *State) GitRef() (scenario.GitRef, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ref == nil {
		return scenario.GitRef{}, false
	}
	return *s.ref, true
}

func (s *State) WithWorkflow(w scenario.Workflow) error {
	return s.write(func() error {
		s.workflow = &w
		return nil
	})
}

func (s *State) Workflow() (scenario.Workflow, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workflow == nil {
		return scenario.Workflow{}, false
	}
	return *s.workflow, true
}
