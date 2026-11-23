package workspace

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var errBoom = errors.New("boom")

// writes is a fetch that writes content on each attempt and returns what errs returns
// for that attempt, counted from 1; attempts counts the calls.
func writes(content string, attempts *int, errs func(attempt int) error) FetchFunc {
	return func(_ context.Context, w io.Writer) error {
		*attempts++
		if _, err := io.WriteString(w, content); err != nil {
			return Retryable(err)
		}
		if errs == nil {
			return nil
		}
		return errs(*attempts)
	}
}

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
			opts:     Options{MaxAttempts: 3},
			fileName: "app.zip", content: "partial",
			errs:         func(int) error { return errBoom },
			setup:        func(files *servicemock.MockBasedFileState, dir string) { files.On("Dir").Return(dir) },
			wantAttempts: 1, wantErr: errBoom, wantMsg: "workspace: fetch app.zip: attempt 1 of 3: boom",
		},
		{
			name:     "over the size limit, never retried",
			opts:     Options{MaxAttempts: 3, MaxSize: 4},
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
			files := &servicemock.MockBasedFileState{}
			tt.setup(files, dir)
			attempts := 0
			w := New(files, tt.opts)

			// Act
			got, err := w.Fetch(t.Context(), "key", tt.fileName, tt.alias, false, writes(tt.content, &attempts, tt.errs))

			// Assert
			files.AssertExpectations(t)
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
		name       string
		opts       Options
		errs       func(attempt int) error
		cancelAt   int
		wantDelays []time.Duration
		wantErr    error
		wantMsg    string
	}{
		{
			name:       "retried with a backoff that doubles, then written from the last attempt alone",
			opts:       Options{MaxAttempts: 3, Backoff: 2 * time.Second},
			errs:       func(attempt int) error { return map[int]error{1: retryable, 2: retryable}[attempt] },
			wantDelays: []time.Duration{0, 2 * time.Second, 6 * time.Second},
		},
		{
			name:       "every attempt failed",
			opts:       Options{MaxAttempts: 3, Backoff: time.Second},
			errs:       func(int) error { return retryable },
			wantDelays: []time.Duration{0, time.Second, 3 * time.Second},
			wantErr:    ErrRetryable,
			wantMsg:    "workspace: fetch app.zip: attempt 3 of 3: boom",
		},
		{
			name:       "no attempts set is one attempt",
			errs:       func(int) error { return retryable },
			wantDelays: []time.Duration{0},
			wantErr:    errBoom,
			wantMsg:    "workspace: fetch app.zip: attempt 1 of 1: boom",
		},
		{
			name:       "the scenario's ctx ends the backoff",
			opts:       Options{MaxAttempts: 3, Backoff: time.Minute},
			errs:       func(int) error { return retryable },
			cancelAt:   1,
			wantDelays: []time.Duration{0},
			wantErr:    context.Canceled,
			wantMsg:    "workspace: fetch app.zip: context canceled after attempt 1: boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := t.TempDir()
				files := &servicemock.MockBasedFileState{}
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
				got, err := w.Fetch(ctx, "key", "app.zip", "", false, fetch)

				// Assert
				assert.Equal(t, tt.wantDelays, delays)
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
			files := &servicemock.MockBasedFileState{}
			files.On("Dir").Return(dir)
			aliases := map[string]string{}
			files.On("SetFile", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				aliases[args.String(0)] = filepath.Base(filepath.Dir(args.String(1)))
			}).Return(nil)
			fetches := 0
			w := New(files, Options{})

			// Act
			var folders []string
			for _, c := range tt.calls {
				got, err := w.Fetch(t.Context(), c.key, "app.zip", c.alias, c.again, writes("zip", &fetches, nil))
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
	files := &servicemock.MockBasedFileState{}
	files.On("Dir").Return(dir)
	files.On("SetFile", "core", filepath.Join(dir, "files", "1", "core.jar")).Return(nil).Twice()
	writesCount := 0
	w := New(files, Options{MaxSize: 4})

	// Act
	first, err := w.Extract(t.Context(), "zip:a!lib/core.jar", "lib/core.jar", "core", writes("123456789", &writesCount, nil))
	require.NoError(t, err)
	second, err := w.Extract(t.Context(), "zip:a!lib/core.jar", "lib/core.jar", "core", writes("123456789", &writesCount, nil))

	// Assert
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, writesCount)
	content, err := os.ReadFile(first)
	require.NoError(t, err)
	assert.Equal(t, "123456789", string(content))
	files.AssertExpectations(t)
}

func TestRedact(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "a transport error loses the URL's user and query",
			err:  &url.Error{Op: "Get", URL: "https://u:p@blob.test/2?sig=SIGNATURE#f", Err: errBoom},
			want: `Get "https://blob.test/2": boom`,
		},
		{name: "a URL that does not parse is not quoted", err: &url.Error{Op: "Get", URL: "://\x7f?sig=SIGNATURE", Err: errBoom}, want: `Get "<invalid URL>": boom`},
		{name: "another error is left as is", err: errBoom, want: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Redact(tt.err)

			// Assert
			assert.EqualError(t, got, tt.want)
		})
	}
}

func TestRetryable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "an error", err: errBoom, want: true},
		{name: "no error", err: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err

			// Act
			got := Retryable(err)

			// Assert
			assert.Equal(t, tt.want, errors.Is(got, ErrRetryable))
			if tt.want {
				assert.ErrorIs(t, got, errBoom)
				assert.EqualError(t, got, errBoom.Error(), "the message stays the error's")
			} else {
				assert.NoError(t, got)
			}
		})
	}
}

func TestRetryableStatus(t *testing.T) {
	tests := []struct {
		code int
		want bool
	}{
		{200, false},
		{401, false},
		{403, false},
		{404, false},
		{429, true},
		{500, true},
		{503, true},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.code), func(t *testing.T) {
			// Arrange
			code := tt.code

			// Act
			got := RetryableStatus(code)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
