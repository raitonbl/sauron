package model

// A run's scenarios by feature file name: a file with no names runs whole, else only its scenarios of those names
// (every match). nil selects every scenario.
type Selection map[string][]string

// Splits each entry at its first ".feature:": "a.feature" selects the file, "a.feature:Name" its scenarios named Name.
// Refused, one error per entry: an entry that is neither form, a file part that is a path rather than a name
// directly in the project, or an empty name after the colon. A file entry wins over a name entry of that file.
func ParseSelection(entries []string) (Selection, error) {
	return nil, errNotImplemented
}

func (s Selection) SelectsFile(file string) bool {
	panic(errNotImplemented)
}

func (s Selection) Selects(file, scenario string) bool {
	panic(errNotImplemented)
}

// Each entry naming a file not in names, or a scenario name none of its file's scenarios has; names maps each
// feature file to its scenarios' names. The errors quote the entry as written.
func (s Selection) Check(names map[string][]string) error {
	return errNotImplemented
}
