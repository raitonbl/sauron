package usecase

import (
	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
)

// RunRequest names what to run.
type RunRequest struct {
	// Paths are books (directories) or feature files.
	Paths []string
	// LogDir, when set, receives one execution log per scenario:
	// <LogDir>/[<book>/]<feature>/<scenario>.log.
	LogDir string
}

// RunResult is the outcome of every unit, in the order given.
type RunResult = orchestrator.Result

// ValidateRequest names what to validate.
type ValidateRequest struct {
	// Paths are books (directories) or feature files.
	Paths []string
}

// ValidateResult reports every unit, in the order given.
type ValidateResult struct {
	Units []ValidateUnitReport
}

// Valid tells whether every unit is valid.
func (r *ValidateResult) Valid() bool {
	for _, u := range r.Units {
		if !u.Valid() {
			return false
		}
	}
	return true
}

// ValidateUnitReport is the verdict on one unit and each of its feature files.
type ValidateUnitReport struct {
	Unit     orchestrator.Unit
	Features []ValidateFeatureReport
}

// Valid tells whether every feature file of the unit is valid.
func (u ValidateUnitReport) Valid() bool {
	for _, f := range u.Features {
		if f.Err != nil {
			return false
		}
	}
	return true
}

// ValidateFeatureReport is the verdict on one feature file: Err is nil when it is valid.
type ValidateFeatureReport struct {
	Source    language.Source
	Scenarios int
	Err       error
}

// The version and kind of the document; cli/api/vocabulary/<version>/ holds its JSON
// Schema.
const (
	vocabularyAPIVersion = "sauron.delfimarime.github.io/v1alpha1"
	vocabularyKind       = "Vocabulary"
)

// VocabularyRequest asks for the vocabulary of the configured repository, engine and plugins.
type VocabularyRequest struct{}

// VocabularyResult is the vocabulary document.
type VocabularyResult = Vocabulary

// Vocabulary is the document: every key is always written but a sentence's block.
type Vocabulary struct {
	APIVersion string             `json:"apiVersion" yaml:"apiVersion"`
	Kind       string             `json:"kind"       yaml:"kind"`
	Metadata   VocabularyMetadata `json:"metadata"   yaml:"metadata"`
	Spec       VocabularySpec     `json:"spec"       yaml:"spec"`
}

// VocabularyMetadata says what the vocabulary is of.
type VocabularyMetadata struct {
	CLI VocabularyCLI `json:"cli" yaml:"cli"`
	// Repository is the repository's kind.
	Repository string `json:"repository" yaml:"repository"`
	// Engine is the name of the engine the scenarios run on.
	Engine string `json:"engine" yaml:"engine"`
}

// VocabularyCLI is the binary that wrote the document.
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

// VocabularyType is a placeholder type, built in or defined by the configuration.
type VocabularyType struct {
	Name        string         `json:"name"        yaml:"name"`
	Description string         `json:"description" yaml:"description"`
	Schema      map[string]any `json:"schema"      yaml:"schema"`
	Builtin     bool           `json:"builtin"     yaml:"builtin"`
}

// VocabularyDynamicValue is a field a dynamic value may read.
type VocabularyDynamicValue struct {
	Path        string `json:"path"        yaml:"path"`
	Description string `json:"description" yaml:"description"`
}

// VocabularySentence is a sentence a step may be written with.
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

// VocabularyBlock is the block a sentence's step carries under it.
type VocabularyBlock struct {
	// Kind is table or docstring.
	Kind string `json:"kind" yaml:"kind"`
	// Columns are a table's, when known: a plugin's table declares none.
	Columns []VocabularyColumn `json:"columns,omitempty" yaml:"columns,omitempty"`
}

// The kinds of Block.
const (
	vocabularyBlockTable     = "table"
	vocabularyBlockDocString = "docstring"
)

// VocabularyColumn is a column of a sentence's table.
type VocabularyColumn struct {
	Name     string `json:"name"     yaml:"name"`
	Required bool   `json:"required" yaml:"required"`
	// Type is the type of its cells, written as Parameter.Type.
	Type string `json:"type" yaml:"type"`
}
