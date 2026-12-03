package lifecycle

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

var errInvalidBranch = errors.New("invalid branch name")

const wildcardLength = 8

const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// The name is random so that two runs do not collide.
func (w *Worktree) randomBranchName(g step.Glob) (string, error) {
	var b strings.Builder
	for _, r := range g.String() {
		switch r {
		case '*':
			b.WriteString(w.randomText(wildcardLength))
		case '?':
			b.WriteString(w.randomText(1))
		default:
			b.WriteRune(r)
		}
	}
	name := b.String()
	if reason := w.invalidBranchReason(name); reason != "" {
		return "", fmt.Errorf("%w: %q from glob %q %s", errInvalidBranch, name, g, reason)
	}
	return name, nil
}

func (w *Worktree) randomText(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))] //nolint:gosec // a branch name, not a secret
	}
	return string(b)
}

func (w *Worktree) invalidBranchReason(name string) string {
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
