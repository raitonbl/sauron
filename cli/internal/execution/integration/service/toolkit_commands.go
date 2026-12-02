package service

import (
	"context"
	"regexp"
)

// Env of a Command is NAME=value pairs added to the host's allowlisted variables.
type Command struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

type CommandResult struct {
	ExitCode       int
	Stdout, Stderr []byte
}

// Every run, a container's included, replaces the last result. A run fails only when its
// program cannot start, an output stream exceeds execution.commands.max_output or the
// scenario ends; its exit code is for the assertions, which fail when nothing has run yet.
type Commands interface {
	FileIsRun(ctx context.Context, file string, args []string) (context.Context, error)
	// With java -jar.
	JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error)
	ExitCodeShouldBe(ctx context.Context, code int) error
	OutputShouldContain(ctx context.Context, text string) error
	OutputShouldNotContain(ctx context.Context, text string) error
	OutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	OutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
	ErrorOutputShouldContain(ctx context.Context, text string) error
	ErrorOutputShouldNotContain(ctx context.Context, text string) error
	ErrorOutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	ErrorOutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
}

// Each run pulls the image and passes none of the host's environment; every container
// started is removed when the scenario ends.
type Containers interface {
	// To completion.
	ContainerIsRun(ctx context.Context, alias, image string, args []string) (context.Context, error)
	// In the background.
	ContainerIsStarted(ctx context.Context, alias, image string) (context.Context, error)
	// In a container the scenario started.
	ContainerRuns(ctx context.Context, alias string, args []string) (context.Context, error)
}
