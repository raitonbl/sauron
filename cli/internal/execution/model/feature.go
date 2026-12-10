package model

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	messages "github.com/cucumber/messages/go/v34"
)

type FeatureSource struct {
	Path string
	// Empty for a feature file given directly.
	Project string
	// The project's sub-folder that holds the file, "" at its root. Left out of a kept execution's record when
	// empty, so a record of a root-only project reads as it always did.
	Dir string `json:",omitempty"`
	// When set, the file is read through it by its Name.
	Root *os.Root
}

// The file's path in its project, '/' separated: "a.feature" at its root, "sub/a.feature" in a sub-folder.
func (s FeatureSource) Name() string {
	return path.Join(s.Dir, filepath.Base(s.Path))
}

// "[<project>/]<name>".
func (s FeatureSource) DisplayPath() string {
	if s.Project == "" {
		return s.Name()
	}
	return s.Project + "/" + s.Name()
}

type FeatureFile struct {
	// A ULID, new at each parse.
	ID          string
	Name        string
	Description string
	// The preset the feature's own tag names, "" when none.
	Preset   string
	Source   FeatureSource
	Contents []byte
	// Each id is a ULID: a pickle's id is its scenario's.
	Pickles         []*messages.Pickle
	GroupByPickleID map[string]string
	// As written, And and But included.
	KeywordByStepID map[string]string
	// An outline's rows share their step's line.
	LineByStepID map[string]int64
	// An outline's rows share their scenario.
	ScenarioByPickleID map[string]WrittenScenario
}

// A scenario as its file writes it.
type WrittenScenario struct {
	// Its first tag's when it has tags.
	FirstLine int64
	// The last of its steps or of its examples.
	LastLine int64
	// Its feature's, its rule's and its own, each once, with the "@"; not its examples'.
	Tags []string
}

// Empty for a pickle in no group.
func (f FeatureFile) GroupOf(p *messages.Pickle) string {
	return f.GroupByPickleID[p.Id]
}

func (f FeatureFile) KeywordOf(s *messages.PickleStep) string {
	return f.KeywordByStepID[s.Id]
}

func (f FeatureFile) LineOf(s *messages.PickleStep) int64 {
	return f.LineByStepID[s.Id]
}

// A problem of a feature file at Line, 0 when it names none.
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

type SourcedPickle struct {
	Source FeatureSource
	*messages.Pickle
}

func (p SourcedPickle) Line() int64 {
	if p.Pickle == nil || p.Pickle.Location == nil {
		return 0
	}
	return p.Pickle.Location.Line
}

// The scenario's "path:line". It is also what finds the same scenario in the plan
// and in a suite: godog parses the files again, so their pickle ids differ.
func (p SourcedPickle) Location() string {
	return fmt.Sprintf("%s:%d", p.Source.Path, p.Line())
}
