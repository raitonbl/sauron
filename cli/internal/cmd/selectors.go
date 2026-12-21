package cmd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// -l key=value,..: the web app's filters, joined by and. A key absent from it matches every row.
type selector map[string]string

// Refuses an entry that is not key=value, or a key the command does not filter on: a usage error.
func parseSelector(text string, keys ...string) (selector, error) {
	s := selector{}
	if text == "" {
		return s, nil
	}
	for entry := range strings.SplitSeq(text, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if !ok || key == "" || value == "" {
			return nil, fmt.Errorf("-l %q: each entry is key=value, joined with commas", text)
		}
		if !slices.Contains(keys, key) {
			return nil, fmt.Errorf("-l %q: the keys are %s", text, strings.Join(keys, ", "))
		}
		s[key] = value
	}
	return s, nil
}

// True when key is not selected, or when one of values is the selected value, letter case aside.
func (s selector) matches(key string, values ...string) bool {
	want, ok := s[key]
	if !ok {
		return true
	}
	for _, v := range values {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

// True when key is not selected, or when the state, or the word the CLI shows for it, is the selected value.
func (s selector) matchesState(key, state string) bool {
	return s.matches(key, state, components.StatusWord(state))
}

// -t path[:scenario]...: a feature file or a folder of the project, and optionally a scenario's name in it.
type testFilter []string

// True when no entry is given, or when one names the feature file, or a folder that holds it, and, with a name,
// the scenario.
func (t testFilter) matches(path, scenario string) bool {
	if len(t) == 0 {
		return true
	}
	for _, entry := range t {
		file, name, named := strings.Cut(entry, ".feature:")
		if named {
			file += ".feature"
		}
		if !t.inPath(path, file) {
			continue
		}
		if !named || scenario == "" || name == scenario {
			return true
		}
	}
	return false
}

func (testFilter) inPath(path, entry string) bool {
	entry = strings.Trim(entry, "/")
	return entry == "" || entry == "." || path == entry || strings.HasPrefix(path, entry+"/")
}

// The execution named name, in project or, without one, in every project. None, or more than one, is a failure that
// says which.
func (r *reader) execution(ctx context.Context, project, name string) (client.Item[client.Execution], error) {
	all, err := r.client.Executions(ctx, project)
	if err != nil {
		return client.Item[client.Execution]{}, err
	}
	return pickExecution(all, project, name)
}

// The one of all, the executions of project or of every project, named name or whose id is name.
func pickExecution(all []client.Item[client.Execution], project, name string) (client.Item[client.Execution], error) {
	var found []client.Item[client.Execution]
	for _, e := range all {
		if e.Value.Name == name || e.Value.ID == name {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 0:
		if project != "" {
			return client.Item[client.Execution]{}, asFailure(fmt.Errorf("execution %q not found in project %q", name, project))
		}
		return client.Item[client.Execution]{}, asFailure(fmt.Errorf("execution %q not found", name))
	case 1:
		return found[0], nil
	default:
		where := make([]string, len(found))
		for i, e := range found {
			where[i] = e.Value.Project + "/" + e.Value.Name
		}
		return client.Item[client.Execution]{}, asFailure(fmt.Errorf("execution %q is in more than one project: %s; name one with -p", name, strings.Join(where, ", ")))
	}
}

// The scenario of an execution named name, or whose id is name. Two of the same name are a failure that lists them by
// id.
func (r *reader) scenario(ctx context.Context, execution, name string) (client.Item[client.Scenario], error) {
	all, err := r.client.Scenarios(ctx, execution)
	if err != nil {
		return client.Item[client.Scenario]{}, err
	}
	var found []client.Item[client.Scenario]
	for _, s := range all {
		if s.Value.Name == name || s.Value.ID == name {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 0:
		return client.Item[client.Scenario]{}, asFailure(fmt.Errorf("scenario %q not found", name))
	case 1:
		return r.client.Scenario(ctx, execution, found[0].Value.ID)
	default:
		ids := make([]string, len(found))
		for i, s := range found {
			ids[i] = fmt.Sprintf("%s (line %d)", s.Value.ID, s.Value.Line)
		}
		return client.Item[client.Scenario]{}, asFailure(fmt.Errorf("%d scenarios are named %q: name one by its id: %s", len(found), name, strings.Join(ids, ", ")))
	}
}

// The item whose name is name, else a failure naming the kind.
func find[T any](items []client.Item[T], kind, name string, nameOf func(T) string) (client.Item[T], error) {
	for _, item := range items {
		if nameOf(item.Value) == name {
			return item, nil
		}
	}
	return client.Item[T]{}, asFailure(fmt.Errorf("%s %q not found", kind, name))
}
