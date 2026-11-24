package execution

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/delfimarime/sauron/cli/internal/service"
)

var errNoLog = errors.New("execution: no log")

// directoryLogs writes each scenario's log to
//
//	<dir>/<book>/[<subdirectory>/]<feature file name>/<scenario>.log  for a book's feature
//	<dir>/<feature file name>/<scenario>.log                           for a feature given directly
//
// A second scenario with the same file name, such as another row of a Scenario Outline
// whose name has no placeholder, gets <scenario>[2].log, then [3] and so on, in the order
// written: the paths are fixed before any scenario runs, so they do not depend on which
// scenario starts first.
type directoryLogs struct {
	paths map[logKey]string
}

type logKey struct {
	path string
	line int64
}

func newDirectoryLogs(dir string, features []service.Feature) scenarioLogs {
	seen := map[string]int{}
	paths := map[logKey]string{}
	for _, f := range features {
		for _, p := range f.Pickles {
			s := service.Scenario{Source: f.Source, Pickle: p}
			base := filepath.Join(dir, f.Source.Book, featureName(f.Source.Path), slug(s.Name))
			seen[base]++
			path := base + ".log"
			if n := seen[base]; n > 1 {
				path = base + "[" + strconv.Itoa(n) + "].log"
			}
			paths[keyOf(s)] = path
		}
	}
	return &directoryLogs{paths: paths}
}

func keyOf(s service.Scenario) logKey {
	return logKey{path: s.Source.Path, line: s.Line()}
}

func (d *directoryLogs) Open(scenario service.Scenario) (io.WriteCloser, error) {
	path, ok := d.paths[keyOf(scenario)]
	if !ok {
		return nil, fmt.Errorf("%w: %s:%d", errNoLog, scenario.Source.Path, scenario.Line())
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("execution: log directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("execution: log file: %w", err)
	}
	return f, nil
}

// slug keeps letters, digits, '-', '_' and '.' and turns every other run of
// characters into one '-', so a scenario name is a safe file name.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-.")
	if s == "" {
		return "scenario"
	}
	return s
}

// logStepless writes the log of a scenario without steps, which no hook of godog's opens.
func logStepless(logs scenarioLogs, scenario service.Scenario) error {
	log, err := logs.Open(scenario)
	if err != nil {
		return fmt.Errorf("%w: %w", errSetup, err)
	}
	var errs []error
	if _, err := io.WriteString(log, "no steps\n"); err != nil {
		errs = append(errs, fmt.Errorf("%w: write log: %w", errSetup, err))
	}
	if err := log.Close(); err != nil {
		errs = append(errs, fmt.Errorf("%w: close log: %w", errSetup, err))
	}
	return errors.Join(errs...)
}

type discardLogs struct{}

func (discardLogs) Open(service.Scenario) (io.WriteCloser, error) {
	return nopCloser{io.Discard}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
