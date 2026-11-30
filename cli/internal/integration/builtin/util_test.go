package builtin

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/integration/service/mock"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
	"github.com/raitonbl/sauron/plugin-sdk/step"
)

var errBoom = errors.New("boom")

type toolkitMocks struct {
	downloader *MockBasedDownloader
	hasher     *MockBasedHasher
	archiver   *MockBasedArchiver
	source     *servicemock.MockBasedArtifactSource
	maven, npm *MockBasedResolver
	images     *MockBasedImageReader
	runner     *MockBasedRunner
	containers *MockBasedContainers
}

// toolkitCase: setup sets the mocks' expectations and the scenario's files, act calls the
// toolkit, check looks at the State afterwards.
type toolkitCase struct {
	name    string
	maxSize int64
	// maxSaved is archive.max_saved_entry_size; 0 is no limit.
	maxSaved int64
	// pullWait is every registry's.
	pullWait time.Duration
	setup    func(m toolkitMocks, s *runtime.State)
	act      func(ctx context.Context, tk *toolkit) error
	wantErr  error
	wantMsg  string
	check    func(t *testing.T, s *runtime.State)
}

// run runs each case on a toolkit of mocks and a scenario's open State, in a synctest
// bubble, so a wait takes no real time.
func run(t *testing.T, tests []toolkitCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { synctest.Test(t, func(t *testing.T) { runCase(t, tt) }) })
	}
}

func newToolkitMocks(t *testing.T) toolkitMocks {
	t.Helper()
	m := toolkitMocks{
		&MockBasedDownloader{}, &MockBasedHasher{}, &MockBasedArchiver{}, &servicemock.MockBasedArtifactSource{},
		&MockBasedResolver{}, &MockBasedResolver{}, &MockBasedImageReader{}, &MockBasedRunner{}, &MockBasedContainers{},
	}
	for _, mk := range []*mock.Mock{
		&m.downloader.Mock, &m.hasher.Mock, &m.archiver.Mock, &m.source.Mock, &m.maven.Mock,
		&m.npm.Mock, &m.images.Mock, &m.runner.Mock, &m.containers.Mock,
	} {
		mk.Test(t)
	}
	return m
}

func runCase(t *testing.T, tt toolkitCase) {
	t.Helper()
	// Arrange
	s := openState(t)
	s.WithDir(t.TempDir())
	m := newToolkitMocks(t)
	if tt.setup != nil {
		tt.setup(m, s)
	}
	tk := &toolkit{
		downloader: m.downloader, hasher: m.hasher, archiver: m.archiver, maxSaved: tt.maxSaved,
		registries: map[service.PackageEcosystem]registry{
			service.PackageEcosystemMaven: {resolver: m.maven, pullWait: tt.pullWait},
			service.PackageEcosystemNPM:   {resolver: m.npm, pullWait: tt.pullWait},
		},
		images: m.images, imageWait: tt.pullWait, runner: m.runner, containers: m.containers, java: "java",
		ws: workspace.New(s, workspace.Options{MaxAttempts: 1, MaxSize: tt.maxSize}), files: s, values: s, source: m.source,
	}

	// Act
	err := tt.act(t.Context(), tk)

	// Assert
	mock.AssertExpectationsForObjects(t, m.downloader, m.hasher, m.archiver, m.source, m.maven, m.npm, m.images, m.runner, m.containers)
	switch {
	case tt.wantErr != nil:
		require.ErrorIs(t, err, tt.wantErr)
	case tt.wantMsg == "":
		require.NoError(t, err)
	}
	if tt.wantMsg != "" {
		assert.EqualError(t, err, tt.wantMsg)
	}
	if tt.check != nil {
		tt.check(t, s)
	}
}

func scenarioFile(s *runtime.State, alias, content string) string {
	p := filepath.Join(s.Dir(), alias)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		panic(err)
	}
	if err := s.SetFile(alias, p); err != nil {
		panic(err)
	}
	return p
}

// fetched is the path of the n-th file the workspace of s fetched, named name.
func fetched(s *runtime.State, n, name string) string {
	return filepath.Join(s.Dir(), "files", n, name)
}

// writes is a mock's Run that writes content to its argument i, an io.Writer.
func writes(content string, i int) func(mock.Arguments) {
	return func(args mock.Arguments) {
		_, _ = io.WriteString(args.Get(i).(io.Writer), content) //nolint:forcetypeassert // the tools write to an io.Writer
	}
}

func artifact(key, name, content string) service.Artifact {
	return service.Artifact{Key: key, Name: name, Fetch: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}}
}

func hasFile(alias, want func(s *runtime.State) string, content string) func(t *testing.T, s *runtime.State) {
	return func(t *testing.T, s *runtime.State) {
		got, err := s.GetFile(alias(s))
		require.NoError(t, err)
		assert.Equal(t, want(s), got)
		data, err := os.ReadFile(got)
		require.NoError(t, err)
		assert.Equal(t, content, string(data))
	}
}

func named(alias string) func(*runtime.State) string {
	return func(*runtime.State) string { return alias }
}

func at(n, name string) func(*runtime.State) string {
	return func(s *runtime.State) string { return fetched(s, n, name) }
}

func noFile(alias string) func(t *testing.T, s *runtime.State) {
	return func(t *testing.T, s *runtime.State) {
		_, err := s.GetFile(alias)
		assert.ErrorIs(t, err, step.ErrNoFile)
	}
}

const appURL = "https://nexus.local/releases/app.zip"

func second(_ context.Context, err error) error {
	return err
}

type member struct {
	name string
	body string
}

func zipOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		f, err := w.Create(m.name)
		require.NoError(t, err)
		_, err = f.Write([]byte(m.body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return b.Bytes()
}

// request matches a request by method and target: a path ("/api/v1/…"), or host and path
// ("blob.test/signed/2"). The query is ignored, as http.ServeMux ignored it.
func request(method, target string) any {
	return mock.MatchedBy(func(r *http.Request) bool {
		got := r.URL.Path
		if !strings.HasPrefix(target, "/") {
			got = r.URL.Host + got
		}
		return r.Method == method && got == target
	})
}

func bodyResponse(status int, contentType, body string) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		reader := io.NopCloser(strings.NewReader(body))
		if body == "" {
			reader = http.NoBody
		}
		h := http.Header{}
		if contentType != "" {
			h.Set("Content-Type", contentType)
		}
		return &http.Response{
			StatusCode:    status,
			Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Proto:         "HTTP/1.1",
			ProtoMajor:    1,
			ProtoMinor:    1,
			Header:        h,
			Body:          reader,
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}
}
