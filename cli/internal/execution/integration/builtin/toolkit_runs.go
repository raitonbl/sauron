package builtin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

var errNoRun = errors.New("builtin: nothing has run yet")

func (t *toolkit) recordCommandResult(ctx context.Context, res service.CommandResult, err error) (context.Context, error) {
	t.lastCommandResult = nil
	if err != nil {
		return ctx, err
	}
	t.lastCommandResult = &res
	return ctx, nil
}

// Runs path in a new empty folder of the scenario's.
func (t *toolkit) runLocal(ctx context.Context, path string, args []string) (context.Context, error) {
	if t.files.Dir() == "" {
		return ctx, workspace.ErrNoDir
	}
	dir, err := os.MkdirTemp(t.files.Dir(), "run-*")
	if err != nil {
		return ctx, fmt.Errorf("builtin: run folder: %w", err)
	}
	res, err := t.runner.Run(ctx, service.Command{Path: path, Args: args, Dir: dir})
	return t.recordCommandResult(ctx, res, err)
}

// Absolute, as a run's working folder is another.
func (t *toolkit) absoluteFilePath(alias string) (string, error) {
	p, err := t.files.GetFile(alias)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("builtin: file %s: %w", alias, err)
	}
	return abs, nil
}

// Makes the scenario's file executable by its owner first.
func (t *toolkit) FileIsRun(ctx context.Context, file string, args []string) (context.Context, error) {
	p, err := t.absoluteFilePath(file)
	if err != nil {
		return ctx, err
	}
	info, err := os.Stat(p)
	if err == nil {
		err = os.Chmod(p, info.Mode().Perm()|0o100)
	}
	if err != nil {
		return ctx, fmt.Errorf("builtin: file %s: %w", file, err)
	}
	return t.runLocal(ctx, p, args)
}

func (t *toolkit) JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error) {
	p, err := t.absoluteFilePath(jar)
	if err != nil {
		return ctx, err
	}
	return t.runLocal(ctx, t.javaBinary, append([]string{"-jar", p}, args...))
}

func (t *toolkit) requireLastCommandResult() (service.CommandResult, error) {
	if t.lastCommandResult == nil {
		return service.CommandResult{}, errNoRun
	}
	return *t.lastCommandResult, nil
}

func (t *toolkit) ExitCodeShouldBe(_ context.Context, code int) error {
	res, err := t.requireLastCommandResult()
	if err != nil {
		return err
	}
	if res.ExitCode != code {
		return &step.MismatchError{Expected: strconv.Itoa(code), Actual: strconv.Itoa(res.ExitCode), Err: fmt.Errorf("%w: the exit code is %d, not %d", expect.ErrNotMet, res.ExitCode, code)}
	}
	return nil
}

func (t *toolkit) onOutput(check textCheck) error {
	res, err := t.requireLastCommandResult()
	if err != nil {
		return err
	}
	return t.checkText("the output", bytes.NewReader(res.Stdout), check)
}

func (t *toolkit) onErrorOutput(check textCheck) error {
	res, err := t.requireLastCommandResult()
	if err != nil {
		return err
	}
	return t.checkText("the error output", bytes.NewReader(res.Stderr), check)
}

func (t *toolkit) OutputShouldContain(_ context.Context, text string) error {
	return t.onOutput(t.contains(text))
}

func (t *toolkit) OutputShouldNotContain(_ context.Context, text string) error {
	return t.onOutput(t.notContains(text))
}

func (t *toolkit) OutputShouldMatch(_ context.Context, re *regexp.Regexp) error {
	return t.onOutput(t.matches(re))
}

func (t *toolkit) OutputShouldNotMatch(_ context.Context, re *regexp.Regexp) error {
	return t.onOutput(t.notMatches(re))
}

func (t *toolkit) ErrorOutputShouldContain(_ context.Context, text string) error {
	return t.onErrorOutput(t.contains(text))
}

func (t *toolkit) ErrorOutputShouldNotContain(_ context.Context, text string) error {
	return t.onErrorOutput(t.notContains(text))
}

func (t *toolkit) ErrorOutputShouldMatch(_ context.Context, re *regexp.Regexp) error {
	return t.onErrorOutput(t.matches(re))
}

func (t *toolkit) ErrorOutputShouldNotMatch(_ context.Context, re *regexp.Regexp) error {
	return t.onErrorOutput(t.notMatches(re))
}

func (t *toolkit) ContainerRunsToCompletion(ctx context.Context, _, image string, args []string) (context.Context, error) {
	res, err := t.containers.Run(ctx, image, args)
	return t.recordCommandResult(ctx, res, err)
}

func (t *toolkit) ContainerStartsInBackground(ctx context.Context, alias, image string) (context.Context, error) {
	return ctx, t.containers.Start(ctx, alias, image)
}

func (t *toolkit) CommandRunsInContainer(ctx context.Context, alias string, args []string) (context.Context, error) {
	res, err := t.containers.Exec(ctx, alias, args)
	return t.recordCommandResult(ctx, res, err)
}

// Returns $JAVA_HOME/bin/java when the runs are passed JAVA_HOME, else java on PATH.
func javaBinaryFor(cfg config.Commands) string {
	if home := os.Getenv("JAVA_HOME"); home != "" && slices.Contains(cfg.Environment, "JAVA_HOME") {
		return filepath.Join(home, "bin", "java")
	}
	return "java"
}
