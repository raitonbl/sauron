package usecase

import (
	"context"
	"errors"
	"fmt"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	reasonProjectNotAName = "a project's name, not a path"
	reasonProjectNotFound = "no such project"
)

var errNoResolver = errors.New("usecase: no project resolver in this graph")

// The opened project, or the field error "project" that refused it: never both.
type namedProject struct {
	source  *service.ProjectSource
	refusal *appusecase.FieldError
}

// Opens name, a project of home, at commit. A name that is refused or names no project is the refusal; a clone that
// moved since commit is a COMMIT_CHANGED conflict.
func openNamedProject(ctx context.Context, resolver service.ProjectResolver, name, commit string) (namedProject, error) {
	refuse := func(code, reason string) (namedProject, error) {
		return namedProject{refusal: &appusecase.FieldError{Field: "project", Code: code, Reason: reason}}, nil
	}
	switch {
	case name == "":
		return refuse(appusecase.CodeInvalidRequest, "is required")
	case !pkgfs.IsName(name):
		return refuse(appusecase.CodeInvalidRequest, reasonProjectNotAName)
	case resolver == nil:
		return namedProject{}, errNoResolver
	}
	src, err := resolver.Open(ctx, name, commit)
	switch {
	case errors.Is(err, service.ErrProjectNotFound):
		return refuse(appusecase.CodePathNotFound, reasonProjectNotFound)
	case errors.Is(err, service.ErrCommitChanged):
		return namedProject{}, appusecase.CommitChanged()
	case err != nil:
		return namedProject{}, fmt.Errorf("open project %s: %w", name, err)
	}
	return namedProject{source: src}, nil
}

// One field error "scenario" per refused entry of a selection.
func scenarioDetails(err error) []appusecase.FieldError {
	var details []appusecase.FieldError
	for _, e := range joinedErrors(err) {
		details = append(details, appusecase.InvalidField("scenario", e.Error()))
	}
	return details
}

func joinedErrors(err error) []error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return joined.Unwrap()
	}
	return []error{err}
}
