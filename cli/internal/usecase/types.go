package usecase

import (
	"github.com/delfimarime/sauron/cli/internal/service"
)

type RunRequest struct {
	Path      string
	ReportDir string
	// Monitor and Drain may be nil.
	Monitor service.Monitor
	Drain   <-chan struct{}
}

type RunResult = service.ExecutionResult

type ValidateRequest struct {
	Path string
}

type ValidateResult struct {
	Features []ValidateFeatureReport
}

func (u *ValidateResult) Valid() bool {
	for _, f := range u.Features {
		if f.Err != nil {
			return false
		}
	}
	return true
}

type ValidateFeatureReport struct {
	Source    service.Source
	Scenarios int
	Err       error
}

// The version and kind of the document; cli/api/vocabulary/<version>/ holds its JSON
// Schema.
const (
	vocabularyAPIVersion = "sauron.delfimarime.github.io/v1alpha1"
	vocabularyKind       = "Vocabulary"
)

type VocabularyRequest struct{}

type VocabularyResult = Vocabulary

// Vocabulary is the document: every key is always written but a sentence's block.
type Vocabulary struct {
	APIVersion string             `json:"apiVersion" yaml:"apiVersion"`
	Kind       string             `json:"kind"       yaml:"kind"`
	Metadata   VocabularyMetadata `json:"metadata"   yaml:"metadata"`
	Spec       VocabularySpec     `json:"spec"       yaml:"spec"`
}

type VocabularyMetadata struct {
	CLI        VocabularyCLI `json:"cli" yaml:"cli"`
	Repository string        `json:"repository" yaml:"repository"`
	Engine     string        `json:"engine" yaml:"engine"`
}

type VocabularyCLI struct {
	Version string `json:"version" yaml:"version"`
	Hash    string `json:"hash"    yaml:"hash"`
}

// VocabularySpec is the vocabulary: types sorted by name, dynamic values by path, sentences by
// keyword (Given, When, Then), then text, then source.
type VocabularySpec struct {
	Types         []VocabularyType         `json:"types"         yaml:"types"`
	DynamicValues []VocabularyDynamicValue `json:"dynamicValues" yaml:"dynamicValues"`
	Sentences     []VocabularySentence     `json:"sentences"     yaml:"sentences"`
}

type VocabularyType struct {
	Name        string         `json:"name"        yaml:"name"`
	Description string         `json:"description" yaml:"description"`
	Schema      map[string]any `json:"schema"      yaml:"schema"`
	Builtin     bool           `json:"builtin"     yaml:"builtin"`
}

type VocabularyDynamicValue struct {
	Path        string `json:"path"        yaml:"path"`
	Description string `json:"description" yaml:"description"`
}

type VocabularySentence struct {
	Keyword     string `json:"keyword"     yaml:"keyword"`
	Text        string `json:"text"        yaml:"text"`
	Description string `json:"description" yaml:"description"`
	Example     string `json:"example"     yaml:"example"`
	// Source is core or the name of the plugin that declares the sentence.
	Source     string                `json:"source"          yaml:"source"`
	Parameters []VocabularyParameter `json:"parameters"      yaml:"parameters"`
	Block      *VocabularyBlock      `json:"block,omitempty" yaml:"block,omitempty"`
}

// VocabularyParameter is a placeholder of a sentence. Name is the placeholder as written between
// its braces, and so is Type: a name in Types, or enum:<choices> for the enum type.
type VocabularyParameter struct {
	Name string `json:"name" yaml:"name"`
	Type string `json:"type" yaml:"type"`
}

type VocabularyBlock struct {
	Kind string `json:"kind" yaml:"kind"`
	// Columns are a table's, when known: a plugin's table declares none.
	Columns []VocabularyColumn `json:"columns,omitempty" yaml:"columns,omitempty"`
}

const (
	vocabularyBlockTable     = "table"
	vocabularyBlockDocString = "docstring"
)

type VocabularyColumn struct {
	Name     string `json:"name"     yaml:"name"`
	Required bool   `json:"required" yaml:"required"`
	Type     string `json:"type" yaml:"type"`
}
