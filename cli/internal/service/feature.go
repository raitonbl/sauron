package service

import (
	"fmt"

	messages "github.com/cucumber/messages/go/v34"
)

// GroupTagPrefix starts the tag that puts a scenario in a group: @sauron_group_<name>.
const GroupTagPrefix = "@sauron_group_"

type Source struct {
	Path string
	// Collection is empty for a feature file given directly.
	Collection string
}

type Feature struct {
	Source   Source
	Contents []byte
	Pickles  []*messages.Pickle
	// Groups is the group of each grouped pickle, by pickle id.
	Groups map[string]string
	// Keywords is each pickle step's keyword as written, And and But included, by step id.
	Keywords map[string]string
}

// GroupOf is "" for a pickle in no group.
func (f Feature) GroupOf(p *messages.Pickle) string {
	return f.Groups[p.Id]
}

func (f Feature) KeywordOf(s *messages.PickleStep) string {
	return f.Keywords[s.Id]
}

type Scenario struct {
	Source Source
	*messages.Pickle
}

func (s Scenario) Line() int64 {
	if s.Pickle == nil || s.Pickle.Location == nil {
		return 0
	}
	return s.Pickle.Location.Line
}

// Location is the scenario's "path:line". It is also what finds the same scenario in the plan
// and in a suite: godog parses the files again, so their pickle ids differ.
func (s Scenario) Location() string {
	return fmt.Sprintf("%s:%d", s.Source.Path, s.Line())
}
