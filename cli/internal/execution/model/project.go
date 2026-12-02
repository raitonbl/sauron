package model

import (
	"maps"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const (
	ProjectKindLocal = "local"
	ProjectKindGit   = "git"
)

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
	if p.URI != "" {
		return p.URI
	}
	return p.Path
}

// Each parameter's value: a given one that is not blank, else the values file's, else the index default.
func (p Project) ParameterValues(given map[string]string) map[string]string {
	out := maps.Clone(given)
	if out == nil {
		out = map[string]string{}
	}
	blank := func(name string) bool { return strings.TrimSpace(out[name]) == "" }
	for name, v := range p.Values {
		if blank(name) && strings.TrimSpace(v) != "" {
			out[name] = v
		}
	}
	for name, param := range p.Parameters {
		if blank(name) && param.Default != nil {
			out[name] = config.ValueText(param.Default)
		}
	}
	return out
}

// The configuration's types with the project's over them.
func (p Project) MergedTypes(configured map[string]config.Type) map[string]config.Type {
	if len(p.Types) == 0 {
		return maps.Clone(configured)
	}
	out := maps.Clone(configured)
	if out == nil {
		out = map[string]config.Type{}
	}
	maps.Copy(out, p.Types)
	return out
}
