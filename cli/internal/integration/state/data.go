package state

import (
	"fmt"
	"time"

	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
)

// Data is what dynamic values are filled from, as the State stands: one entry per
// namespace, by its name and its alias. A namespace no action has produced yet, and a
// field it does not have yet, are left out, so a template that uses them fails naming
// them. Shared values are written out in the notation.
func (s *State) Data(rc RunContext) (map[string]any, error) {
	values, err := s.formattedValues()
	if err != nil {
		return nil, err
	}
	engine := map[string]any{"Name": rc.Engine.Name, "Kind": rc.Engine.Kind, "URL": rc.Engine.URL}
	if rc.Engine.Namespace != "" {
		engine["Namespace"] = rc.Engine.Namespace
	}
	parameters := make(map[string]any, len(rc.Parameters))
	for k, v := range rc.Parameters {
		parameters[k] = v
	}
	configuration := rc.Configuration
	if configuration == nil {
		configuration = map[string]any{}
	}
	data := map[string]any{
		"Parameters":    parameters,
		"Configuration": configuration,
		"Config":        configuration,
		"Repository":    map[string]any{"Kind": rc.Repository.Kind, "URL": rc.Repository.URL},
		"Engine":        engine,
		"Execution":     map[string]any{"Values": values},
		"Values":        values,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ref := s.ref; ref != nil {
		git := map[string]any{"Branch": ref.Branch}
		if ref.SHA != "" {
			git["Commit"] = map[string]any{"SHA": ref.SHA, "ShortSHA": short(ref.SHA)}
		}
		if ref.Event != "" {
			git["Event"] = string(ref.Event)
		}
		if !ref.At.IsZero() {
			git["At"] = ref.At.Format(time.RFC3339Nano)
		}
		data["Git"] = git
		if mr := ref.MergeRequest; mr.ID != 0 {
			data["MergeRequest"] = map[string]any{"ID": mr.ID, "URL": mr.URL}
		}
	}
	if w := s.workflow; w != nil {
		data["Workflow"] = map[string]any{"ID": w.ID, "URL": w.URL}
	}
	return data, nil
}

func (s *State) formattedValues() (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]any, len(s.values))
	for k, v := range s.values {
		text, err := notation.Format(v)
		if err != nil {
			return nil, fmt.Errorf("state: value %q: %w", k, err)
		}
		out[k] = text
	}
	return out, nil
}

// short is a commit's short SHA, as Git hosts show it.
func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
