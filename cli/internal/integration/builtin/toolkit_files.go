package builtin

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

// A textCheck reads content and says what it fails to do, "" when it holds.
type textCheck func(content io.Reader) (string, error)

func (t *toolkit) contains(text string) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Contains(content, text)
		return t.failureUnlessHeld(found, err, fmt.Sprintf("does not contain %q", text))
	}
}

func (t *toolkit) notContains(text string) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Contains(content, text)
		return t.failureUnlessHeld(!found, err, fmt.Sprintf("contains %q", text))
	}
}

func (t *toolkit) matches(re *regexp.Regexp) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Matches(content, re)
		return t.failureUnlessHeld(found, err, "does not match `"+re.String()+"`")
	}
}

func (t *toolkit) notMatches(re *regexp.Regexp) textCheck {
	return func(content io.Reader) (string, error) {
		found, err := workspace.Matches(content, re)
		return t.failureUnlessHeld(!found, err, "matches `"+re.String()+"`")
	}
}

func (t *toolkit) failureUnlessHeld(held bool, err error, failed string) (string, error) {
	if err != nil || held {
		return "", err
	}
	return failed, nil
}

func (t *toolkit) notMet(what, failure string) error {
	if failure == "" {
		return nil
	}
	return fmt.Errorf("%w: %s %s", expect.ErrNotMet, what, failure)
}

func (t *toolkit) checkText(what string, content io.Reader, check textCheck) error {
	failure, err := check(content)
	if err != nil {
		return err
	}
	return t.notMet(what, failure)
}

func (t *toolkit) onFileText(alias string, check textCheck) error {
	return t.onFile(alias, func(p string) error {
		failure, err := t.checkFile(p, check)
		if err != nil {
			return fmt.Errorf("builtin: file %s: %w", alias, err)
		}
		return t.notMet("file "+alias, failure)
	})
}

func (t *toolkit) checkFile(p string, check textCheck) (string, error) {
	f, err := os.Open(p) //nolint:gosec // a scenario file, named by the State
	if err != nil {
		return "", err //nolint:wrapcheck // onFileText names the file
	}
	defer func() { _ = f.Close() }()
	return check(f)
}

func (t *toolkit) FileShouldContain(_ context.Context, file, text string) error {
	return t.onFileText(file, t.contains(text))
}

func (t *toolkit) FileShouldNotContain(_ context.Context, file, text string) error {
	return t.onFileText(file, t.notContains(text))
}

func (t *toolkit) FileShouldMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onFileText(file, t.matches(re))
}

func (t *toolkit) FileShouldNotMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onFileText(file, t.notMatches(re))
}
