package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// failingConfiguration is refused by the run's graph: its repository has an unknown kind.
func failingConfiguration(level string) config.Configuration {
	return config.Configuration{
		Repository: config.Repository{Kind: "unknown", URL: "https://repository.local", Token: "s3cr3t"},
		Log:        config.Log{Level: level},
	}
}

func launcherOf(root pond.Pool, stderr zapcore.WriteSyncer) service.RunnerFactory {
	return newRunnerFactory(struct {
		fx.In
		Build  config.BuildInfo
		Root   pond.Pool `name:"root"`
		Stderr zapcore.WriteSyncer
	}{Build: build, Root: root, Stderr: stderr})
}

func plan(t *testing.T) service.ExecutionPlan {
	dir := t.TempDir()
	return service.ExecutionPlan{ID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", Path: filepath.Join(dir, "collection"), ReportDir: filepath.Join(dir, "report")}
}

func TestRunnerFactoryReturnsTheGraphError(t *testing.T) {
	// Arrange
	root := pond.NewPool(2)
	t.Cleanup(root.StopAndWait)
	launch := launcherOf(root, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))

	// Act
	result, err := launch(t.Context(), failingConfiguration("error"), plan(t))

	// Assert
	assert.Nil(t, result)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")
}

func TestRunnerFactoryLeavesTheRootPoolRunning(t *testing.T) {
	tests := []struct {
		name    string
		context func(t *testing.T) context.Context
	}{
		{name: "failing", context: func(t *testing.T) context.Context { return t.Context() }},
		{name: "cancelled before start", context: func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			return ctx
		}},
	}
	// Arrange
	root := pond.NewPool(2)
	t.Cleanup(root.StopAndWait)
	launch := launcherOf(root, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := launch(tt.context(t), failingConfiguration("error"), plan(t))

			// Assert
			require.Error(t, err)
			assert.False(t, root.Stopped())
			ran := false
			require.NoError(t, root.Submit(func() { ran = true }).Wait())
			assert.True(t, ran)
		})
	}
}

func TestRunnerFactoryLogsWithTheExecutionID(t *testing.T) {
	// Arrange
	root := pond.NewPool(2)
	t.Cleanup(root.StopAndWait)
	var written bytes.Buffer
	p := plan(t)
	launch := launcherOf(root, zapcore.Lock(zapcore.AddSync(&written)))

	// Act
	_, err := launch(t.Context(), failingConfiguration("debug"), p)

	// Assert
	require.Error(t, err)
	require.NotEmpty(t, written.String())
	for line := range strings.Lines(written.String()) {
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &fields), line)
		assert.Equal(t, p.ID, fields["execution.id"], line)
	}
}

func TestRunnerFactoryWrapsTheRunError(t *testing.T) {
	// Arrange
	root := pond.NewPool(2)
	t.Cleanup(root.StopAndWait)
	launch := launcherOf(root, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))
	cfg := config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "s3cr3t"}, Log: config.Log{Level: "error"}}

	// Act
	result, err := launch(t.Context(), cfg, plan(t))

	// Assert
	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "run: execution: "), err.Error())
	assert.True(t, errors.Is(err, fs.ErrNotExist), err.Error())
}
