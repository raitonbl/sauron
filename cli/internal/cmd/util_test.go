package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

const testConfigHeader = "apiVersion: hecate.delfimarime.github.io/v1alpha1\nkind: Configuration\n"

var (
	build    = config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT", Hash: "abc"}
	book     = orchestrator.Unit{Book: "smoke", Path: "books/smoke"}
	feature  = orchestrator.Unit{Path: "single.feature"}
	errBoom  = errors.New("boom")
	errWrite = errors.New("broken pipe")
)

// workspace is a directory on the operating system's filesystem holding one book, a
// configuration file and where logs go.
type workspace struct {
	book string
	cfg  string
	logs string
}

// newWorkspace writes a book of one feature file and a configuration file under a
// temporary directory.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	dir := t.TempDir()
	w := workspace{book: filepath.Join(dir, "smoke"), cfg: filepath.Join(dir, "hecate.yaml"), logs: filepath.Join(dir, "logs")}
	require.NoError(t, os.MkdirAll(w.book, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.book, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given a\n"), 0o600))
	require.NoError(t, os.WriteFile(w.cfg, []byte(testConfigHeader+"spec:\n  execution:\n    concurrency: 2\n"), 0o600))
	return w
}

// execute runs the command c with args, as the binary would, and returns its output.
// The logger only reports errors, to keep the test's output readable.
func execute(t *testing.T, c *cobra.Command, args ...string) (string, error) {
	t.Helper()
	t.Setenv("HECATE_LOG_LEVEL", "error")
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	c.SetArgs(args)
	err := c.ExecuteContext(t.Context())
	return out.String(), err
}

// newWriter returns an output that keeps what is written to it and answers err.
func newWriter(t *testing.T, err error) (*MockBasedWriter, *bytes.Buffer) {
	t.Helper()
	var written bytes.Buffer
	w := &MockBasedWriter{}
	w.On("Write", mock.Anything).Run(func(args mock.Arguments) { written.Write(args.Get(0).([]byte)) }).Return(0, err)
	return w, &written
}

// assertErr checks err against want, matched by its text; want is nil when no error
// is expected.
func assertErr(t *testing.T, want, err error) {
	t.Helper()
	if want == nil {
		assert.NoError(t, err)
		return
	}
	assert.ErrorContains(t, err, want.Error())
}

func TestUnitLabel(t *testing.T) {
	tests := []struct {
		name string
		unit orchestrator.Unit
		want string
	}{
		{name: "a book names itself and its directory", unit: book, want: "book smoke (books/smoke)"},
		{name: "a feature file names its path", unit: feature, want: "feature single.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := unitLabel(tt.unit)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
