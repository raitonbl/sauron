package builtin

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// inFreshDir matches a command of path and args, run in a new empty folder of the
// scenario's.
func inFreshDir(s *runtime.State, path string, args ...string) any {
	return mock.MatchedBy(func(cmd service.Command) bool {
		entries, err := os.ReadDir(cmd.Dir)
		return cmd.Path == path && slices.Equal(cmd.Args, args) && cmd.Env == nil &&
			filepath.Dir(cmd.Dir) == s.Dir() && err == nil && len(entries) == 0
	})
}

// ran is the setup of a scenario whose file cli, run, leaves res.
func ran(res service.RunResult) func(m toolkitMocks, s *runtime.State) {
	return func(m toolkitMocks, s *runtime.State) {
		scenarioFile(s, "cli", "#!/bin/sh\n")
		m.runner.On("Run", mock.Anything, mock.Anything).Return(res, nil).Once()
	}
}

// afterRun runs the file cli, then checks.
func afterRun(check func(ctx context.Context, tk *toolkit) error) func(ctx context.Context, tk *toolkit) error {
	return func(ctx context.Context, tk *toolkit) error {
		if _, err := tk.FileIsRun(ctx, "cli", nil); err != nil {
			return err
		}
		return check(ctx, tk)
	}
}

func TestToolkitRuns(t *testing.T) {
	result := service.RunResult{ExitCode: 2, Stdout: []byte("version 1.0.0\n"), Stderr: []byte("warning: deprecated\n")}
	version := regexp.MustCompile(`\d+\.\d+\.\d+`)
	run(t, []toolkitCase{
		{
			name: "a scenario file run with its arguments, made executable, in a new folder",
			setup: func(m toolkitMocks, s *runtime.State) {
				p := scenarioFile(s, "cli", "#!/bin/sh\n")
				m.runner.On("Run", mock.Anything, inFreshDir(s, p, "--version")).Return(result, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.FileIsRun(ctx, "cli", []string{"--version"})
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				p, err := s.GetFile("cli")
				require.NoError(t, err)
				info, err := os.Stat(p)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
			},
		},
		{
			name: "each run gets a folder of its own",
			setup: func(m toolkitMocks, s *runtime.State) {
				p := scenarioFile(s, "cli", "#!/bin/sh\n")
				m.runner.On("Run", mock.Anything, inFreshDir(s, p)).Run(func(args mock.Arguments) {
					cmd := args.Get(1).(service.Command) //nolint:forcetypeassert // the runner takes a Command
					require.NoError(t, os.WriteFile(filepath.Join(cmd.Dir, "left"), nil, 0o600))
				}).Return(result, nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsRun(ctx, "cli", nil); err != nil {
					return err
				}
				_, err := tk.FileIsRun(ctx, "cli", nil)
				return err
			},
		},
		{
			name: "a jar run with java -jar",
			setup: func(m toolkitMocks, s *runtime.State) {
				p := scenarioFile(s, "app", "jar")
				m.runner.On("Run", mock.Anything, inFreshDir(s, "java", "-jar", p, "--help")).Return(result, nil).Once()
			},
			act: afterRunOf(func(ctx context.Context, tk *toolkit) (context.Context, error) {
				return tk.JarIsRun(ctx, "app", []string{"--help"})
			}, func(ctx context.Context, tk *toolkit) error { return tk.ExitCodeShouldBe(ctx, 2) }),
		},
		{
			name:    "a file the scenario does not have",
			act:     func(ctx context.Context, tk *toolkit) error { _, err := tk.FileIsRun(ctx, "cli", nil); return err },
			wantErr: step.ErrNoFile,
		},
		{
			name: "a run that fails, such as an output over the cap",
			setup: func(m toolkitMocks, s *runtime.State) {
				scenarioFile(s, "cli", "#!/bin/sh\n")
				m.runner.On("Run", mock.Anything, mock.Anything).Return(nil, errBoom).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { _, err := tk.FileIsRun(ctx, "cli", nil); return err },
			wantErr: errBoom,
		},
		{
			name: "a run that fails replaces the result with none",
			setup: func(m toolkitMocks, s *runtime.State) {
				scenarioFile(s, "cli", "#!/bin/sh\n")
				m.runner.On("Run", mock.Anything, mock.Anything).Return(result, nil).Once()
				m.runner.On("Run", mock.Anything, mock.Anything).Return(nil, errBoom).Once()
			},
			act: afterRun(func(ctx context.Context, tk *toolkit) error {
				_, _ = tk.FileIsRun(ctx, "cli", nil)
				return tk.ExitCodeShouldBe(ctx, 2)
			}),
			wantErr: errNoRun,
		},
		{
			name: "a run before the scenario has its folder",
			setup: func(_ toolkitMocks, s *runtime.State) {
				scenarioFile(s, "cli", "#!/bin/sh\n")
				s.WithDir("")
			},
			act:     func(ctx context.Context, tk *toolkit) error { _, err := tk.FileIsRun(ctx, "cli", nil); return err },
			wantErr: workspace.ErrNoDir,
		},
		{
			name:    "an assertion before any run",
			act:     func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldContain(ctx, "ok") },
			wantErr: errNoRun,
			wantMsg: "builtin: nothing has run yet",
		},
		{
			name:  "a non-zero exit code is a result",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ExitCodeShouldBe(ctx, 2) }),
		},
		{
			name:    "another exit code",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ExitCodeShouldBe(ctx, 0) }),
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the exit code is 2, not 0",
		},
		{
			name:  "the output contains",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldContain(ctx, "1.0.0") }),
		},
		{
			name:    "the output does not contain",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldContain(ctx, "2.0.0") }),
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: the output does not contain "2.0.0"`,
		},
		{
			name:  "the output should not contain",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldNotContain(ctx, "warning") }),
		},
		{
			name:    "the output contains what it should not",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldNotContain(ctx, "version") }),
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: the output contains "version"`,
		},
		{
			name:  "the output matches",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldMatch(ctx, version) }),
		},
		{
			name:  "the output does not match",
			setup: ran(result),
			act: afterRun(func(ctx context.Context, tk *toolkit) error {
				return tk.OutputShouldNotMatch(ctx, regexp.MustCompile("^warning"))
			}),
		},
		{
			name:    "the output matches what it should not",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.OutputShouldNotMatch(ctx, version) }),
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the output matches `\\d+\\.\\d+\\.\\d+`",
		},
		{
			name:  "the error output contains",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ErrorOutputShouldContain(ctx, "deprecated") }),
		},
		{
			name:    "the error output does not contain",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ErrorOutputShouldContain(ctx, "1.0.0") }),
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: the error output does not contain "1.0.0"`,
		},
		{
			name:  "the error output should not contain",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ErrorOutputShouldNotContain(ctx, "error") }),
		},
		{
			name:  "the error output matches",
			setup: ran(result),
			act: afterRun(func(ctx context.Context, tk *toolkit) error {
				return tk.ErrorOutputShouldMatch(ctx, regexp.MustCompile("^warning"))
			}),
		},
		{
			name:    "the error output does not match",
			setup:   ran(result),
			act:     afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ErrorOutputShouldMatch(ctx, version) }),
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the error output does not match `\\d+\\.\\d+\\.\\d+`",
		},
		{
			name:  "the error output should not match",
			setup: ran(result),
			act:   afterRun(func(ctx context.Context, tk *toolkit) error { return tk.ErrorOutputShouldNotMatch(ctx, version) }),
		},
	})
}

// afterRunOf runs, then checks.
func afterRunOf(act func(ctx context.Context, tk *toolkit) (context.Context, error), check func(ctx context.Context, tk *toolkit) error) func(ctx context.Context, tk *toolkit) error {
	return func(ctx context.Context, tk *toolkit) error {
		if _, err := act(ctx, tk); err != nil {
			return err
		}
		return check(ctx, tk)
	}
}

func TestToolkitContainers(t *testing.T) {
	result := service.RunResult{ExitCode: 3, Stdout: []byte("ready\n")}
	run(t, []toolkitCase{
		{
			name: "a container run to completion leaves the result",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.containers.On("Run", mock.Anything, "app", appImage, []string{"--check"}).Return(result, nil).Once()
			},
			act: afterRunOf(func(ctx context.Context, tk *toolkit) (context.Context, error) {
				return tk.ContainerIsRun(ctx, "app", appImage, []string{"--check"})
			}, func(ctx context.Context, tk *toolkit) error { return tk.ExitCodeShouldBe(ctx, 3) }),
		},
		{
			name: "a container that cannot run",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.containers.On("Run", mock.Anything, "app", appImage, []string(nil)).Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ContainerIsRun(ctx, "app", appImage, nil)
				return err
			},
			wantErr: errBoom,
		},
		{
			name: "a container started, then a command run in it",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.containers.On("Start", mock.Anything, "db", appImage).Return(nil).Once()
				m.containers.On("Exec", mock.Anything, "db", []string{"pg_isready"}).Return(result, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.ContainerIsStarted(ctx, "db", appImage); err != nil {
					return err
				}
				if _, err := tk.ContainerRuns(ctx, "db", []string{"pg_isready"}); err != nil {
					return err
				}
				return tk.OutputShouldContain(ctx, "ready")
			},
		},
		{
			name: "a container that cannot start",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.containers.On("Start", mock.Anything, "db", appImage).Return(errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ContainerIsStarted(ctx, "db", appImage)
				return err
			},
			wantErr: errBoom,
		},
		{
			name: "a command in a container the scenario did not start",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.containers.On("Exec", mock.Anything, "db", []string{"pg_isready"}).Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ContainerRuns(ctx, "db", []string{"pg_isready"})
				return err
			},
			wantErr: errBoom,
		},
	})
}

func TestJavaOf(t *testing.T) {
	tests := []struct {
		name     string
		cfg      config.Commands
		javaHome string
		want     string
	}{
		{name: "JAVA_HOME passed through", cfg: config.Commands{Environment: []string{"JAVA_HOME"}}, javaHome: "/opt/jdk", want: filepath.Join("/opt/jdk", "bin", "java")},
		{name: "JAVA_HOME not passed through", javaHome: "/opt/jdk", want: "java"},
		{name: "JAVA_HOME passed through but unset", cfg: config.Commands{Environment: []string{"JAVA_HOME"}}, want: "java"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("JAVA_HOME", tt.javaHome)

			// Act
			got := javaOf(tt.cfg)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
