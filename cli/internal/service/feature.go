package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	messages "github.com/cucumber/messages/go/v34"
)

var ErrGroupTag = errors.New("group")

const GroupTagPrefix = "@sauron_group_"

type FeatureSource struct {
	Path string
	// Empty for a feature file given directly.
	Collection string
	// When set, the file is read through it, at Path relative to its directory.
	Root *os.Root
}

// "[<collection>/]<file name>".
func (s FeatureSource) DisplayPath() string {
	if s.Collection == "" {
		return filepath.Base(s.Path)
	}
	return s.Collection + "/" + filepath.Base(s.Path)
}

type FeatureFile struct {
	// A ULID, new at each parse.
	ID          string
	Name        string
	Description string
	Source      FeatureSource
	Contents    []byte
	// Each id is a ULID: a pickle's id is its scenario's.
	Pickles         []*messages.Pickle
	GroupByPickleID map[string]string
	// As written, And and But included.
	KeywordByStepID map[string]string
	// An outline's rows share their step's line.
	LineByStepID map[string]int64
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
