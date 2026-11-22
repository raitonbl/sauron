package orchestrator

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/spf13/afero"

	"github.com/delfimarime/sauron/cli/internal/engine/executor"
	"github.com/delfimarime/sauron/cli/internal/engine/language"
)

// directoryLogs writes each scenario's log to
//
//	<dir>/<book>/[<subdirectory>/]<feature file name>/<scenario>.log  for a book's feature
//	<dir>/<feature file name>/<scenario>.log                           for a feature given directly
//
// A second scenario with the same file name, such as another row of a Scenario Outline
// whose name has no placeholder, gets <scenario>[2].log, then [3] and so on.
type directoryLogs struct {
	fs  afero.Fs
	dir string

	mu   sync.Mutex
	seen map[string]int
}

// newDirectoryLogs returns the executor.Logs that write under dir on fs.
func newDirectoryLogs(fs afero.Fs, dir string) executor.Logs {
	return &directoryLogs{fs: fs, dir: dir, seen: map[string]int{}}
}

func (d *directoryLogs) Open(scenario language.Scenario) (io.WriteCloser, error) {
	path := d.path(scenario)
	if err := d.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("orchestrator: log directory: %w", err)
	}
	f, err := d.fs.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: log file: %w", err)
	}
	return f, nil
}

func (d *directoryLogs) path(scenario language.Scenario) string {
	src := scenario.Source
	feature := strings.TrimSuffix(filepath.Base(src.Rel), filepath.Ext(src.Rel))
	base := filepath.Join(d.dir, src.Book, filepath.Dir(src.Rel), feature, slug(scenario.Name))

	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen[base]++
	if n := d.seen[base]; n > 1 {
		return base + "[" + strconv.Itoa(n) + "].log"
	}
	return base + ".log"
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
