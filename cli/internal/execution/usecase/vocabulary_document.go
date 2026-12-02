package usecase

import (
	"fmt"
	"io"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

// cli/api/vocabulary/<version>/ holds the document's JSON Schema.
const (
	vocabularyAPIVersion = "sauron.raitonbl.github.io/v1alpha1"
	vocabularyKind       = "Vocabulary"
)

// Every key is always written, except a sentence's block.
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

// Types are sorted by name, dynamic values by path, sentences by keyword (Given, When, Then), then text, then source.
type VocabularySpec struct {
	Types         []VocabularyType         `json:"types"         yaml:"types"`
	DynamicValues []VocabularyDynamicValue `json:"dynamicValues" yaml:"dynamicValues"`
	Sentences     []VocabularySentence     `json:"sentences"     yaml:"sentences"`
}

type VocabularyType struct {
	Name        string         `json:"name"        yaml:"name"`
	Description string         `json:"description" yaml:"description"`
	Schema      map[string]any `json:"schema"      yaml:"schema"`
	Examples    []string       `json:"examples"    yaml:"examples"`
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
	// Core or the name of the plugin that declares the sentence.
	Source     string                `json:"source"          yaml:"source"`
	Parameters []VocabularyParameter `json:"parameters"      yaml:"parameters"`
	Block      *VocabularyBlock      `json:"block,omitempty" yaml:"block,omitempty"`
}

// Name and Type are both the placeholder as written between its braces: a name in Types, or enum:<choices>. Any
// other Type is a custom type no configuration defines, read as "type defined per project" (ADR-0019).
type VocabularyParameter struct {
	Name string `json:"name" yaml:"name"`
	Type string `json:"type" yaml:"type"`
}

type VocabularyBlock struct {
	Kind string `json:"kind" yaml:"kind"`
	// A table's, when known: a plugin's table declares none.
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

// Writes the document indented by two; JSON leaves <, > and & as they are.
func (v *Vocabulary) Encode(w io.Writer, format string) error {
	if err := appusecase.CheckDocumentFormat(format); err != nil {
		return err
	}
	if err := appusecase.EncodeDocument(w, v, format); err != nil {
		return fmt.Errorf("encode vocabulary: %w", err)
	}
	return nil
}
