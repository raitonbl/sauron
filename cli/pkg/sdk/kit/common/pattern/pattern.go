// Package pattern reads the glob patterns of the language: `*` stands for any run of
// characters, `/` included, and `?` for any one character. It checks them, matches
// names against them, and generates branch names that fit them.
package pattern

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrUnsupportedPattern is returned for a pattern that uses more of glob than `*` and `?`.
var ErrUnsupportedPattern = errors.New("pattern: unsupported pattern")

// ValidPattern checks a pattern of the language: a glob where `*` stands for any run of
// characters, `/` included, and `?` for any one character. Character classes and
// escapes are not supported.
func ValidPattern(pattern string) error {
	if strings.ContainsAny(pattern, `[]\`) {
		return fmt.Errorf("%w: %q: only * and ? are supported", ErrUnsupportedPattern, pattern)
	}
	return nil
}

// Matches reports whether name fits pattern, which ValidPattern accepts. A pattern
// without `*` or `?` matches only itself.
func Matches(pattern, name string) bool {
	var re strings.Builder
	re.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '*':
			re.WriteString("(?s:.*)")
		case '?':
			re.WriteString("(?s:.)")
		default:
			re.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	re.WriteString("$")
	return regexp.MustCompile(re.String()).MatchString(name)
}
