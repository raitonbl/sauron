package workflow

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// memoryState is the State of a scenario run in process. Values are kept encoded, so
// that Get hands back a copy, as a State served over RPC would.
type memoryState struct {
	mu     sync.Mutex
	values map[string][]byte
	ref    *plugin.GitRef
}

// NewState returns an empty State held in memory.
func NewState() plugin.State {
	return &memoryState{values: map[string][]byte{}}
}

func (s *memoryState) Set(key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("workflow: state %q: %w", key, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = b
	return nil
}

func (s *memoryState) Get(key string, out any) error {
	s.mu.Lock()
	b, ok := s.values[key]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %q", plugin.ErrNoValue, key)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("workflow: state %q: %w", key, err)
	}
	return nil
}

func (s *memoryState) WithGitRef(ref plugin.GitRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ref = &ref
	return nil
}

func (s *memoryState) GitRef() (plugin.GitRef, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ref == nil {
		return plugin.GitRef{}, false, nil
	}
	return *s.ref, true, nil
}
