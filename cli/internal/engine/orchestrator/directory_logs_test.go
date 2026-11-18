package orchestrator

import (
	"errors"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

// openAndClose opens the scenario's log and closes it.
func openAndClose(logs executor.Logs, s language.Scenario) error {
	log, err := logs.Open(s)
	if err != nil {
		return err
	}
	return log.Close()
}

func TestDirectoryLogsOpen(t *testing.T) {
	errFs := errors.New("i/o error")
	scenario := func(book, rel, name string) language.Scenario {
		return language.Scenario{Source: language.Source{Path: rel, Book: book, Rel: rel}, Pickle: &messages.Pickle{Name: name}}
	}
	deploy := scenario("", "deploy.feature", "Deploy waits")
	failing := func(setup func(fs *MockBasedFs)) func(t *testing.T) afero.Fs {
		return func(t *testing.T) afero.Fs {
			fs := &MockBasedFs{}
			setup(fs)
			t.Cleanup(func() { fs.AssertExpectations(t) })
			return fs
		}
	}
	tests := []struct {
		name      string
		fs        func(t *testing.T) afero.Fs
		scenarios []language.Scenario
		want      []string
		wantErr   error
	}{
		{
			name:      "a feature given directly",
			scenarios: []language.Scenario{deploy},
			want:      []string{"out/deploy/Deploy-waits.log"},
		},
		{
			name:      "a book's feature, at its root and in a subdirectory",
			scenarios: []language.Scenario{scenario("smoke", "a.feature", "Deploy"), scenario("smoke", "team-a/b.feature", "Deploy")},
			want:      []string{"out/smoke/a/Deploy.log", "out/smoke/team-a/b/Deploy.log"},
		},
		{
			name:      "a second scenario with the same file name is numbered",
			scenarios: []language.Scenario{deploy, deploy, deploy},
			want:      []string{"out/deploy/Deploy-waits.log", "out/deploy/Deploy-waits[2].log", "out/deploy/Deploy-waits[3].log"},
		},
		{
			name: "a directory that cannot be created",
			fs: failing(func(fs *MockBasedFs) {
				fs.On("MkdirAll", "out/deploy", mock.Anything).Return(errFs).Once()
			}),
			scenarios: []language.Scenario{deploy},
			wantErr:   errFs,
		},
		{
			name: "a file that cannot be created",
			fs: failing(func(fs *MockBasedFs) {
				fs.On("MkdirAll", "out/deploy", mock.Anything).Return(nil).Once()
				fs.On("OpenFile", "out/deploy/Deploy-waits.log", mock.Anything, mock.Anything).Return(nil, errFs).Once()
			}),
			scenarios: []language.Scenario{deploy},
			wantErr:   errFs,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := afero.NewMemMapFs()
			if tt.fs != nil {
				fs = tt.fs(t)
			}
			logs := newDirectoryLogs(fs, "out")

			// Act
			errs := make([]error, len(tt.scenarios))
			for i, s := range tt.scenarios {
				errs[i] = openAndClose(logs, s)
			}

			// Assert
			for i, err := range errs {
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
					continue
				}
				require.NoError(t, err)
				exists, err := afero.Exists(fs, tt.want[i])
				require.NoError(t, err)
				assert.True(t, exists, tt.want[i])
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
