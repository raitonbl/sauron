package usecase

import (
	"errors"

	"github.com/raitonbl/sauron/cli/internal/project/model"
)

// shortcut: the contract's stubs fail with it until their use case is implemented.
var errNotImplemented = errors.New("project: not implemented")

type Project struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// The project's folder in home, which Remove deletes.
	Path             string   `json:"path"`
	Description      string   `json:"description,omitempty"`
	Tags             []string `json:"tags"`
	NumberOfFeatures int      `json:"numberOfFeatures"`
	URI              string   `json:"uri,omitempty"`
	Ref              string   `json:"ref,omitempty"`
	SubPath          string   `json:"subPath,omitempty"`
}

// Exported so console builds the same result.
func NewProject(s model.Summary) Project {
	return Project{
		Name:             s.Name,
		Kind:             s.Kind,
		Path:             s.Path,
		Description:      s.Description,
		Tags:             append([]string{}, s.Tags...),
		NumberOfFeatures: s.NumberOfFeatures,
		URI:              s.URI,
		Ref:              s.Ref,
		SubPath:          s.SubPath,
	}
}
