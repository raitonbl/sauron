package usecase

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A project's and an execution's tags and description follow the same rules.
const (
	maxTags              = 5
	maxDescriptionLength = 280
)

var tagPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func NormaliseTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		out = append(out, strings.ToLower(strings.TrimSpace(tag)))
	}
	return out
}

func TagProblems(tags []string) []FieldError {
	var details []FieldError
	if len(tags) > maxTags {
		details = append(details, InvalidField("tags", fmt.Sprintf("more than %d tags", maxTags)))
	}
	for i, tag := range tags {
		field := "tags." + strconv.Itoa(i)
		switch {
		case !tagPattern.MatchString(tag):
			details = append(details, InvalidField(field, "1 to 32 lowercase letters, digits and dashes"))
		case slices.Index(tags, tag) < i:
			details = append(details, InvalidField(field, "appears more than once"))
		}
	}
	return details
}

func DescriptionProblems(description string) []FieldError {
	if utf8.RuneCountInString(description) > maxDescriptionLength {
		return []FieldError{InvalidField("description", fmt.Sprintf("more than %d characters", maxDescriptionLength))}
	}
	return nil
}
