package vocabulary

// The version and kind of the document; cli/api/vocabulary/<version>/ holds its JSON
// Schema.
const (
	apiVersion = "hecate.delfimarime.github.io/v1alpha1"
	kind       = "Vocabulary"
)

// Request asks for the vocabulary of the configured repository, engine and plugins.
type Request struct{}

// Result is the vocabulary document.
type Result = Vocabulary

// Vocabulary is the document: every key is always written but a sentence's block.
type Vocabulary struct {
	APIVersion string   `json:"apiVersion" yaml:"apiVersion"`
	Kind       string   `json:"kind"       yaml:"kind"`
	Metadata   Metadata `json:"metadata"   yaml:"metadata"`
	Spec       Spec     `json:"spec"       yaml:"spec"`
}

// Metadata says what the vocabulary is of.
type Metadata struct {
	CLI CLI `json:"cli" yaml:"cli"`
	// Repository is the repository's kind.
	Repository string `json:"repository" yaml:"repository"`
	// Engine is the name of the engine the scenarios run on.
	Engine string `json:"engine" yaml:"engine"`
}

// CLI is the binary that wrote the document.
type CLI struct {
	Version string `json:"version" yaml:"version"`
	Hash    string `json:"hash"    yaml:"hash"`
}

// Spec is the vocabulary: types sorted by name, dynamic values by path, sentences by
// keyword (Given, When, Then), then text, then source.
type Spec struct {
	Types         []Type         `json:"types"         yaml:"types"`
	DynamicValues []DynamicValue `json:"dynamicValues" yaml:"dynamicValues"`
	Sentences     []Sentence     `json:"sentences"     yaml:"sentences"`
}

// Type is a placeholder type, built in or defined by the configuration.
type Type struct {
	Name        string         `json:"name"        yaml:"name"`
	Description string         `json:"description" yaml:"description"`
	Schema      map[string]any `json:"schema"      yaml:"schema"`
	Builtin     bool           `json:"builtin"     yaml:"builtin"`
}

// DynamicValue is a field a dynamic value may read.
type DynamicValue struct {
	Path        string `json:"path"        yaml:"path"`
	Description string `json:"description" yaml:"description"`
}

// Sentence is a sentence a step may be written with.
type Sentence struct {
	Keyword     string `json:"keyword"     yaml:"keyword"`
	Text        string `json:"text"        yaml:"text"`
	Description string `json:"description" yaml:"description"`
	Example     string `json:"example"     yaml:"example"`
	// Source is core or the name of the plugin that declares the sentence.
	Source     string      `json:"source"          yaml:"source"`
	Parameters []Parameter `json:"parameters"      yaml:"parameters"`
	Block      *Block      `json:"block,omitempty" yaml:"block,omitempty"`
}

// sourceCore is the source of Hecate's own sentences.
const sourceCore = "core"

// Parameter is a placeholder of a sentence. Name is the placeholder as written between
// its braces, and so is Type: a name in Types, or enum:<choices> for the enum type.
type Parameter struct {
	Name string `json:"name" yaml:"name"`
	Type string `json:"type" yaml:"type"`
}

// Block is the block a sentence's step carries under it.
type Block struct {
	// Kind is table or docstring.
	Kind string `json:"kind" yaml:"kind"`
	// Columns are a table's, when known: a plugin's table declares none.
	Columns []Column `json:"columns,omitempty" yaml:"columns,omitempty"`
}

// The kinds of Block.
const (
	blockTable     = "table"
	blockDocString = "docstring"
)

// Column is a column of a sentence's table.
type Column struct {
	Name     string `json:"name"     yaml:"name"`
	Required bool   `json:"required" yaml:"required"`
	// Type is the type of its cells, written as Parameter.Type.
	Type string `json:"type" yaml:"type"`
}
