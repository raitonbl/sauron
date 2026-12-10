package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

var testNow = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

func testRecord(project, id string, state model.ExecutionState) Record {
	return Record{Execution: model.ExecutionSnapshot{
		ID: id, Name: "name-" + id, Project: project, State: state,
		Parameters:   map[string]string{"region": "eu"},
		CreationDate: testNow,
	}}
}

// Makes the record's folder and saves it.
func saveTestRecord(t *testing.T, s *Store, r Record) string {
	t.Helper()
	dir, err := s.Make(r.Execution.Project, r.Execution.ID)
	require.NoError(t, err)
	require.NoError(t, s.Save(r))
	return dir
}

func TestStoreMake(t *testing.T) {
	tests := []struct {
		name        string
		project, id string
		wantErr     bool
	}{
		{name: "a project and an id", project: "alpha", id: "01J"},
		{name: "no project", project: "", id: "01J", wantErr: true},
		{name: "no id", project: "alpha", id: "", wantErr: true},
		{name: "a parent project", project: "..", id: "01J", wantErr: true},
		{name: "a current id", project: "alpha", id: ".", wantErr: true},
		{name: "a project with a separator", project: "a/b", id: "01J", wantErr: true},
		{name: "an id with a separator", project: "alpha", id: "../x", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			s := New(home)

			// Act
			dir, err := s.Make(tt.project, tt.id)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				entries, _ := os.ReadDir(home)
				assert.Empty(t, entries)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(home, tt.project, tt.id), dir)
			assert.DirExists(t, dir)
		})
	}
}

func TestStoreSave(t *testing.T) {
	t.Run("a second save replaces the first", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		r := testRecord("alpha", "01J", model.ExecutionStateStarting)
		dir := saveTestRecord(t, s, r)
		r.Execution.State = model.ExecutionStateComplete
		r.Run = &model.RunState{ID: "01J", Name: "name-01J", State: model.ExecutionStateComplete, CompletionDate: testNow}

		// Act
		err := s.Save(r)

		// Assert
		require.NoError(t, err)
		got, err := s.Load()
		require.NoError(t, err)
		// As JSON: a decoded fold has its indexes, a fold built by hand has none.
		want, err := json.Marshal([]Record{r})
		require.NoError(t, err)
		loaded, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, string(want), string(loaded))
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, 1, "no temporary file is left")
		assert.Equal(t, recordFile, entries[0].Name())
	})
	t.Run("a removed execution is not made again", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		r := testRecord("alpha", "01J", model.ExecutionStateStarting)
		dir := saveTestRecord(t, s, r)
		require.NoError(t, s.Delete("alpha", "01J"))

		// Act
		err := s.Save(r)

		// Assert
		require.Error(t, err)
		assert.NoDirExists(t, dir)
	})
	t.Run("an invalid project is refused", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())

		// Act
		err := s.Save(testRecord("..", "01J", model.ExecutionStateStarting))

		// Assert
		require.Error(t, err)
	})
}

func TestStoreLoad(t *testing.T) {
	t.Run("no executions folder loads nothing", func(t *testing.T) {
		// Arrange
		s := New(filepath.Join(t.TempDir(), "executions"))

		// Act
		got, err := s.Load()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, got)
	})
	t.Run("every project's records load", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		a := testRecord("alpha", "01A", model.ExecutionStateComplete)
		b := testRecord("beta", "01B", model.ExecutionStateRunning)
		saveTestRecord(t, s, a)
		saveTestRecord(t, s, b)

		// Act
		got, err := s.Load()

		// Assert
		require.NoError(t, err)
		assert.ElementsMatch(t, []Record{a, b}, got)
	})
	t.Run("a folder without a record is deleted", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		dir, err := s.Make("alpha", "01J")
		require.NoError(t, err)

		// Act
		got, err := s.Load()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.NoDirExists(t, dir)
	})
	t.Run("an unreadable record is left and named, the others load", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		good := testRecord("alpha", "01A", model.ExecutionStateComplete)
		saveTestRecord(t, s, good)
		bad, err := s.Make("alpha", "01B")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(bad, recordFile), []byte("{"), 0o600))

		// Act
		got, err := s.Load()

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), filepath.Join(bad, recordFile))
		assert.Equal(t, []Record{good}, got)
		assert.FileExists(t, filepath.Join(bad, recordFile))
	})
	t.Run("a record in another execution's folder is unreadable", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		dir, err := s.Make("alpha", "01A")
		require.NoError(t, err)
		other := testRecord("beta", "01B", model.ExecutionStateComplete)
		saveTestRecord(t, s, other)
		content, err := os.ReadFile(filepath.Join(s.dir, "beta", "01B", recordFile))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, recordFile), content, 0o600))

		// Act
		got, err := s.Load()

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), filepath.Join(dir, recordFile))
		assert.Equal(t, []Record{other}, got)
	})
	t.Run("a deleted execution's folder is skipped", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateComplete))
		require.NoError(t, s.Delete("alpha", "01A"))

		// Act
		got, err := s.Load()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, got)
		assert.FileExists(t, filepath.Join(s.dir, "alpha", ".01A.deleted", recordFile))
	})
	t.Run("a file beside the projects is ignored", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		require.NoError(t, os.WriteFile(filepath.Join(s.dir, "notes.txt"), nil, 0o600))

		// Act
		got, err := s.Load()

		// Assert
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestStoreDelete(t *testing.T) {
	t.Run("the folder is renamed with its report and worktree", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		dir := saveTestRecord(t, s, testRecord("alpha", "01J", model.ExecutionStateComplete))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "report", "a"), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "worktree"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "worktree", ".git"), []byte("gitdir: x"), 0o600))
		kept := saveTestRecord(t, s, testRecord("alpha", "01K", model.ExecutionStateComplete))

		// Act
		err := s.Delete("alpha", "01J")

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, dir)
		assert.FileExists(t, filepath.Join(s.dir, "alpha", ".01J.deleted", "worktree", ".git"), "Purge frees it")
		assert.DirExists(t, kept)
	})
	t.Run("a missing execution is no error", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())

		// Act
		err := s.Delete("alpha", "01J")

		// Assert
		require.NoError(t, err)
	})
	t.Run("an invalid id is refused and deletes nothing", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		dir := saveTestRecord(t, s, testRecord("alpha", "01J", model.ExecutionStateComplete))

		// Act
		err := s.Delete("alpha", "..")

		// Assert
		require.Error(t, err)
		assert.DirExists(t, dir)
	})
}

func TestStorePurge(t *testing.T) {
	t.Run("every deleted folder goes, the executions stay", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		gone := saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateComplete))
		require.NoError(t, os.MkdirAll(filepath.Join(gone, "report", "a"), 0o755))
		saveTestRecord(t, s, testRecord("beta", "01B", model.ExecutionStateComplete))
		kept := saveTestRecord(t, s, testRecord("alpha", "01K", model.ExecutionStateComplete))
		require.NoError(t, s.Delete("alpha", "01A"))
		require.NoError(t, s.Delete("beta", "01B"))
		require.NoError(t, os.WriteFile(filepath.Join(s.dir, "notes.txt"), nil, 0o600))

		// Act
		err := s.Purge()

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(s.dir, "alpha", ".01A.deleted"))
		assert.NoDirExists(t, filepath.Join(s.dir, "beta", ".01B.deleted"))
		assert.DirExists(t, kept)
	})
	t.Run("no executions folder is no error", func(t *testing.T) {
		// Arrange
		s := New(filepath.Join(t.TempDir(), "executions"))

		// Act
		err := s.Purge()

		// Assert
		require.NoError(t, err)
	})
	t.Run("an unreadable project is named, the others are purged", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateComplete))
		saveTestRecord(t, s, testRecord("beta", "01B", model.ExecutionStateComplete))
		require.NoError(t, s.Delete("alpha", "01A"))
		require.NoError(t, s.Delete("beta", "01B"))
		locked := filepath.Join(s.dir, "alpha")
		require.NoError(t, os.Chmod(locked, 0o000))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		if _, err := os.ReadDir(locked); err == nil {
			t.Skip("the folder's mode does not stop a read here")
		}

		// Act
		err := s.Purge()

		// Assert
		require.Error(t, err)
		assert.Contains(t, err.Error(), locked)
		assert.NoDirExists(t, filepath.Join(s.dir, "beta", ".01B.deleted"))
	})
}

func TestStoreDeleteProject(t *testing.T) {
	t.Run("every execution of the project goes, the others stay", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateComplete))
		other := saveTestRecord(t, s, testRecord("beta", "01B", model.ExecutionStateComplete))

		// Act
		err := s.DeleteProject("alpha")

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(s.dir, "alpha"))
		assert.DirExists(t, other)
	})
	t.Run("an invalid project is refused and deletes nothing", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		s := New(filepath.Join(home, "executions"))
		dir := saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateComplete))

		// Act
		err := s.DeleteProject("..")

		// Assert
		require.Error(t, err)
		assert.DirExists(t, dir)
	})
}

func TestStoreRecover(t *testing.T) {
	tests := []struct {
		name      string
		state     model.ExecutionState
		wantState model.ExecutionState
		wantError string
		wantCode  model.ExecutionErrorCode
		wantEnd   time.Time
	}{
		{name: "a starting execution was interrupted", state: model.ExecutionStateStarting, wantState: model.ExecutionStateErrored, wantError: interruptedReason, wantCode: model.ExecutionErrorCodeInterrupted, wantEnd: testNow},
		{name: "a running execution was interrupted", state: model.ExecutionStateRunning, wantState: model.ExecutionStateErrored, wantError: interruptedReason, wantCode: model.ExecutionErrorCodeInterrupted, wantEnd: testNow},
		{name: "a cancelling execution was interrupted", state: model.ExecutionStateCancelling, wantState: model.ExecutionStateErrored, wantError: interruptedReason, wantCode: model.ExecutionErrorCodeInterrupted, wantEnd: testNow},
		{name: "a finished execution is kept as it was", state: model.ExecutionStateFailed, wantState: model.ExecutionStateFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := New(t.TempDir())
			saveTestRecord(t, s, testRecord("alpha", "01J", tt.state))

			// Act
			got, err := s.Recover(testNow)

			// Assert
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, tt.wantState, got[0].Execution.State)
			assert.Equal(t, tt.wantError, got[0].Execution.Error)
			assert.Equal(t, tt.wantCode, got[0].Execution.ErrorCode)
			assert.Equal(t, tt.wantEnd, got[0].Execution.CompletionDate)
			saved, err := s.Load()
			require.NoError(t, err)
			assert.Equal(t, got, saved, "the recovered record is saved")
		})
	}
	t.Run("an unreadable record is named, the others recover", func(t *testing.T) {
		// Arrange
		s := New(t.TempDir())
		saveTestRecord(t, s, testRecord("alpha", "01A", model.ExecutionStateRunning))
		bad, err := s.Make("alpha", "01B")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(bad, recordFile), []byte("{"), 0o600))

		// Act
		got, err := s.Recover(testNow)

		// Assert
		require.Error(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, model.ExecutionStateErrored, got[0].Execution.State)
	})
}

func TestStoreConcurrentUse(t *testing.T) {
	// Arrange
	s := New(t.TempDir())
	var wg sync.WaitGroup

	// Act
	for _, id := range []string{"01A", "01B", "01C", "01D"} {
		wg.Go(func() {
			r := testRecord("alpha", id, model.ExecutionStateStarting)
			_, _ = s.Make("alpha", id)
			_ = s.Save(r)
			r.Execution.State = model.ExecutionStateComplete
			_ = s.Save(r)
		})
	}
	wg.Wait()

	// Assert
	got, err := s.Load()
	require.NoError(t, err)
	assert.Len(t, got, 4)
}
