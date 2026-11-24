package builtin

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// A textCheck reads content and says what it fails to do, "" when it holds.
type textCheck func(content io.Reader) (string, error)

func contains(text string) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Contains(content, text)
		return verdict(found, err, fmt.Sprintf("does not contain %q", text))
	}
}

func notContains(text string) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Contains(content, text)
		return verdict(!found, err, fmt.Sprintf("contains %q", text))
	}
}

func matches(re *regexp.Regexp) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Matches(content, re)
		return verdict(found, err, "does not match `"+re.String()+"`")
	}
}

func notMatches(re *regexp.Regexp) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Matches(content, re)
		return verdict(!found, err, "matches `"+re.String()+"`")
	}
}

// verdict is failed unless the check held; a read that failed decides nothing.
func verdict(held bool, err error, failed string) (string, error) {
	if err != nil || held {
		return "", err
	}
	return failed, nil
}

func notMet(what, failure string) error {
	if failure == "" {
		return nil
	}
	return fmt.Errorf("%w: %s %s", expect.ErrNotMet, what, failure)
}

func checkText(what string, content io.Reader, check textCheck) error {
	failure, err := check(content)
	if err != nil {
		return err
	}
	return notMet(what, failure)
}

func (t *toolkit) onText(alias string, check textCheck) error {
	return t.onFile(alias, func(p string) error {
		failure, err := checkFile(p, check)
		if err != nil {
			return fmt.Errorf("builtin: file %s: %w", alias, err)
		}
		return notMet("file "+alias, failure)
	})
}

func checkFile(p string, check textCheck) (string, error) {
	f, err := os.Open(p) //nolint:gosec // a scenario file, named by the State
	if err != nil {
		return "", err //nolint:wrapcheck // onText names the file
	}
	defer func() { _ = f.Close() }()
	return check(f)
}

func (t *toolkit) FileShouldContain(_ context.Context, file, text string) error {
	return t.onText(file, contains(text))
}

func (t *toolkit) FileShouldNotContain(_ context.Context, file, text string) error {
	return t.onText(file, notContains(text))
}

func (t *toolkit) FileShouldMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onText(file, matches(re))
}

func (t *toolkit) FileShouldNotMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onText(file, notMatches(re))
}
