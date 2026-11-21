package workflow

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
)

var (
	// ErrInvalidBranch is returned when a pattern cannot give a valid Git branch name.
	ErrInvalidBranch = errors.New("workflow: invalid branch name")
)

// suffixLength is how many characters a `*` stands for in a generated branch name.
const suffixLength = 8

// alphabet is what generated characters are drawn from: safe in any branch name.
const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// BranchMatching returns a new branch name that fits a glob pattern, for `a new branch
// matching {{.pattern}}`: each `*` becomes a random run of letters and digits, and
// each `?` one random letter or digit. "release/*" gives, for example,
// "release/k3x9q2mf". The name is random so that two runs do not collide.
func BranchMatching(pattern string) (string, error) {
	if err := ValidPattern(pattern); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(random(suffixLength))
		case '?':
			b.WriteString(random(1))
		default:
			b.WriteRune(r)
		}
	}
	name := b.String()
	if reason := invalidBranch(name); reason != "" {
		return "", fmt.Errorf("%w: %q from pattern %q %s", ErrInvalidBranch, name, pattern, reason)
	}
	return name, nil
}

func random(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))] //nolint:gosec // a branch name, not a secret
	}
	return string(b)
}

// invalidBranch says which rule of git check-ref-format a generated name breaks, or
// returns "" when it breaks none.
func invalidBranch(name string) string {
	switch {
	case name == "" || name == "@":
		return "is empty"
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/"):
		return "starts or ends with /"
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock"):
		return "ends with . or .lock"
	case strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{"):
		return "contains .., // or @{"
	case strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r == 0x7f || strings.ContainsRune("~^:?*", r) }):
		return "contains a space, a control character or one of ~^:?*"
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(part, ".") {
			return "has a component that starts with a dot"
		}
	}
	return ""
}
