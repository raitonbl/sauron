package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func newRetryCmd(build config.BuildInfo, o options) *cobra.Command {
	c := &cobra.Command{
		Use:   "retry",
		Short: "Run a finished execution again, as a new execution, here in the terminal",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(newRetryExecutionCmd(build, o))
	return c
}

func newRetryExecutionCmd(build config.BuildInfo, o options) *cobra.Command {
	f := &runFlags{}
	c := &cobra.Command{
		Use:     "execution <name>",
		Aliases: []string{"executions", "ex"},
		Short:   "Run a finished execution again: its scenarios, its parameters and its maximum concurrency, under a new name",
		Long: "Run a finished execution again, as the web app's Retry does, as a new execution: the old one stays in the history. " +
			"It runs the scenarios the execution selected that the project still has, and says which it dropped, with the " +
			"parameter values it was given; --set, --preset and --max-concurrency change them, and -l narrows the scenarios: " +
			"-l status=failed keeps those that failed or errored.\n\n" +
			"Like run -p, the running Sauron runs it; with no server, this process runs it and keeps it in Sauron's home. " +
			"The exit status is the answer: 0 passed, 1 failed, 2 errored, 3 cancelled.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			plan, err := f.retryPlanOf(args[0])
			if err != nil {
				return err
			}
			return reportedOutcome(c, plan.runProject(c, build, o))
		},
	}
	flags := c.Flags()
	flags.StringVarP(&f.project, "project", "p", "", "the project of the execution; needed only when two projects have one of that name")
	flags.StringVarP(&f.labels, "selector", "l", "", "only the scenarios with these labels: status=, tag=, group= and feature=, comma separated")
	flags.StringArrayVar(&f.set, "set", nil, "a parameter's value, name=value, repeatable; it wins over the execution's")
	flags.StringVar(&f.preset, "preset", "", "a preset of the project for every scenario that names none of its own")
	flags.StringVar(&f.name, "name", "", "the new execution's name (default: the execution's with -retry-1, -retry-2…, the first no kept execution has)")
	flags.IntVar(&f.maxConcurrency, "max-concurrency", 0, "the most scenarios that run at once (default: the execution's)")
	flags.BoolVar(&f.dryRun, "dry-run", false, "check the project and print what would run, then stop: nothing runs")
	flags.StringVar(&f.report, "report", "", "the folder the report is copied to: new, or empty")
	f.config.bindHome(flags, build)
	f.server.bind(flags)
	f.output.bind(flags)
	return c
}

// Every refusal here is a usage error: nothing has run.
func (f *runFlags) retryPlanOf(execution string) (runPlan, error) {
	f.retry = strings.TrimSpace(execution)
	if f.retry == "" {
		return runPlan{}, errors.New("name the execution to retry")
	}
	if f.maxConcurrency < 0 {
		return runPlan{}, errors.New("--max-concurrency must be at least 1")
	}
	labels, err := parseSelector(f.labels, "status", "tag", "group", "feature")
	if err != nil {
		return runPlan{}, err
	}
	parameters, err := parseParameters(f.set)
	if err != nil {
		return runPlan{}, err
	}
	return runPlan{runFlags: f, selector: labels, parameters: parameters}, nil
}

// The execution to retry, finished, and what its retry is created with: its scope less what the project no longer has,
// which is printed, narrowed by -l; the values it was given, under --set; its maximum concurrency unless one is given.
func (p runPlan) retryPlan(ctx context.Context, h runHost, out, errOut io.Writer) (startPlan, error) {
	all, err := h.executions(ctx, p.project)
	if err != nil {
		return startPlan{}, err
	}
	found, err := pickExecution(all, p.project, p.retry)
	if err != nil {
		return startPlan{}, err
	}
	source := found.Value
	if !model.ExecutionState(source.State).Finished() {
		return startPlan{}, asFailure(fmt.Errorf("execution %q is %s: only a finished execution is retried; stop it, or wait until it ends", source.Name, components.StatusWord(source.State)))
	}
	validation, err := h.validate(ctx, source.Project)
	if err != nil {
		return startPlan{}, err
	}
	if err := checkValid(validation, errOut); err != nil {
		return startPlan{}, err
	}
	scope, dropped := keptEntries(source.Scenario, candidatesOf(validation, ""))
	if len(dropped) > 0 {
		if _, err := fmt.Fprintln(out, droppedLine(dropped)); err != nil {
			return startPlan{}, fmt.Errorf("print: %w", err)
		}
	}
	if len(source.Scenario) > 0 && len(scope) == 0 {
		return startPlan{}, asFailure(fmt.Errorf("no scenario execution %q ran is in project %q any more", source.Name, source.Project))
	}
	selection, err := p.narrow(ctx, h, source, scope, validation)
	if err != nil {
		return startPlan{}, err
	}
	names := make([]string, 0, len(all))
	for _, e := range all {
		if e.Value.Project == source.Project {
			names = append(names, e.Value.Name)
		}
	}
	parameters := givenValues(source)
	maps.Copy(parameters, p.parameters)
	return startPlan{validation: validation, note: p.retryNote(source), req: client.CreateExecution{
		Name:               cmp.Or(p.name, retryName(source.Name, names)),
		Project:            source.Project,
		Scenario:           selection,
		Parameters:         parameters,
		Preset:             p.preset,
		MaximumConcurrency: cmp.Or(p.maxConcurrency, max(1, source.MaximumConcurrency)),
	}}, nil
}

// What -l keeps of the scope: the scope as it is with no -l, else each scenario of it with the labels, by path and
// name; status= reads how the scenario ended in the execution, and failed keeps the errored ones too.
func (p runPlan) narrow(ctx context.Context, h runHost, source client.Execution, scope []string, validation *executionusecase.ValidateResult) ([]string, error) {
	if len(p.selector) == 0 {
		return scope, nil
	}
	states := map[string]string{}
	if _, ok := p.selector["status"]; ok {
		var err error
		if states, err = endedStates(ctx, h, source.ID); err != nil {
			return nil, err
		}
	}
	var out []string
	for _, c := range candidatesOf(validation, "") {
		key := c.path + ":" + c.name
		if (len(scope) == 0 || matchesSelection(scope, c)) &&
			p.selector.matches("tag", tagValues(c.tags)...) &&
			p.selector.matches("group", cmp.Or(c.group, components.None)) &&
			p.selector.matches("feature", c.path) &&
			matchesEnded(p.selector, states[key]) && !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	if len(out) == 0 {
		return nil, asFailure(fmt.Errorf("no scenario of execution %q matches -l %s", source.Name, p.labels))
	}
	return out, nil
}

// The state each scenario of the execution ended in, by path:name.
func endedStates(ctx context.Context, h runHost, id string) (map[string]string, error) {
	features, err := h.features(ctx, id)
	if err != nil {
		return nil, err
	}
	scenarios, err := h.scenarios(ctx, id)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, f := range features {
		paths[f.Value.ID] = f.Value.Path
	}
	states := map[string]string{}
	for _, s := range scenarios {
		states[paths[s.Value.FeatureID]+":"+s.Value.Name] = s.Value.State
	}
	return states, nil
}

func matchesEnded(s selector, state string) bool {
	if want, ok := s["status"]; ok && strings.EqualFold(want, "failed") {
		return state == string(model.StateFailed) || state == string(model.StateErrored)
	}
	return s.matchesState("status", state)
}

// The entries of scope, an execution's scenario list, that name a feature file or a scenario of candidates, and those
// that no longer do. An entry is split at its first ".feature:", as a run splits it.
func keptEntries(scope []string, candidates []candidate) (kept, dropped []string) {
	for _, entry := range scope {
		file, name, named := strings.Cut(entry, ".feature:")
		if named {
			file += ".feature"
		}
		found := false
		for _, c := range candidates {
			if c.path == file && (!named || c.name == name) {
				found = true
				break
			}
		}
		if found {
			kept = append(kept, entry)
		} else {
			dropped = append(dropped, entry)
		}
	}
	return kept, dropped
}

// 1 scenario no longer exists and was dropped: release.feature, "Release notes are posted".
func droppedLine(dropped []string) string {
	shown := make([]string, len(dropped))
	noun := "scenario"
	for i, entry := range dropped {
		file, name, named := strings.Cut(entry, ".feature:")
		if !named {
			noun = "entry"
			shown[i] = entry
			continue
		}
		shown[i] = fmt.Sprintf("%s.feature, %q", file, name)
	}
	if len(dropped) == 1 {
		return fmt.Sprintf("1 %s no longer exists and was dropped: %s.", noun, shown[0])
	}
	if noun == "entry" {
		noun = "entrie"
	}
	return fmt.Sprintf("%d %ss no longer exist and were dropped: %s.", len(dropped), noun, strings.Join(shown, "; "))
}

// The values the execution was given. A value its scenarios with no preset read, which a preset's scenarios read
// otherwise, came from that preset and not from the request: resent, it would override the preset. As the web app's
// Retry keeps them.
func givenValues(source client.Execution) map[string]string {
	out := map[string]string{}
	for name, value := range source.Parameters {
		kept := true
		for _, preset := range source.PresetParameters {
			if v, ok := preset[name]; ok && v != value {
				kept = false
				break
			}
		}
		if kept {
			out[name] = value
		}
	}
	return out
}

// The execution's name with -retry-1, -retry-2… the first that no execution of the project has.
func retryName(name string, taken []string) string {
	for n := 1; ; n++ {
		candidate := fmt.Sprintf("%s-retry-%d", name, n)
		if !slices.Contains(taken, candidate) {
			return candidate
		}
	}
}

func (p runPlan) retryNote(source client.Execution) string {
	switch {
	case len(p.selector) > 0:
		return ""
	case len(p.parameters) == 0 && p.preset == "":
		return fmt.Sprintf("same scope and parameters as %s, ", source.Name)
	default:
		return fmt.Sprintf("same scope as %s, ", source.Name)
	}
}
