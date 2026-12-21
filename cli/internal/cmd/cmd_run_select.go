package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

// The tag a scenario's group is named by, as the web app reads it.
const groupTagPrefix = "@sauron_group_"

// A scenario a run may select, as the project's check lists it.
type candidate struct {
	path, name, group string
	tags              []string
}

// Each scenario of the feature files the check selected, once per name, in the check's order, its path inside the
// project: a project read from disk is checked with its name before each path, which project names.
func candidatesOf(result *executionusecase.ValidateResult, project string) []candidate {
	var out []candidate
	for _, f := range result.Feature {
		if !f.Selected {
			continue
		}
		path := f.Path
		if project != "" {
			path = strings.TrimPrefix(path, project+"/")
		}
		for _, s := range f.Scenario {
			c := candidate{path: path, name: s.Name, tags: s.Tags}
			for _, tag := range s.Tags {
				if name, ok := strings.CutPrefix(tag, groupTagPrefix); ok {
					c.group = name
				}
			}
			out = append(out, c)
		}
	}
	return out
}

// What -t and -l select, as the selection POST /execution and the in-process run take: none when every scenario of the
// project is selected. A -t entry that names no file or scenario of the project refuses the run, and so does a
// selection that keeps none.
func resolveSelection(all []candidate, tests testFilter, labels selector) ([]string, error) {
	if err := checkTests(all, tests); err != nil {
		return nil, err
	}
	var selected []string
	for _, c := range all {
		if !tests.matches(c.path, c.name) || !labels.matches("tag", tagValues(c.tags)...) ||
			!labels.matches("group", c.group) || !labels.matches("feature", c.path) {
			continue
		}
		if entry := c.path + ":" + c.name; !slices.Contains(selected, entry) {
			selected = append(selected, entry)
		}
	}
	switch {
	case len(selected) == 0:
		return nil, asFailure(errors.New("no scenario of the project matches -t and -l"))
	case len(tests) == 0 && len(labels) == 0:
		return nil, nil
	}
	return selected, nil
}

// A -t entry must name a file, or a folder that holds one, and with a name a scenario of that file.
func checkTests(all []candidate, tests testFilter) error {
	for _, entry := range tests {
		file, name, named := strings.Cut(entry, ".feature:")
		if named {
			file += ".feature"
		}
		var inFile, found bool
		for _, c := range all {
			if !tests.inPath(c.path, file) {
				continue
			}
			inFile = true
			found = found || !named || c.name == name
		}
		switch {
		case !inFile:
			return asFailure(fmt.Errorf("-t %q: no feature file of the project is there", file))
		case !found:
			return asFailure(fmt.Errorf("-t %q: no scenario named %q in %s", entry, name, file))
		}
	}
	return nil
}
