package usecase

import (
	"errors"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
)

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
	// The marker's addedAt; a local project's is when its folder was last changed.
	AddedAt time.Time `json:"addedAt,omitzero"`
	// A Git project's clone holds preset files that differ from its commit's, which a fetch discards; a GET's only.
	PresetsChanged bool `json:"presetsChanged,omitzero"`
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
		AddedAt:          s.AddedAt,
		PresetsChanged:   s.PresetsChanged,
	}
}

// The refusal of what a project service refused, shared by the use cases that name a project.
func projectErrorOf(name string, err error) error {
	switch {
	case errors.Is(err, execservice.ErrProjectNotFound):
		return appusecase.NotFound("project", name)
	case errors.Is(err, execservice.ErrProjectRunning):
		return appusecase.Conflict(appusecase.CodeProjectRunning, "an execution of the project runs")
	case errors.Is(err, execservice.ErrCommitChanged):
		return appusecase.CommitChanged()
	case errors.Is(err, execservice.ErrShuttingDown):
		return appusecase.ShuttingDown()
	}
	return err
}
