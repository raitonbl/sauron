package service

import (
	"errors"
	"fmt"
	"path/filepath"

	messages "github.com/cucumber/messages/go/v34"
)

// ErrGroup is wrapped by every error of a scenario's group tags.
var ErrGroup = errors.New("group")

// GroupTagPrefix starts the tag that puts a scenario in a group: @sauron_group_<name>.
const GroupTagPrefix = "@sauron_group_"

type Source struct {
	Path string
	// Collection is empty for a feature file given directly.
	Collection string
}

// RelativePath is "[<collection>/]<file name>": how a feature is named to a reader.
func (s Source) RelativePath() string {
	if s.Collection == "" {
		return filepath.Base(s.Path)
	}
	return s.Collection + "/" + filepath.Base(s.Path)
}

type FeatureFile struct {
	// ID is a ULID, new at each parse.
	ID   string
	Name string
	// Description is each line of the feature's description trimmed, joined by "\n".
	Description string
	Source      Source
	Contents    []byte
	// Pickles' ids are ULIDs: a pickle's id is its scenario's.
	Pickles []*messages.Pickle
	// Groups is the group of each grouped pickle, by pickle id.
	Groups map[string]string
	// Keywords is each pickle step's keyword as written, And and But included, by step id.
	Keywords map[string]string
	// Lines is each pickle step's line as written, by step id: an outline's rows share theirs.
	Lines map[string]int64
}

// GroupOf is "" for a pickle in no group.
func (f FeatureFile) GroupOf(p *messages.Pickle) string {
	return f.Groups[p.Id]
}

func (f FeatureFile) KeywordOf(s *messages.PickleStep) string {
	return f.Keywords[s.Id]
}

func (f FeatureFile) LineOf(s *messages.PickleStep) int64 {
	return f.Lines[s.Id]
}

// LineError is a problem of a feature file at Line, 0 when it names none.
type LineError struct {
	Line int64
	Err  error
}

func (e *LineError) Error() string {
	return e.Err.Error()
}

func (e *LineError) Unwrap() error {
	return e.Err
}

type Pickle struct {
	Source Source
	*messages.Pickle
}

func (s Pickle) Line() int64 {
	if s.Pickle == nil || s.Pickle.Location == nil {
		return 0
	}
	return s.Pickle.Location.Line
}

// Location is the scenario's "path:line". It is also what finds the same scenario in the plan
// and in a suite: godog parses the files again, so their pickle ids differ.
func (s Pickle) Location() string {
	return fmt.Sprintf("%s:%d", s.Source.Path, s.Line())
}
