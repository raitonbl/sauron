package step

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupportedGlob is returned for a glob that uses more than `*` and `?`.
var ErrUnsupportedGlob = errors.New("step: unsupported glob")

// Glob is a {glob} value: `*` stands for any run of characters, `/` included, and `?`
// for any one character. Character classes and escapes are not supported. The zero
// Glob matches only the empty name.
type Glob struct {
	pattern string
}

// ParseGlob reads s as a Glob.
func ParseGlob(s string) (Glob, error) {
	if strings.ContainsAny(s, `[]\`) {
		return Glob{}, fmt.Errorf("%w: %q: only * and ? are supported", ErrUnsupportedGlob, s)
	}
	return Glob{pattern: s}, nil
}

// Match reports whether name fits g. A glob without `*` or `?` matches only itself.
func (g Glob) Match(name string) bool {
	p, s := []rune(g.pattern), []rune(name)
	pi, si := 0, 0
	// star is the position of the last `*` seen, and mark where its run began in s.
	star, mark := -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case star >= 0:
			mark++
			pi, si = star+1, mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

func (g Glob) String() string { return g.pattern }

func (g Glob) MarshalText() ([]byte, error) { return []byte(g.pattern), nil }

func (g *Glob) UnmarshalText(text []byte) error {
	parsed, err := ParseGlob(string(text))
	if err != nil {
		return err
	}
	*g = parsed
	return nil
}
