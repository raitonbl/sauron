package usecase

import (
	"errors"
	"regexp"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

// A folder name, never hidden.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func nameProblems(name string) []appusecase.FieldError {
	switch {
	case name == "":
		return []appusecase.FieldError{appusecase.InvalidField("name", "is required")}
	case !namePattern.MatchString(name):
		return []appusecase.FieldError{appusecase.InvalidField("name", "1 to 64 letters, digits, dots, underscores and dashes, starting with a letter or a digit")}
	}
	return nil
}

func uriProblems(uri string) []appusecase.FieldError {
	if uri == "" {
		return []appusecase.FieldError{appusecase.InvalidField("uri", "is required")}
	}
	return fieldErrors("uri", service.URIProblems(uri))
}

func refProblems(ref string) []appusecase.FieldError {
	if ref == "" {
		return []appusecase.FieldError{appusecase.InvalidField("ref", "is required")}
	}
	return fieldErrors("ref", service.RefProblems(ref))
}

func subPathProblems(subPath string) []appusecase.FieldError {
	return fieldErrors("subPath", service.SubPathProblems(subPath))
}

func fieldErrors(field string, reasons []string) []appusecase.FieldError {
	var details []appusecase.FieldError
	for _, r := range reasons {
		details = append(details, appusecase.InvalidField(field, r))
	}
	return details
}

// GIT_FAILED with git's error as the message (the REST layer masks it) and its cause; any other error as it is.
func gitErrorOf(err error) error {
	if !errors.Is(err, service.ErrGit) {
		return err
	}
	e := appusecase.Invalid(appusecase.CodeGitFailed, "git failed", err)
	e.FailureCause = string(service.GitCauseOf(err))
	return e
}
