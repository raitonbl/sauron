package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	gitmock "github.com/raitonbl/sauron/cli/internal/project/service/git/mock"
)

// Decodes the three members the service reads from an index and every member of a values file, as YAML, which holds
// JSON too, so the tests do not depend on app/config's decoding.
func testDecoder() decoder {
	return decoder{
		index: func(_ string, data []byte, _ map[string]config.Type) (config.Index, error) {
			var doc struct {
				Name, Description string
				Tags              []string
				Parameters        map[string]config.Parameter
				Types             map[string]config.Type
			}
			if err := yaml.Unmarshal(data, &doc); err != nil {
				return config.Index{}, &config.SyntaxError{Err: err}
			}
			return config.Index{Name: doc.Name, Description: doc.Description, Tags: doc.Tags, Parameters: doc.Parameters, Types: doc.Types}, nil
		},
		values: decodeTestValues,
		preset: decodeTestValues,
	}
}

func decodeTestValues(_ string, data []byte) (map[string]string, error) {
	var doc map[string]string
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, &config.SyntaxError{Err: err}
	}
	return doc, nil
}

func newTestService(t *testing.T, home string, executions execservice.ExecutionService) *projectService {
	t.Helper()
	s := newProjectService(config.Configuration{Home: home}, executions, &gitmock.MockBasedClient{}, zap.NewNop())
	s.decode = testDecoder()
	return s
}

func gitOf(s *projectService) *gitmock.MockBasedClient {
	return s.git.(*gitmock.MockBasedClient)
}

// What the clone's lock and the git client did, in order: "lock <folder>", "unlock <folder>" and what a test records.
type journal struct {
	mu     sync.Mutex
	events []string
}

func (j *journal) add(event string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.events = append(j.events, event)
}

func (j *journal) lock(_ context.Context, dir string) (func() error, error) {
	j.add("lock " + filepath.Base(dir))
	return func() error { j.add("unlock " + filepath.Base(dir)); return nil }, nil
}

// A service whose clone lock writes to the journal it returns.
func newJournaledService(t *testing.T, home string, executions execservice.ExecutionService) (*projectService, *journal) {
	t.Helper()
	s := newTestService(t, home, executions)
	j := &journal{}
	s.lock = j.lock
	return s, j
}

// The home with its projects folder made, and the folder's path.
func newHome(t *testing.T) (home, projects string) {
	t.Helper()
	home = t.TempDir()
	projects = filepath.Join(home, "projects")
	require.NoError(t, os.MkdirAll(projects, 0o750))
	return home, projects
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
}

// An ExecutionService whose RemoveProject runs then and returns its error, as the real one does.
type runsThen struct {
	execmock.MockBasedExecutionService
}

func (r *runsThen) RemoveProject(project string, then func() error) error {
	r.Called(project)
	return then()
}

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

var errGitFailed = fmt.Errorf("%w: fatal: repository not found", git.ErrGit)

// A mock Run that writes files under the folder its argument at index names, as a clone or a checkout would.
func writesUnder(t *testing.T, index int, files map[string]string) func(mock.Arguments) {
	return func(args mock.Arguments) {
		writeFiles(t, args.String(index), files)
	}
}

func hiddenIn(dir string) any {
	return mock.MatchedBy(func(path string) bool {
		return filepath.Dir(path) == dir && strings.HasPrefix(filepath.Base(path), ".")
	})
}

// Browse's two clone options, git.WithoutBlobs and git.WithoutMaintenance: a func value cannot be compared.
func browseCloneOptions() any {
	return mock.MatchedBy(func(opts []git.CloneOption) bool { return len(opts) == 2 })
}
