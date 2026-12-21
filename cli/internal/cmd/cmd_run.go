package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var (
	errScenariosFailed = errors.New("one or more feature files did not pass")
	errRunCancelled    = errors.New("the execution was cancelled")
	errRunErrored      = errors.New("the execution errored")
	errRunWhich        = errors.New("give one of -p <project>, -d <directory> or --git <uri>")
	errNoServer        = errors.New("no Sauron answers")
)

// The flags of run: where the project comes from, which scenarios, with what, and how it prints.
type runFlags struct {
	// The execution retry runs again; empty for run.
	retry          string
	config         configFlags
	server         serverFlags
	output         outputFlags
	project, dir   string
	git, ref, path string
	tests          []string
	labels         string
	set            []string
	preset         string
	name           string
	maxConcurrency int
	dryRun         bool
	report         string
}

// What a run is asked, once its flags are read.
type runPlan struct {
	*runFlags
	selector   selector
	parameters map[string]string
}

func newRunCmd(build config.BuildInfo, o options) *cobra.Command {
	f := &runFlags{}
	c := &cobra.Command{
		Use:   "run",
		Short: "Run a project's scenarios: one of Sauron's home with -p, a folder or a feature file with -d, or a Git repository with --git",
		Long: "Run a project's scenarios and print each group as it runs, then how each ended, the failures and where the report is. " +
			"The exit status is the answer: 0 passed, 1 failed, 2 errored, 3 cancelled.\n\n" +
			"With -p the running Sauron runs it, and it shows in the web app; with no server, this process runs it and keeps it " +
			"in Sauron's home all the same. With -d or --git this process runs it, and keeps nothing.\n\n" +
			"Ctrl+C stops the execution as the web app's Stop does; a second one ends the command.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			plan, err := f.plan(c)
			if err != nil {
				return err
			}
			if plan.project != "" {
				return reportedOutcome(c, plan.runProject(c, build, o))
			}
			return reportedOutcome(c, plan.runSource(c, build, o))
		},
	}
	flags := c.Flags()
	flags.StringVarP(&f.project, "project", "p", "", "a project of Sauron's home, by its name")
	flags.StringVarP(&f.dir, "dir", "d", "", "a project folder, or one feature file, anywhere on disk")
	flags.StringVar(&f.git, "git", "", "a Git repository's URI, cloned for this run only")
	flags.StringVar(&f.ref, "ref", "", "with --git: the branch, tag or commit to run (default main)")
	flags.StringVar(&f.path, "path", "", "with --git: the repository's folder that holds the project, '/' separated")
	bindTests(c, &f.tests)
	flags.StringVarP(&f.labels, "selector", "l", "", "only the scenarios with these labels: tag=, group= and feature=, comma separated")
	flags.StringArrayVar(&f.set, "set", nil, "a parameter's value, name=value, repeatable; it wins over a preset and the project's values")
	flags.StringVar(&f.preset, "preset", "", "a preset of the project for every scenario that names none of its own")
	flags.StringVar(&f.name, "name", "", "the execution's name, unique among the project's executions")
	flags.IntVar(&f.maxConcurrency, "max-concurrency", 1, "the most scenarios that run at once, at most the machine's logical CPUs")
	flags.BoolVar(&f.dryRun, "dry-run", false, "check the project and print what would run, then stop: nothing runs")
	flags.StringVar(&f.report, "report", "", "the folder the report is written to: new, or empty")
	f.config.bindFile(flags, build)
	f.config.bindHome(flags, build)
	f.config.bindEngine(flags)
	f.server.bind(flags)
	f.output.bind(flags)
	_ = c.MarkFlagRequired("name")
	return c
}

// Every refusal here is a usage error: nothing has run.
func (f *runFlags) plan(c *cobra.Command) (runPlan, error) {
	if n := countSet(f.project, f.dir, f.git); n != 1 {
		return runPlan{}, errRunWhich
	}
	if f.git == "" && (f.ref != "" || f.path != "") {
		return runPlan{}, errors.New("--ref and --path take --git")
	}
	if f.project != "" && (c.Flags().Changed("config") || c.Flags().Changed("engine")) {
		return runPlan{}, errors.New("--config and --engine take -d or --git: with -p the running Sauron's configuration applies, or home's")
	}
	if strings.TrimSpace(f.name) == "" {
		return runPlan{}, errors.New("--name is empty: every execution has a name")
	}
	if f.maxConcurrency < 1 {
		return runPlan{}, errors.New("--max-concurrency must be at least 1")
	}
	labels, err := parseSelector(f.labels, "tag", "group", "feature")
	if err != nil {
		return runPlan{}, err
	}
	parameters, err := parseParameters(f.set)
	if err != nil {
		return runPlan{}, err
	}
	if f.git != "" {
		if err := (runSource{kind: sourceGit, ref: f.ref, subPath: f.path}).check(f.git); err != nil {
			return runPlan{}, err
		}
	}
	return runPlan{runFlags: f, selector: labels, parameters: parameters}, nil
}

// --set name=value, repeatable.
func parseParameters(entries []string) (map[string]string, error) {
	parameters := map[string]string{}
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !config.ValidParameterName(name) {
			return nil, fmt.Errorf("--set %q: name=value, the name of letters, digits and underscores", entry)
		}
		parameters[name] = value
	}
	return parameters, nil
}

func countSet(values ...string) int {
	n := 0
	for _, v := range values {
		if v != "" {
			n++
		}
	}
	return n
}

// A project of home: the server runs it when one answers; else this process runs it, holding home.
func (p runPlan) runProject(c *cobra.Command, build config.BuildInfo, o options) error {
	cfg, err := p.config.load(build)
	if err != nil {
		return err
	}
	if err := p.server.check(cfg); err != nil {
		return err
	}
	out := p.output.writer(c.OutOrStdout())
	style := components.NewStyle(out, p.output.noColor)
	if err := p.checkReport(); err != nil {
		return maskBeforeGraph(cfg, err)
	}
	var server string
	err = asErrored(execute(c.Context(), build, cfg, func(ctx context.Context, d versionDeps) error {
		cl, err := p.server.client(d.Client, cfg)
		if err != nil {
			return err
		}
		server = cl.Server()
		if !cl.Answers(ctx) {
			return errNoServer
		}
		return p.start(ctx, remoteHost{remoteDriver{client: cl}}, out, c.ErrOrStderr(), style)
	}, newFxOption()))
	if !errors.Is(err, errNoServer) {
		return err
	}
	return p.inProcess(c, build, o, cfg.Home, server, out, style)
}

// What the execution is created with, the check it follows, and what its header says before the count.
type startPlan struct {
	req        client.CreateExecution
	validation *executionusecase.ValidateResult
	note       string
}

// Checks the project, creates the execution on h and follows it until it ends; with --dry-run, prints what would run.
func (p runPlan) start(ctx context.Context, h runHost, out, errOut io.Writer, style components.Style) error {
	plan, err := p.planOn(ctx, h, out, errOut)
	if err != nil {
		return err
	}
	if p.dryRun {
		return p.printDryRun(out, plan)
	}
	id, err := h.create(ctx, plan.req)
	if err != nil {
		return err
	}
	printer := newRunPrinter(out, style, p.output.verbose, h.mask())
	printer.note = plan.note
	e, items, err := followRun(ctx, h, id, printer)
	return p.finish(printer, e, items, err)
}

func (p runPlan) planOn(ctx context.Context, h runHost, out, errOut io.Writer) (startPlan, error) {
	if p.retry != "" {
		return p.retryPlan(ctx, h, out, errOut)
	}
	validation, err := h.validate(ctx, p.project)
	if err != nil {
		return startPlan{}, err
	}
	selection, err := p.selection(validation, "", errOut)
	if err != nil {
		return startPlan{}, err
	}
	return startPlan{validation: validation, req: client.CreateExecution{
		Name: p.name, Project: p.project, Scenario: selection, Parameters: p.parameters, Preset: p.preset, MaximumConcurrency: p.maxConcurrency,
	}}, nil
}

type recorderDeps struct {
	fx.In
	Executions     service.ExecutionService
	Mask           *config.SecretMask
	Validate       appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	Create         appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
	Get            appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	List           appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	One            appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	ListExecutions appusecase.UseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]
	ListFeatures   appusecase.UseCase[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult]
	Cancel         appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
}

// No server answers: this process runs the execution as the server would, and keeps it in home, which it holds
// meanwhile. A home another process holds is refused: that process is a server that does not answer, or a run.
func (p runPlan) inProcess(c *cobra.Command, build config.BuildInfo, o options, home, server string, out io.Writer, style components.Style) (err error) {
	lock, err := lockHome(home, c.Name())
	if held, ok := errors.AsType[*HomeLockedError](err); ok {
		return asUnreachable(fmt.Errorf("no Sauron answers at %s, and %w: run again once it answers, or once that process ends", server, held))
	}
	if err != nil {
		return asErrored(err)
	}
	defer func() { err = errors.Join(err, asErrored(lock.release())) }()
	cfg, err := serverConfig(build, p.config)
	if err != nil {
		return err
	}
	return asErrored(execute(c.Context(), build, cfg, func(ctx context.Context, d recorderDeps) error {
		return p.start(ctx, newLocalHost(d), out, c.ErrOrStderr(), style)
	}, fx.Options(newFxOption(asRecorder(), withStepGroups(o.drain.stepGroups())), fx.Options(o.runGraph...))))
}

// What -t and -l select of a valid project; an invalid one prints its problems and fails.
func (p runPlan) selection(validation *executionusecase.ValidateResult, project string, errOut io.Writer) ([]string, error) {
	if err := checkValid(validation, errOut); err != nil {
		return nil, err
	}
	return resolveSelection(candidatesOf(validation, project), p.tests, p.selector)
}

// An invalid project prints its problems and fails.
func checkValid(validation *executionusecase.ValidateResult, errOut io.Writer) error {
	if !validation.Valid() {
		return asFailure(errors.Join(errInvalidFeatures, components.WriteValidation(errOut, validation)))
	}
	return nil
}

// --dry-run: what would run, by group, and nothing more.
func (p runPlan) printDryRun(out io.Writer, plan startPlan) error {
	return printDryRun(out, plan.validation, "", plan.req.Name, plan.note, plan.req.Scenario)
}

// What would run of validation, the project read from disk under project when it is not empty, by group.
func printDryRun(out io.Writer, validation *executionusecase.ValidateResult, project, name, note string, selection []string) error {
	var items []client.Item[client.Scenario]
	for _, c := range candidatesOf(validation, project) {
		if len(selection) == 0 || matchesSelection(selection, c) {
			items = append(items, client.Item[client.Scenario]{Value: client.Scenario{Name: c.name, ExecutionGroup: c.group, State: "PENDING"}})
		}
	}
	t := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "mode"}, {Header: "scenarios"}}}
	groups := groupsOf(items)
	for _, g := range groups {
		t.Rows = append(t.Rows, []string{g.name, modeOf(g), fmt.Sprint(g.total)})
	}
	if _, err := fmt.Fprintf(out, "%s: %s%s in %s\n", name, note, plural(len(items), "scenario"), plural(len(groups), "group")); err != nil {
		return fmt.Errorf("print: %w", err)
	}
	if err := t.Write(out, false); err != nil {
		return err
	}
	if _, err := io.WriteString(out, "Nothing was started: --dry-run.\n"); err != nil {
		return fmt.Errorf("print: %w", err)
	}
	return nil
}

func matchesSelection(selection []string, c candidate) bool {
	for _, entry := range selection {
		if entry == c.path+":"+c.name || entry == c.path {
			return true
		}
	}
	return false
}

// --report must be new or empty, and writable, before anything runs.
func (p runPlan) checkReport() error {
	if p.report == "" {
		return nil
	}
	_, statErr := os.Stat(p.report)
	made := errors.Is(statErr, fs.ErrNotExist)
	if err := os.MkdirAll(p.report, 0o750); err != nil {
		return asErrored(fmt.Errorf("cannot write the report to %s: %w; nothing was started", p.report, err))
	}
	entries, err := os.ReadDir(p.report)
	if err == nil && len(entries) > 0 {
		return asErrored(fmt.Errorf("cannot write the report to %s: it is not empty; nothing was started", p.report))
	}
	probe, err := os.CreateTemp(p.report, ".sauron-")
	if err != nil {
		return asErrored(fmt.Errorf("cannot write the report to %s: %w; nothing was started", p.report, err))
	}
	err = errors.Join(probe.Close(), os.Remove(probe.Name()))
	// The run writes it; a run refused before it starts leaves none.
	if made {
		err = errors.Join(err, os.Remove(p.report))
	}
	return err
}

// Prints how a followed execution ended, copies its report to --report, and exits with its state.
func (p runPlan) finish(printer *runPrinter, e client.Execution, items []client.Item[client.Scenario], err error) error {
	if err != nil {
		return err
	}
	report := e.ReportDirectory
	if p.report != "" {
		if err := os.CopyFS(p.report, os.DirFS(e.ReportDirectory)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return asErrored(fmt.Errorf("copy the report to %s: %w", p.report, err))
		}
		report = p.report
	}
	if err := printer.final(e, items, "Report: "+report+"\n"); err != nil {
		return err
	}
	return outcomeError(model.ExecutionState(e.State))
}

// A folder, a feature file or a Git repository: this process runs it and keeps nothing in home. Without --report, its
// report goes to a temporary folder, removed once it ends.
func (p runPlan) runSource(c *cobra.Command, build config.BuildInfo, o options) (err error) {
	p.config.parameters = p.set
	p.config.concurrency, p.config.hasConcurrencyFlag = p.maxConcurrency, true
	cfg, err := p.config.load(build, config.Credentials, config.EngineSelected, runtime.CommitMessageRenders)
	if err != nil {
		return err
	}
	if err := p.checkReport(); err != nil {
		return maskBeforeGraph(cfg, err)
	}
	source, target := runSource{kind: sourceLocal}, p.dir
	if p.git != "" {
		source, target = runSource{kind: sourceGit, ref: p.ref, subPath: p.path}, p.git
	}
	src, err := source.open(c.Context(), cfg, target, o.openLocal, o.openGit)
	if err != nil {
		return asFailure(maskBeforeGraph(cfg, err))
	}
	defer func() { err = closeSource(cfg, src, err) }()
	// Before the graph is built: the scenarios read the parameters, a preset's filled once, here, with the
	// execution's date, pinned now for every step too.
	cfg.Date = time.Now().UTC()
	src.FillPresets(c.Context(), runtime.NewPresetResolver(cfg))
	presets := src.PresetParameterValues(cfg.Parameters)
	cfg.Parameters, cfg.PresetParameters = src.ParameterValues(cfg.Parameters), presets
	if p.preset != "" {
		values, ok := presets[p.preset]
		if !ok {
			return asFailure(fmt.Errorf("--preset %q: no preset file of the project holds it", p.preset))
		}
		cfg.Parameters = values
	}
	req := executionusecase.RunRequest{Path: target, Source: src, Scenario: source.selection(target), Name: p.name, ReportDirectory: p.report}
	out := p.output.writer(c.OutOrStdout())
	return p.inline(c.Context(), out, c.ErrOrStderr(), build, cfg, req, o)
}

type runDeps struct {
	fx.In
	Validate   appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	Run        appusecase.UseCase[executionusecase.RunRequest, executionusecase.RunResult]
	Executions service.ExecutionService
	Get        appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	List       appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	One        appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	Cancel     appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
	Mask       *config.SecretMask
	Cfg        config.Configuration
}

func (p runPlan) inline(ctx context.Context, out, errOut io.Writer, build config.BuildInfo, cfg config.Configuration, req executionusecase.RunRequest, o options) error {
	return asErrored(execute(ctx, build, cfg, func(ctx context.Context, deps runDeps) error {
		return p.runWith(ctx, out, errOut, deps, req)
	}, fx.Options(newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(o.drain.stepGroups())), fx.Options(o.runGraph...)), app.WithTracing()))
}

// Checks the project, then runs what -t and -l select and follows it; the run use case cancels the execution when ctx
// ends, and returns once it has ended.
func (p runPlan) runWith(ctx context.Context, out, errOut io.Writer, deps runDeps, req executionusecase.RunRequest) error {
	validation, err := deps.Validate.Execute(ctx, executionusecase.ValidateRequest{Source: req.Source, Scenario: req.Scenario})
	if err != nil {
		return err
	}
	selection, err := p.selection(validation, req.Source.Name, errOut)
	if err != nil {
		return err
	}
	if p.dryRun {
		return printDryRun(out, validation, req.Source.Name, p.name, "", selection)
	}
	if selection != nil {
		req.Scenario = selection
	}
	made := req.ReportDirectory == ""
	if made {
		if req.ReportDirectory, err = os.MkdirTemp("", deps.Cfg.ReportDirectoryPattern()); err != nil {
			return asErrored(fmt.Errorf("report directory: %w", err))
		}
		defer func() { _ = os.RemoveAll(req.ReportDirectory) }()
	}
	printer := newRunPrinter(out, components.NewStyle(out, p.output.noColor), p.output.verbose, deps.Mask.Mask)
	scheduled := make(chan string, 1)
	req.Scheduled = func(id string) { scheduled <- id }
	type ran struct {
		result executionusecase.RunResult
		err    error
	}
	done := make(chan ran, 1)
	go func() {
		result, err := deps.Run.Execute(ctx, req)
		done <- ran{result: result, err: err}
	}()
	var id string
	select {
	case id = <-scheduled:
	case r := <-done:
		// Refused before it was scheduled.
		return r.err
	}
	e, items, followErr := followRun(ctx, localDriver{executions: deps.Executions, get: deps.Get, list: deps.List, one: deps.One, stop: deps.Cancel}, id, printer)
	r := <-done
	// A cancelled run ends with ctx's error: its final state says how it ended.
	if followErr != nil || (r.err != nil && !errors.Is(r.err, context.Canceled)) {
		return errors.Join(followErr, r.err)
	}
	report := "Report: " + req.ReportDirectory + "\n"
	if made {
		report = "No report was kept: add --report <directory> to keep one.\n"
	}
	if err := printer.final(e, items, report); err != nil {
		return err
	}
	return outcomeError(r.result.FinalState)
}

// An execution that ended is said by the result line it printed: its outcome sets the exit status and prints nothing
// more.
func reportedOutcome(c *cobra.Command, err error) error {
	if errors.Is(err, errScenariosFailed) || errors.Is(err, errRunCancelled) || errors.Is(err, errRunErrored) {
		c.SilenceErrors = true
	}
	return err
}

// The run's final state as its exit: nil when it passed.
func outcomeError(state model.ExecutionState) error {
	switch state {
	case model.ExecutionStateComplete:
		return nil
	case model.ExecutionStateStopped:
		return asCancelled(errRunCancelled)
	case model.ExecutionStateErrored:
		return asErrored(errRunErrored)
	default:
		return asFailure(errScenariosFailed)
	}
}
