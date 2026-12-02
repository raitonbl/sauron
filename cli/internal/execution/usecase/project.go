package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const (
	reasonProjectNotAName = "a project's name, not a path"
	reasonProjectNotFound = "no such project"
)

var errNoResolver = errors.New("usecase: no project resolver in this graph")

// Opens name, a project of home, at commit. A name that is refused or names no project is the field error
// "project"; a clone that moved since commit is a COMMIT_CHANGED conflict.
func openNamedProject(ctx context.Context, resolver service.ProjectResolver, name, commit string) (*service.ProjectSource, *appusecase.FieldError, error) {
	refuse := func(code, reason string) (*service.ProjectSource, *appusecase.FieldError, error) {
		return nil, &appusecase.FieldError{Field: "project", Code: code, Reason: reason}, nil
	}
	switch {
	case name == "":
		return refuse(appusecase.CodeInvalidRequest, "is required")
	case name == "." || name == ".." || strings.ContainsAny(name, `/\`):
		return refuse(appusecase.CodeInvalidRequest, reasonProjectNotAName)
	case resolver == nil:
		return nil, nil, errNoResolver
	}
	src, err := resolver.Open(ctx, name, commit)
	switch {
	case errors.Is(err, service.ErrProjectNotFound):
		return refuse(appusecase.CodePathNotFound, reasonProjectNotFound)
	case errors.Is(err, service.ErrCommitChanged):
		return nil, nil, appusecase.Conflict(appusecase.CodeCommitChanged, "the project was fetched again: fetch it again")
	case err != nil:
		return nil, nil, fmt.Errorf("open project %s: %w", name, err)
	}
	return src, nil, nil
}

// One field error "scenario" per refused entry of a selection.
func scenarioDetails(err error) []appusecase.FieldError {
	var details []appusecase.FieldError
	for _, e := range joinedErrors(err) {
		details = append(details, appusecase.FieldError{Field: "scenario", Code: appusecase.CodeInvalidRequest, Reason: e.Error()})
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
