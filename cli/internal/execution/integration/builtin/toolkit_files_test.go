package builtin

import (
	"context"
	"io/fs"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

func TestToolkitFiles(t *testing.T) {
	notes := func(_ toolkitMocks, s *runtime.State) { scenarioFile(s, "notes", "release 1.0.0\n") }
	digit := regexp.MustCompile(`\d+\.\d+`)
	runToolkitCases(t, []toolkitCase{
		{
			name:  "a file contains a text",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "1.0.0") },
		},
		{
			name:    "a file that does not contain a text",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "2.0.0") },
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: file notes does not contain "2.0.0"`,
		},
		{
			name:  "a file does not contain a text",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotContain(ctx, "notes", "SNAPSHOT") },
		},
		{
			name:    "a file that contains a text it should not",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotContain(ctx, "notes", "release") },
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: file notes contains "release"`,
		},
		{
			name:  "a file matches",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldMatch(ctx, "notes", digit) },
		},
		{
			name:  "a file that does not match",
			setup: notes,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatch(ctx, "notes", regexp.MustCompile("^v"))
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: file notes does not match `^v`",
		},
		{
			name:  "a file does not match",
			setup: notes,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldNotMatch(ctx, "notes", regexp.MustCompile("^v"))
			},
		},
		{
			name:    "a file that matches what it should not",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotMatch(ctx, "notes", digit) },
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: file notes matches `\\d+\\.\\d+`",
		},
		{
			name: "a file that cannot be read",
			setup: func(_ toolkitMocks, s *runtime.State) {
				if err := s.SetFile("notes", filepath.Join(s.Dir(), "absent")); err != nil {
					panic(err)
				}
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "1.0.0") },
			wantErr: fs.ErrNotExist,
		},
		{
			name:    "a file the scenario does not have",
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "1.0.0") },
			wantErr: step.ErrNoFile,
		},
	})
}
