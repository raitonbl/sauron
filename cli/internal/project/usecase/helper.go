package usecase

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

const (
	defaultRef           = "main"
	maxURILength         = 2048
	maxRefLength         = 255
	maxDescriptionLength = 280
	maxTags              = 5
	// rest's code for a member a patch cannot change; a local project's ref is refused with it too.
	codeAttributeNotPatchable = "ATTRIBUTE_NOT_PATCHABLE"
	reasonSubPath             = "a relative path inside the repository, / separated, with no . or .. segment"
)

var (
	// A folder name, never hidden.
	namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	tagPattern  = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

func invalidField(field, reason string) appusecase.FieldError {
	return appusecase.FieldError{Field: field, Code: appusecase.CodeInvalidRequest, Reason: reason}
}

func nameProblems(name string) []appusecase.FieldError {
	switch {
	case name == "":
		return []appusecase.FieldError{invalidField("name", "is required")}
	case !namePattern.MatchString(name):
		return []appusecase.FieldError{invalidField("name", "1 to 64 letters, digits, dots, underscores and dashes, starting with a letter or a digit")}
	}
	return nil
}

// A URI or a ref reaches git after "--", and one starting with - is refused besides, so neither reads as an option.
func uriProblems(uri string) []appusecase.FieldError {
	if uri == "" {
		return []appusecase.FieldError{invalidField("uri", "is required")}
	}
	details := argumentProblems("uri", uri, maxURILength)
	// No token may reach the marker, the API or a report.
	if hasUserinfo(uri) {
		details = append(details, invalidField("uri", "credentials go in git's credential helper, not in the URI"))
	}
	return details
}

func refProblems(ref string) []appusecase.FieldError {
	if ref == "" {
		return []appusecase.FieldError{invalidField("ref", "is required")}
	}
	return argumentProblems("ref", ref, maxRefLength)
}

func argumentProblems(field, value string, maxLength int) []appusecase.FieldError {
	var details []appusecase.FieldError
	if utf8.RuneCountInString(value) > maxLength {
		details = append(details, invalidField(field, fmt.Sprintf("more than %d characters", maxLength)))
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		details = append(details, invalidField(field, "holds whitespace or a control character"))
	}
	if strings.HasPrefix(value, "-") {
		details = append(details, invalidField(field, "must not start with -"))
	}
	return details
}

func subPathProblems(subPath string) []appusecase.FieldError {
	if subPath == "" {
		return nil
	}
	if strings.Contains(subPath, `\`) || slices.ContainsFunc(strings.Split(subPath, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return []appusecase.FieldError{invalidField("subPath", reasonSubPath)}
	}
	return nil
}

func descriptionProblems(description string) []appusecase.FieldError {
	if utf8.RuneCountInString(description) > maxDescriptionLength {
		return []appusecase.FieldError{invalidField("description", fmt.Sprintf("more than %d characters", maxDescriptionLength))}
	}
	return nil
}

func normalisedTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		out = append(out, strings.ToLower(strings.TrimSpace(tag)))
	}
	return out
}

// As an execution's tags.
func tagProblems(tags []string) []appusecase.FieldError {
	var details []appusecase.FieldError
	if len(tags) > maxTags {
		details = append(details, invalidField("tags", fmt.Sprintf("more than %d tags", maxTags)))
	}
	for i, tag := range tags {
		field := "tags." + strconv.Itoa(i)
		switch {
		case !tagPattern.MatchString(tag):
			details = append(details, invalidField(field, "1 to 32 lowercase letters, digits and dashes"))
		case slices.Index(tags, tag) < i:
			details = append(details, invalidField(field, "appears more than once"))
		}
	}
	return details
}

// GIT_FAILED with git's error, masked, as the message; any other error as it is.
func gitErrorOf(mask *config.SecretMask, err error) error {
	if !errors.Is(err, git.ErrGit) {
		return err
	}
	refused := appusecase.Invalid(appusecase.CodeGitFailed, "git failed", err)
	refused.Message = mask.Mask(refused.Message)
	return refused
}

// Looks at the authority without url.Parse: git hands a URI that fails to parse to curl, which still sends the credentials.
func hasUserinfo(uri string) bool {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok || !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") {
		return false
	}
	authority, _, _ := strings.Cut(rest, "/")
	authority, _, _ = strings.Cut(authority, "?")
	authority, _, _ = strings.Cut(authority, "#")
	return strings.Contains(authority, "@")
}
