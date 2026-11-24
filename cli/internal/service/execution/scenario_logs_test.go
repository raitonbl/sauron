package execution

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// writeLogOf opens the scenario's log, writes text to it and closes it.
func writeLogOf(logs scenarioLogs, s service.Scenario, text string) error {
	log, err := logs.Open(s)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(log, text); err != nil {
		return errors.Join(err, log.Close())
	}
	return log.Close()
}

func TestExecutionServiceLogsOpen(t *testing.T) {
	feature := func(book, path string, names ...string) service.Feature {
		f := service.Feature{Source: service.Source{Path: path, Book: book}}
		for i, name := range names {
			f.Pickles = append(f.Pickles, &messages.Pickle{Name: name, Location: &messages.Location{Line: int64(2 * (i + 1))}})
		}
		return f
	}
	scenario := func(f service.Feature, i int) service.Scenario {
		return service.Scenario{Source: f.Source, Pickle: f.Pickles[i]}
	}
	deploy := feature("", "deploy.feature", "Deploy waits")
	smokeA, smokeB := feature("smoke", "books/smoke/a.feature", "Deploy"), feature("smoke", "books/smoke/b.feature", "Deploy")
	outline := feature("", "deploy.feature", "Deploy waits", "Deploy waits", "Deploy waits")
	tests := []struct {
		name      string
		existing  map[string]string
		mkdir     string
		features  []service.Feature
		scenarios []service.Scenario
		want      []string
		wantErr   error
	}{
		{
			name:      "a feature given directly",
			features:  []service.Feature{deploy},
			scenarios: []service.Scenario{scenario(deploy, 0)},
			want:      []string{"out/deploy/Deploy-waits.log"},
		},
		{
			name:      "a book's feature files",
			features:  []service.Feature{smokeA, smokeB},
			scenarios: []service.Scenario{scenario(smokeA, 0), scenario(smokeB, 0)},
			want:      []string{"out/smoke/a/Deploy.log", "out/smoke/b/Deploy.log"},
		},
		{
			name:      "a second scenario with the same file name is numbered in the order written, whatever the order opened",
			features:  []service.Feature{outline},
			scenarios: []service.Scenario{scenario(outline, 2), scenario(outline, 0), scenario(outline, 1)},
			want:      []string{"out/deploy/Deploy-waits[3].log", "out/deploy/Deploy-waits.log", "out/deploy/Deploy-waits[2].log"},
		},
		{
			name:      "a scenario of no feature file of the run",
			scenarios: []service.Scenario{scenario(deploy, 0)},
			wantErr:   errNoLog,
		},
		{
			name:      "a directory that cannot be created",
			existing:  map[string]string{"out/deploy": "a file"},
			features:  []service.Feature{deploy},
			scenarios: []service.Scenario{scenario(deploy, 0)},
			wantErr:   syscall.ENOTDIR,
		},
		{
			name:      "a file that cannot be created",
			mkdir:     "out/deploy/Deploy-waits.log",
			features:  []service.Feature{deploy},
			scenarios: []service.Scenario{scenario(deploy, 0)},
			wantErr:   syscall.EISDIR,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, tt.existing)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))
			logs := newDirectoryLogs(filepath.Join(dir, "out"), tt.features)

			// Act
			errs := make([]error, len(tt.scenarios))
			for i, s := range tt.scenarios {
				errs[i] = writeLogOf(logs, s, strconv.Itoa(i))
			}

			// Assert
			for i, err := range errs {
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
					continue
				}
				require.NoError(t, err)
				content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(tt.want[i])))
				require.NoError(t, err)
				assert.Equal(t, strconv.Itoa(i), string(content), tt.want[i])
			}
		})
	}
}

func TestSlug(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "spaces", in: "Deploy waits for a manual trigger", want: "Deploy-waits-for-a-manual-trigger"},
		{name: "path separators and punctuation", in: "a/b: c?", want: "a-b-c"},
		{name: "keeps dots, dashes, underscores", in: "v1.2_rc-1", want: "v1.2_rc-1"},
		{name: "nothing usable", in: "///", want: "scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := slug(tt.in)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
