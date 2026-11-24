package workspace

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

func TestWorkspaceFetch(t *testing.T) {
	tests := []struct {
		name         string
		opts         Options
		fileName     string
		alias        string
		content      string
		errs         func(attempt int) error
		setup        func(files *servicemock.MockBasedFileState, dir string)
		wantFile     string
		wantAttempts int
		wantErr      error
		wantMsg      string
		wantKept     bool
	}{
		{
			name:     "a file named by its alias, in a folder of its own",
			fileName: "releases/app.zip", alias: "app", content: "zip",
			setup: func(files *servicemock.MockBasedFileState, dir string) {
				files.On("Dir").Return(dir)
				files.On("SetFile", "app", filepath.Join(dir, "files", "1", "app.zip")).Return(nil).Once()
			},
			wantFile: filepath.Join("files", "1", "app.zip"), wantAttempts: 1,
		},
		{
			name:     "no alias names nothing",
			fileName: "app.zip", content: "zip",
			setup:    func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantFile: filepath.Join("files", "1", "app.zip"), wantAttempts: 1,
		},
		{
			name: "no name", content: "x",
			setup:    func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantFile: filepath.Join("files", "1", "file"), wantAttempts: 1,
		},
		{
			name:     "a name that climbs out keeps its base",
			fileName: "../../etc/passwd", content: "x",
			setup:    func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantFile: filepath.Join("files", "1", "passwd"), wantAttempts: 1,
		},
		{
			name:     "a name that is only a parent",
			fileName: "..", content: "x",
			setup:    func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantFile: filepath.Join("files", "1", "file"), wantAttempts: 1,
		},
		{
			name:     "a failure that is not retryable is not retried",
			opts:     Options{Retry: config.Retry{MaxAttempts: 3}},
			fileName: "app.zip", content: "partial",
			errs:         func(int) error { return errBoom },
			setup:        func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantAttempts: 1, wantErr: errBoom, wantMsg: "workspace: fetch app.zip: attempt 1 of 3: boom",
		},
		{
			name:     "over the size limit, never retried",
			opts:     Options{Retry: config.Retry{MaxAttempts: 3}, MaxSize: 4},
			fileName: "app.zip", content: "12345",
			setup:        func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantAttempts: 1, wantErr: ErrTooLarge, wantMsg: "workspace: fetch app.zip: attempt 1 of 3: workspace: over the size limit: more than 4 bytes",
		},
		{
			name:     "at the size limit",
			opts:     Options{MaxSize: 4},
			fileName: "app.zip", content: "1234",
			setup:    func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantFile: filepath.Join("files", "1", "app.zip"), wantAttempts: 1,
		},
		{
			name:     "an alias that cannot be set",
			fileName: "app.zip", alias: "app", content: "zip",
			setup: func(files *servicemock.MockBasedFileState, dir string) {
				files.On("Dir").Return(dir)
				files.On("SetFile", "app", mock.Anything).Return(errBoom).Once()
			},
			wantAttempts: 1, wantErr: errBoom, wantKept: true,
		},
		{
			name:     "an alias the State would refuse fetches nothing",
			fileName: "app.zip", alias: "app-again", content: "zip",
			setup:   func(*servicemock.MockBasedFileState, string) {},
			wantErr: step.ErrKey, wantMsg: `step: invalid key: "app-again"`,
		},
		{
			name:     "no scenario folder",
			fileName: "app.zip", content: "zip",
			setup:   func(files *servicemock.MockBasedFileState, _ string) { files.On("Dir").Return("") },
			wantErr: ErrNoDir,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			files := newFileState(t)
			tt.setup(files, dir)
			attempts := 0
			w := New(files, tt.opts)

			// Act
			got, err := w.Fetch(t.Context(), Source{Key: "key", Name: tt.fileName}, tt.alias, writes(tt.content, &attempts, tt.errs))

			// Assert
			assert.Equal(t, tt.wantAttempts, attempts)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantMsg != "" {
					assert.EqualError(t, err, tt.wantMsg)
				}
				folders, _ := filepath.Glob(filepath.Join(dir, "files", "*"))
				assert.Equal(t, tt.wantKept, len(folders) == 1, "only a fetched file is kept")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(dir, tt.wantFile), got)
			content, err := os.ReadFile(got)
			require.NoError(t, err)
			assert.Equal(t, tt.content, string(content))
		})
	}
}

func TestWorkspaceFetchAttempts(t *testing.T) {
	retryable := Retryable(errBoom)
	tests := []struct {
		name      string
		opts      Options
		errs      func(attempt int) error
		cancelAt  int
		wantCalls int
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "retried with a backoff that doubles, then written from the last attempt alone",
			opts:      Options{Retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}},
			errs:      func(attempt int) error { return map[int]error{1: retryable, 2: retryable}[attempt] },
			wantCalls: 3,
		},
		{
			name:      "every attempt failed",
			opts:      Options{Retry: config.Retry{MaxAttempts: 3, Backoff: time.Second}},
			errs:      func(int) error { return retryable },
			wantCalls: 3,
			wantErr:   ErrRetryable,
			wantMsg:   "workspace: fetch app.zip: attempt 3 of 3: boom",
		},
		{
			name:      "no attempts set is one attempt",
			errs:      func(int) error { return retryable },
			wantCalls: 1,
			wantErr:   errBoom,
			wantMsg:   "workspace: fetch app.zip: attempt 1 of 1: boom",
		},
		{
			name:      "the scenario's ctx ends the backoff",
			opts:      Options{Retry: config.Retry{MaxAttempts: 3, Backoff: time.Minute}},
			errs:      func(int) error { return retryable },
			cancelAt:  1,
			wantCalls: 1,
			wantErr:   context.Canceled,
			wantMsg:   "workspace: fetch app.zip: context canceled after attempt 1: boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := t.TempDir()
				files := newFileState(t)
				files.On("Dir").Return(dir)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				var delays []time.Duration
				fetch := func(_ context.Context, w io.Writer) error {
					delays = append(delays, time.Since(start))
					_, _ = io.WriteString(w, "attempt "+strconv.Itoa(len(delays)))
					if len(delays) == tt.cancelAt {
						cancel()
					}
					return tt.errs(len(delays))
				}
				w := New(files, tt.opts)

				// Act
				got, err := w.Fetch(ctx, Source{Key: "key", Name: "app.zip"}, "", fetch)

				// Assert
				require.Len(t, delays, tt.wantCalls)
				for k, b := range delayBounds(tt.opts.Backoff, tt.wantCalls) {
					wait := delays[k+1] - delays[k]
					assert.GreaterOrEqual(t, wait, b[0], "wait %d", k+1)
					assert.LessOrEqual(t, wait, b[1], "wait %d", k+1)
				}
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					assert.EqualError(t, err, tt.wantMsg)
					return
				}
				require.NoError(t, err)
				content, err := os.ReadFile(got)
				require.NoError(t, err)
				assert.Equal(t, "attempt 3", string(content), "each attempt starts on an empty file")
			})
		})
	}
}

func TestWorkspaceFetchReuse(t *testing.T) {
	type call struct {
		key, alias string
		again      bool
	}
	tests := []struct {
		name        string
		calls       []call
		wantFolders []string
		wantAliases map[string]string
		wantFetches int
	}{
		{
			name:        "the same key is fetched once and named again",
			calls:       []call{{key: "a", alias: "x"}, {key: "a", alias: "y"}, {key: "a"}},
			wantFolders: []string{"1", "1", "1"},
			wantAliases: map[string]string{"x": "1", "y": "1"},
			wantFetches: 1,
		},
		{
			name:        "again writes a new file and points the alias at it",
			calls:       []call{{key: "a", alias: "x"}, {key: "a", alias: "x", again: true}, {key: "a"}},
			wantFolders: []string{"1", "2", "2"},
			wantAliases: map[string]string{"x": "2"},
			wantFetches: 2,
		},
		{
			name:        "another key is another file",
			calls:       []call{{key: "a"}, {key: "b"}},
			wantFolders: []string{"1", "2"},
			wantFetches: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			files := newFileState(t)
			files.On("Dir").Return(dir)
			aliases := map[string]string{}
			files.On("SetFile", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				aliases[args.String(0)] = filepath.Base(filepath.Dir(args.String(1)))
			}).Return(nil).Maybe()
			fetches := 0
			w := New(files, Options{})

			// Act
			var folders []string
			for _, c := range tt.calls {
				fetch := w.Fetch
				if c.again {
					fetch = w.FetchAgain
				}
				got, err := fetch(t.Context(), Source{Key: c.key, Name: "app.zip"}, c.alias, writes("zip", &fetches, nil))
				require.NoError(t, err)
				folders = append(folders, filepath.Base(filepath.Dir(got)))
			}

			// Assert
			assert.Equal(t, tt.wantFolders, folders)
			assert.Equal(t, tt.wantFetches, fetches)
			if tt.wantAliases == nil {
				tt.wantAliases = map[string]string{}
			}
			assert.Equal(t, tt.wantAliases, aliases)
		})
	}
}

// TestWorkspaceExtract checks an entry written from disk is not bounded by the download
// limit, and is reused like any fetch.
func TestWorkspaceExtract(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	files := newFileState(t)
	files.On("Dir").Return(dir)
	files.On("SetFile", "core", filepath.Join(dir, "files", "1", "core.jar")).Return(nil).Twice()
	writesCount := 0
	w := New(files, Options{MaxSize: 4})
	src := Source{Key: "zip:a!lib/core.jar", Name: "lib/core.jar"}

	// Act
	first, err := w.Extract(t.Context(), src, "core", writes("123456789", &writesCount, nil))
	require.NoError(t, err)
	second, err := w.Extract(t.Context(), src, "core", writes("123456789", &writesCount, nil))

	// Assert
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, writesCount)
	content, err := os.ReadFile(first)
	require.NoError(t, err)
	assert.Equal(t, "123456789", string(content))
}

func TestWorkspaceMaxSize(t *testing.T) {
	// Arrange
	w := New(nil, Options{MaxSize: 4})

	// Act
	got := w.MaxSize()

	// Assert
	assert.Equal(t, int64(4), got)
}

func TestLimitWriter(t *testing.T) {
	tests := []struct {
		name    string
		limit   int64
		writes  []string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "under the limit", limit: 4, writes: []string{"12", "3"}, want: "123"},
		{name: "at the limit", limit: 4, writes: []string{"12", "34"}, want: "1234"},
		{name: "no limit", writes: []string{"123456789"}, want: "123456789"},
		{
			name: "over the limit keeps what came before", limit: 4, writes: []string{"12", "345"}, want: "12",
			wantErr: ErrTooLarge, wantMsg: "workspace: over the size limit: more than 4 bytes",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			w := LimitWriter(&buf, tt.limit)

			// Act
			var err error
			for _, s := range tt.writes {
				if _, err = io.WriteString(w, s); err != nil {
					break
				}
			}

			// Assert
			assert.Equal(t, tt.want, buf.String())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}
