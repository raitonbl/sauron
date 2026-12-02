package usecase

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

const (
	maxURILength  = 2048
	maxRefLength  = 255
	reasonSubPath = "a relative path inside the repository, / separated, with no . or .. segment"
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

// A URI or a ref reaches git after "--", and one starting with - is refused besides, so neither reads as an option.
func uriProblems(uri string) []appusecase.FieldError {
	if uri == "" {
		return []appusecase.FieldError{appusecase.InvalidField("uri", "is required")}
	}
	details := argumentProblems("uri", uri, maxURILength)
	// No token may reach the marker, the API or a report.
	if service.HasUserinfo(uri) {
		details = append(details, appusecase.InvalidField("uri", "credentials go in git's credential helper, not in the URI"))
	}
	return details
}

func refProblems(ref string) []appusecase.FieldError {
	if ref == "" {
		return []appusecase.FieldError{appusecase.InvalidField("ref", "is required")}
	}
	return argumentProblems("ref", ref, maxRefLength)
}

func argumentProblems(field, value string, maxLength int) []appusecase.FieldError {
	var details []appusecase.FieldError
	if utf8.RuneCountInString(value) > maxLength {
		details = append(details, appusecase.InvalidField(field, fmt.Sprintf("more than %d characters", maxLength)))
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		details = append(details, appusecase.InvalidField(field, "holds whitespace or a control character"))
	}
	if strings.HasPrefix(value, "-") {
		details = append(details, appusecase.InvalidField(field, "must not start with -"))
	}
	return details
}

func subPathProblems(subPath string) []appusecase.FieldError {
	if subPath == "" {
		return nil
	}
	if strings.Contains(subPath, `\`) || slices.ContainsFunc(strings.Split(subPath, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return []appusecase.FieldError{appusecase.InvalidField("subPath", reasonSubPath)}
	}
	return nil
}

// GIT_FAILED with git's error as the message (the REST layer masks it); any other error as it is.
func gitErrorOf(err error) error {
	if !errors.Is(err, git.ErrGit) {
		return err
	}
	return appusecase.Invalid(appusecase.CodeGitFailed, "git failed", err)
}
