package runtime

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestStateWrites(t *testing.T) {
	ref := step.GitRef{Branch: "main", SHA: "abc"}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name    string
		open    bool
		write   func(*State) error
		wantErr error
		wantMsg string
	}{
		{name: "a value, while a step runs", open: true, write: func(s *State) error { return s.Set("version", "1.0") }},
		{name: "a value, once sealed", write: func(s *State) error { return s.Set("version", "1.0") }, wantErr: ErrSealed},
		{name: "an unset, once sealed", write: func(s *State) error { return s.Unset("version") }, wantErr: ErrSealed},
		{name: "a Git ref, once sealed", write: func(s *State) error { return s.SetGitRef(ref) }, wantErr: ErrSealed},
		{name: "a Git ref, while a step runs", open: true, write: func(s *State) error { return s.SetGitRef(ref) }},
		{name: "a workflow, once sealed", write: func(s *State) error { return s.SetWorkflow(workflow) }, wantErr: ErrSealed},
		{name: "a workflow, while a step runs", open: true, write: func(s *State) error { return s.SetWorkflow(workflow) }},
		{name: "a key that is not a name", open: true, write: func(s *State) error { return s.Set("my-key", "x") }, wantErr: step.ErrKey},
		{name: "a value of no placeholder's type", open: true, write: func(s *State) error { return s.Set("m", map[string]any{}) }, wantMsg: "is not a placeholder's value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			s.Open()
			if !tt.open {
				s.Seal()
			}

			// Act
			err := tt.write(s)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// The callback reads the State back, so it must be called outside the lock.
func TestStateOnActivityChange(t *testing.T) {
	ref := step.GitRef{Branch: "main", SHA: "abc"}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name      string
		open      bool
		write     func(*State) error
		wantCalls int
		wantRef   step.GitRef
		wantRun   step.Workflow
	}{
		{name: "a Git ref", open: true, write: func(s *State) error { return s.SetGitRef(ref) }, wantCalls: 1, wantRef: ref},
		{name: "a workflow", open: true, write: func(s *State) error { return s.SetWorkflow(workflow) }, wantCalls: 1, wantRun: workflow},
		{name: "a value is not a fact", open: true, write: func(s *State) error { return s.Set("version", "1.0") }},
		{name: "a sealed write changes nothing", write: func(s *State) error { return s.SetWorkflow(workflow) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			var (
				calls  int
				gotRef step.GitRef
				gotRun step.Workflow
			)
			s.OnActivityChange(func() {
				calls++
				gotRef, _ = s.GitRef()
				gotRun, _ = s.Workflow()
			})
			s.Open()
			if !tt.open {
				s.Seal()
			}

			// Act
			_ = tt.write(s)

			// Assert
			assert.Equal(t, tt.wantCalls, calls)
			assert.Equal(t, tt.wantRef, gotRef)
			assert.Equal(t, tt.wantRun, gotRun)
		})
	}
}

func TestStateValues(t *testing.T) {
	tests := []struct {
		name    string
		writes  func(*State)
		key     string
		out     func() any
		want    any
		wantErr error
	}{
		{
			name:   "the last value set wins",
			writes: func(s *State) { _ = s.Set("v", "1"); _ = s.Set("v", "2") },
			key:    "v", out: func() any { return new(string) }, want: "2",
		},
		{
			name:   "to the pointer's type",
			writes: func(s *State) { _ = s.Set("n", 3) },
			key:    "n", out: func() any { return new(int) }, want: 3,
		},
		{
			name:   "a duration",
			writes: func(s *State) { _ = s.Set("d", time.Minute) },
			key:    "d", out: func() any { return new(time.Duration) }, want: time.Minute,
		},
		{
			name:   "unset",
			writes: func(s *State) { _ = s.Set("v", "1"); _ = s.Unset("v") },
			key:    "v", out: func() any { return new(string) }, wantErr: step.ErrNoValue,
		},
		{
			name:   "never set",
			writes: func(*State) {},
			key:    "v", out: func() any { return new(string) }, wantErr: step.ErrNoValue,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			s.Open()
			tt.writes(s)
			out := tt.out()

			// Act
			err := s.Get(tt.key, out)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, reflectElem(out))
		})
	}
}

func reflectElem(p any) any {
	switch v := p.(type) {
	case *string:
		return *v
	case *int:
		return *v
	case *time.Duration:
		return *v
	}
	return nil
}

func TestStateListsAreCopied(t *testing.T) {
	// Arrange
	s := NewState()
	s.Open()
	ports := []int64{80, 443}
	require.NoError(t, s.Set("ports", ports))
	ports[0] = 1

	// Act
	snapshot := s.Snapshot()

	// Assert
	assert.Equal(t, map[string]any{"ports": []int64{80, 443}}, snapshot)
	snapshot["ports"].([]int64)[0] = 2 //nolint:forcetypeassert // set above
	var got []int64
	require.NoError(t, s.Get("ports", &got))
	assert.Equal(t, []int64{80, 443}, got)
}

func TestStateReads(t *testing.T) {
	// Arrange
	s := NewState()
	ref := step.GitRef{Branch: "main", MergeRequest: step.MergeRequest{ID: 4, URL: "https://git/mr/4"}}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	_, refBefore := s.GitRef()
	_, workflowBefore := s.Workflow()
	s.Open()
	require.NoError(t, s.SetGitRef(ref))
	require.NoError(t, s.SetWorkflow(workflow))

	// Act
	gotRef, refAfter := s.GitRef()
	gotWorkflow, workflowAfter := s.Workflow()

	// Assert
	assert.False(t, refBefore)
	assert.False(t, workflowBefore)
	assert.True(t, refAfter)
	assert.True(t, workflowAfter)
	assert.Equal(t, ref, gotRef)
	assert.Equal(t, workflow, gotWorkflow)
}

func TestStateFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scenario")
	tests := []struct {
		name      string
		dir       string
		sealed    bool
		write     func(*State) error
		wantErr   error
		wantFiles map[string]string
	}{
		{
			name:      "a file, while a step runs, is resolved in the folder",
			dir:       dir,
			write:     func(s *State) error { return s.SetFile("report", "out/report.json") },
			wantFiles: map[string]string{"report": filepath.Join(dir, "out", "report.json")},
		},
		{
			name:      "a file, once sealed",
			dir:       dir,
			sealed:    true,
			write:     func(s *State) error { return s.SetFile("report", "report.json") },
			wantErr:   ErrSealed,
			wantFiles: map[string]string{},
		},
		{
			name:      "an unset file, once sealed",
			dir:       dir,
			sealed:    true,
			write:     func(s *State) error { return s.UnsetFile("report") },
			wantErr:   ErrSealed,
			wantFiles: map[string]string{},
		},
		{
			name: "an unset file, while a step runs",
			dir:  dir,
			write: func(s *State) error {
				if err := s.SetFile("report", "report.json"); err != nil {
					return err
				}
				return s.UnsetFile("report")
			},
			wantFiles: map[string]string{},
		},
		{
			name:      "a file outside the folder",
			dir:       dir,
			write:     func(s *State) error { return s.SetFile("report", "../report.json") },
			wantErr:   step.ErrOutsideDir,
			wantFiles: map[string]string{},
		},
		{
			name:      "a file before the scenario has a folder",
			write:     func(s *State) error { return s.SetFile("report", "report.json") },
			wantErr:   step.ErrOutsideDir,
			wantFiles: map[string]string{},
		},
		{
			name:      "a name that is not a key",
			dir:       dir,
			write:     func(s *State) error { return s.SetFile("my-report", "report.json") },
			wantErr:   step.ErrKey,
			wantFiles: map[string]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			s.SetDir(tt.dir)
			s.Open()
			if tt.sealed {
				s.Seal()
			}

			// Act
			err := tt.write(s)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantFiles, s.Files())
			assert.Equal(t, tt.dir, s.Dir())
		})
	}
}

func TestStateGetFile(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	s := NewState()
	s.SetDir(dir)
	s.Open()
	require.NoError(t, s.SetFile("report", "report.json"))
	s.Seal()

	// Act
	got, err := s.GetFile("report")
	_, missing := s.GetFile("log")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "report.json"), got)
	assert.ErrorIs(t, missing, step.ErrNoFile)
}

func TestStateFilesAreCopied(t *testing.T) {
	// Arrange
	s := NewState()
	s.SetDir(t.TempDir())
	s.Open()
	require.NoError(t, s.SetFile("report", "report.json"))

	// Act
	s.Files()["report"] = "/elsewhere"

	// Assert
	got, err := s.GetFile("report")
	require.NoError(t, err)
	assert.NotEqual(t, "/elsewhere", got)
}

func TestStateCommit(t *testing.T) {
	// Arrange
	s := NewState()
	s.SetCommitMessage("test(sauron): a change")
	s.Open()
	require.NoError(t, s.SetCommit("9fceb02", "https://git.local/commit/9fceb02"))

	// Act
	message, url := s.Commit("9fceb02")
	otherMessage, otherURL := s.Commit("a1b2c3d")
	noMessage, noURL := s.Commit("")

	// Assert
	assert.Equal(t, []string{"test(sauron): a change", "https://git.local/commit/9fceb02"}, []string{message, url})
	assert.Equal(t, []string{"", "", "", ""}, []string{otherMessage, otherURL, noMessage, noURL})
}
