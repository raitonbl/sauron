// Package state is the State of a scenario: what its repository, engine and plugins
// share, and what its dynamic values are filled from. It is the only implementation of
// pkg/plugin's State contracts.
package state

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// State is the State of one scenario. It is sealed when it is made: a write succeeds
// only between Open and Seal, which the binder calls around each step, so nothing
// changes it once a step has ended.
type State struct {
	open     bool
	mu       sync.Mutex
	values   map[string]any
	ref      *plugin.GitRef
	workflow *plugin.Workflow
}

// New returns the empty, sealed State of a scenario.
func New() *State {
	return &State{values: map[string]any{}}
}

// Open lets a step write. It never fails; it has an error for notation.WithStepScope.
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
		return plugin.ErrStateSealed
	}
	return f()
}

func (s *State) Get(key string, out any) error {
	s.mu.Lock()
	v, ok := s.values[key]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %q", plugin.ErrNoValue, key)
	}
	p := reflect.ValueOf(out)
	if p.Kind() != reflect.Pointer || p.IsNil() {
		return fmt.Errorf("state: value %q: %T is not a pointer", key, out)
	}
	c, err := notation.Convert(v, p.Elem().Type())
	if err != nil {
		return fmt.Errorf("state: value %q: %w", key, err)
	}
	p.Elem().Set(clone(c))
	return nil
}

func (s *State) Set(key string, value any) error {
	if err := plugin.ValidKey(key); err != nil {
		return err //nolint:wrapcheck // names the key
	}
	v, err := notation.Value(value)
	if err != nil {
		return fmt.Errorf("state: value %q: %w", key, err)
	}
	return s.write(func() error {
		s.values[key] = clone(reflect.ValueOf(v)).Interface()
		return nil
	})
}

func (s *State) Unset(key string) error {
	return s.write(func() error {
		delete(s.values, key)
		return nil
	})
}

func (s *State) Snapshot() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]any, len(s.values))
	for k, v := range s.values {
		out[k] = clone(reflect.ValueOf(v)).Interface()
	}
	return out, nil
}

// clone copies a list, so that no one changes a value through the slice they set or got.
func clone(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Slice || v.IsNil() {
		return v
	}
	out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
	reflect.Copy(out, v)
	return out
}

func (s *State) WithGitRef(ref plugin.GitRef) error {
	return s.write(func() error {
		s.ref = &ref
		return nil
	})
}

func (s *State) GitRef() (plugin.GitRef, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ref == nil {
		return plugin.GitRef{}, false, nil
	}
	return *s.ref, true, nil
}

func (s *State) WithWorkflow(w plugin.Workflow) error {
	return s.write(func() error {
		s.workflow = &w
		return nil
	})
}

func (s *State) Workflow() (plugin.Workflow, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workflow == nil {
		return plugin.Workflow{}, false, nil
	}
	return *s.workflow, true, nil
}
