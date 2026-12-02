// Package process runs a scenario's programs with stdin closed, capped output and an allowlisted environment.
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

// Between SIGTERM and SIGKILL.
const terminationGrace = 5 * time.Second

var errOutputTooLong = errors.New("longer than execution.commands.max_output")

var alwaysPassedEnv = []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL"}

type Runner struct {
	passedEnvNames   []string
	deniedEnvPrefix  string
	maxOutput        int64
	terminationGrace time.Duration
	groups           *procgroup.Registry
}

// Passes a run alwaysPassedEnv and cfg's variables, never one named <envPrefix>_*. Each run's group
// is in groups while it runs.
func New(cfg config.Commands, envPrefix string, groups *procgroup.Registry) *Runner {
	r := &Runner{deniedEnvPrefix: strings.ToUpper(envPrefix) + "_", maxOutput: int64(cfg.MaxOutput), terminationGrace: terminationGrace, groups: groups}
	for _, name := range slices.Concat(alwaysPassedEnv, cfg.Environment) {
		if r.allowed(name) {
			r.passedEnvNames = append(r.passedEnvNames, name)
		}
	}
	return r
}

// Runs cmd to completion. A non-zero exit is a result; it fails only when the program cannot start,
// writes more than max_output on a stream, or ctx ends first.
func (r *Runner) Run(ctx context.Context, cmd service.Command) (service.CommandResult, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	stdout := &cappedOutput{stream: "output", max: r.maxOutput, stop: stop}
	stderr := &cappedOutput{stream: "error output", max: r.maxOutput, stop: stop}
	c := exec.CommandContext(ctx, cmd.Path, cmd.Args...)
	c.Dir, c.Env, c.Stdout, c.Stderr = cmd.Dir, r.environ(cmd.Env), stdout, stderr
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return r.signalGroup(c.Process, syscall.SIGTERM) }
	// Once the process exits or is cancelled, the pipes a leftover child holds are closed
	// after the grace, and exec kills the process itself.
	c.WaitDelay = r.terminationGrace
	if err := c.Start(); err != nil {
		return service.CommandResult{}, fmt.Errorf("process: %s: %w", cmd.Path, err)
	}
	r.groups.Register(c.Process.Pid)
	err := c.Wait()
	// What is left of the group, children that outlived the process or ignored SIGTERM.
	_ = r.signalGroup(c.Process, syscall.SIGKILL)
	r.groups.Remove(c.Process.Pid)
	if cause := context.Cause(ctx); cause != nil {
		return service.CommandResult{}, fmt.Errorf("process: %s: %w", cmd.Path, cause)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		return service.CommandResult{}, fmt.Errorf("process: %s: %w", cmd.Path, err)
	}
	return service.CommandResult{ExitCode: c.ProcessState.ExitCode(), Stdout: stdout.buf.Bytes(), Stderr: stderr.buf.Bytes()}, nil
}

func (r *Runner) allowed(name string) bool {
	return !strings.HasPrefix(strings.ToUpper(name), r.deniedEnvPrefix)
}

// Never returns nil: a nil Env would pass the host's whole environment.
func (r *Runner) environ(extra []string) []string {
	env := make([]string, 0, len(r.passedEnvNames)+len(extra))
	for _, name := range r.passedEnvNames {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	for _, kv := range extra {
		if name, _, _ := strings.Cut(kv, "="); r.allowed(name) {
			env = append(env, kv)
		}
	}
	return env
}

func (r *Runner) signalGroup(p *os.Process, sig syscall.Signal) error {
	if err := syscall.Kill(-p.Pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("process: signal the group of %d: %w", p.Pid, err)
	}
	return nil
}

// Keeps up to max bytes. Past them it stops the run and drains the rest, so the program never
// blocks on a full pipe while it is being stopped.
type cappedOutput struct {
	stream string
	max    int64
	stop   context.CancelCauseFunc
	buf    bytes.Buffer
}

func (w *cappedOutput) Write(p []byte) (int, error) {
	if int64(w.buf.Len()+len(p)) > w.max {
		w.stop(fmt.Errorf("the %s is %w", w.stream, errOutputTooLong))
		return len(p), nil
	}
	w.buf.Write(p) // a bytes.Buffer never fails a write
	return len(p), nil
}
