package model

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const FeatureExtension = ".feature"

// A run's scenarios by feature file path in the project (FeatureSource.Name): a file with no names runs whole, else
// only its scenarios of those names (every match). nil selects every scenario.
type Selection map[string][]string

// Splits each entry at its first ".feature:": "a.feature" selects the file, "a.feature:Name" its scenarios named Name;
// "sub/a.feature" names the file in the sub-folder sub, and "a.feature" only the one at the root.
// Refused, one error per entry: an entry that is neither form, a file part that is not a name or one folder and a
// name separated by '/', or an empty name after the colon. A file entry wins over a name entry of that file.
func ParseSelection(entries []string) (Selection, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	s := Selection{}
	whole := map[string]bool{}
	var errs []error
	for _, entry := range entries {
		file, name, named := strings.Cut(entry, FeatureExtension+":")
		if named {
			file += FeatureExtension
		}
		switch {
		case !named && !strings.HasSuffix(entry, FeatureExtension):
			errs = append(errs, fmt.Errorf("%q: neither <file>.feature nor <file>.feature:<scenario name>", entry))
		case !isFeaturePath(file):
			errs = append(errs, fmt.Errorf("%q: a feature file's name, or a folder of the project and the name, / separated", entry))
		case named && name == "":
			errs = append(errs, fmt.Errorf("%q: no scenario name after the colon", entry))
		case !named:
			whole[entry] = true
			s[entry] = nil
		case !whole[file] && !slices.Contains(s[file], name):
			s[file] = append(s[file], name)
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return s, nil
}

func (s Selection) SelectsFile(file string) bool {
	if s == nil {
		return true
	}
	_, ok := s[file]
	return ok
}

func (s Selection) Selects(file, scenario string) bool {
	if s == nil {
		return true
	}
	names, ok := s[file]
	return ok && (len(names) == 0 || slices.Contains(names, scenario))
}

// Each entry naming a file not in names, or a scenario name none of its file's scenarios has; names maps each
// feature file to its scenarios' names. The errors quote the entry as written.
func (s Selection) Check(names map[string][]string) error {
	var errs []error
	for _, file := range slices.Sorted(maps.Keys(s)) {
		found, ok := names[file]
		if !ok {
			if len(s[file]) == 0 {
				errs = append(errs, fmt.Errorf("%q: no feature file %s in the project", file, file))
			}
			for _, name := range s[file] {
				errs = append(errs, fmt.Errorf("%q: no feature file %s in the project", file+":"+name, file))
			}
			continue
		}
		for _, name := range s[file] {
			if !slices.Contains(found, name) {
				errs = append(errs, fmt.Errorf("%q: no scenario named %q in %s", file+":"+name, name, file))
			}
		}
	}
	return errors.Join(errs...)
}

// "a.feature" or "sub/a.feature": no '\', and no empty, "." or ".." segment.
func isFeaturePath(file string) bool {
	if strings.Contains(file, `\`) {
		return false
	}
	segments := strings.Split(file, "/")
	return len(segments) <= 2 && !slices.ContainsFunc(segments, func(s string) bool { return s == "" || s == "." || s == ".." })
}
