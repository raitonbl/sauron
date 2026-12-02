package model

import (
	"errors"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const (
	ProjectKindLocal = "local"
	ProjectKindGit   = "git"
)

// shortcut: the contract's stubs fail with it until their track implements them.
var errNotImplemented = errors.New("model: not implemented")

// What execution knows of a project. Project's service reads it from the index, the values file and, for a Git
// project, its marker; execution never reads those files itself.
type Project struct {
	// The folder's name in <home>/projects; on the command line, the name its run takes. "" for a feature file run
	// on its own.
	Name string
	Kind string
	// The folder the project is read from: in home, the command line's path, or a temporary clone.
	Path string
	// A Git project's source; empty for a local one. Commit is the pinned commit the source reads.
	URI, Ref, SubPath, Commit string
	// The marker's override when set, else the index's.
	Description string
	Tags        []string
	// The index's, as config.ReadIndex decodes them; nil without an index.
	Parameters map[string]config.Parameter
	Types      map[string]config.Type
	// The values file's, as text, by parameter name; nil without one.
	Values map[string]string
	// The names found, "" when absent: index.yaml or index.json, values.yaml or values.json.
	IndexFile, ValuesFile string
	// By file name: one *config.SyntaxError, or one error per problem joined. Validation reports them.
	Problems map[string]error
}

// A Git project's URI, else its folder: the Report dialog's project URI and an execution's Path.
func (p Project) Location() string {
	panic(errNotImplemented)
}

// Each parameter's value: a given one that is not blank, else the values file's, else the index default.
func (p Project) ParameterValues(given map[string]string) map[string]string {
	panic(errNotImplemented)
}

// The configuration's types with the project's over them.
func (p Project) MergedTypes(configured map[string]config.Type) map[string]config.Type {
	panic(errNotImplemented)
}
