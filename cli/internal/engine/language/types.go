package language

import messages "github.com/cucumber/messages/go/v34"

// Extensions are the file extensions of a feature file.
var Extensions = []string{".feature", ".gherkin"}

// Source is one feature file: where it was found, and the book it belongs to, if any.
type Source struct {
	// Path is the file as opened.
	Path string
	// Book is the name of the book the file belongs to; empty for a feature file given
	// directly.
	Book string
	// Rel is Path relative to its book (a.feature, ch1/b.feature), or the file's name
	// when the file itself was given.
	Rel string
}

// Feature is one parsed feature file: its content, which the executor runs, and its
// compiled scenarios, gherkin's pickles.
type Feature struct {
	Source   Source
	Contents []byte
	Pickles  []*messages.Pickle
}

// Scenario is one compiled scenario of a feature file: gherkin's pickle, with the
// feature file it came from. A Scenario Outline yields one per Examples row, with its
// placeholders replaced in the name, the steps, their doc strings and data tables.
type Scenario struct {
	Source Source
	*messages.Pickle
}

// Line is the scenario's line in its feature file, or 0 when gherkin gave none.
func (s Scenario) Line() int64 {
	if s.Pickle == nil || s.Location == nil {
		return 0
	}
	return s.Location.Line
}
