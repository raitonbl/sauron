package service

import (
	"context"
	"time"

	"github.com/raitonbl/sauron/cli/pkg/event"

	"github.com/raitonbl/sauron/cli/internal/execution/model"

	"github.com/cucumber/godog"
)

// Runs a plan: the ungrouped scenarios in parallel, each group's one at a time in the order
// written, never more than the run's limit at once. What ran is told on the plan's Events.
// A plan that cannot be loaded from its project fails with a *PlanLoadError.
type Runner interface {
	Run(ctx context.Context, plan RunPlan) error
}

// Lists the started plugins, in alias order: nothing before they start or after they stop.
type PluginService interface {
	List() []model.Plugin
}

// Parse returns the feature together with a group error, so a caller can still check its steps; any other error comes alone.
type FeatureParser interface {
	Parse(ctx context.Context, src model.FeatureSource) (model.FeatureFile, error)
}

type DiscoveryService interface {
	// The *.feature files in src.Root and in its folders one level down, hidden, linked and unreadable folders aside,
	// sorted by Name, each with Project = src.Name, Root = src.Root, Dir = its folder ("" at the root) and Path =
	// src.Path joined with Dir and the file's name. Every read goes through src.Root, so a symbolic link out is never followed.
	Discover(ctx context.Context, src *ProjectSource) ([]model.FeatureSource, error)
}

// uri is a scenario's Uri. Whoever runs the suite makes the folder on first use, from any of the suite's goroutines,
// and removes it; each scenario's folder is made inside it.
type FeatureWorkDirFunc func(uri string) (string, error)

// Called while or after a step changed the scenario's engine activity, with all that is known so far, from a goroutine
// other than the step's while it runs. p is the scenario godog handed the Before hooks.
type ActivityReporter func(p *godog.Scenario, activity model.EngineActivity)

// Its hooks find the scenario's ScenarioIdentity on their ctx.
type ScenarioInitializer func(dir FeatureWorkDirFunc, report ActivityReporter, sc *godog.ScenarioContext)

type APIEventEncoder func(model.ExecutionChange) model.APIEvent

// Reads an execution's events until the channel closes.
type Observer func(events <-chan event.Envelope[model.Event])

type ExecutionSpec struct {
	Name string
	// Where the project comes from, as shown and reported: a folder, a feature file or a Git URI (Project.Location()).
	Path string
	// Names are unique among the project's kept executions, and its executions are scheduled under its lock.
	// "" for a feature file run on its own.
	Project string
	// Recorded with the parameter values; "" for a local project.
	Commit string
	// The branch, tag or commit a Git project was read at; "" for a local project.
	Ref string
	// As given to ParseSelection; none runs every scenario.
	Scenarios []string
	// The feature files Scenarios runs a scenario of, and every scenario of those files, selected or not, each
	// outline row counted; 0 when the caller did not count them.
	NumberOfFeatures, NumberOfSelectedScenarios int
	// Called under the project's lock once the execution's folder dir exists ("" without a store), for the tree the
	// run reads. The execution closes the source when its run ends. Its error refuses the Schedule.
	Open func(ctx context.Context, dir string) (*ProjectSource, error)
	// "" has Schedule make a new temporary folder, which Remove deletes with the execution.
	ReportDirectory string
	Parameters      map[string]string
	// By preset name, the values of the scenarios tagged with it; Parameters are the others'.
	PresetParameters map[string]map[string]string
	// The execution's date, which its presets were filled with and every step's .Date reads; zero takes Schedule's.
	Date               time.Time
	MaximumConcurrency int
	Tags               []string
	Description        string
	// Attached to the execution's bus before it starts.
	Observers []Observer
}

type ExecutionService interface {
	Schedule(ctx context.Context, spec ExecutionSpec) (model.ExecutionSnapshot, error)
	// Lists what a Schedule of name in project would clash with, reserving nothing.
	Conflicts(project, name string) ([]error, error)
	Cancel(id string) (model.ExecutionSnapshot, error)
	Drain(id string) error
	// Deletes the report folder Schedule made before it forgets the execution.
	Remove(id string) error
	Get(id string) (model.ExecutionSnapshot, error)
	List() (all []model.ExecutionSnapshot, eventID string)
	// Calls read with the execution's snapshot and state, both valid only during the call. read runs under the
	// execution's read lock, so it must not call the ExecutionService.
	View(id string, read func(model.ExecutionSnapshot, *model.RunState)) error
	// Returns the final snapshot and the run's error once the execution has finished.
	Wait(ctx context.Context, id string) (model.ExecutionSnapshot, error)
	Stop(ctx context.Context) error
	Subscribe(from string, accept func(model.APIEvent) bool) *event.Subscription[model.APIEvent]
	// Under project's lock, once none of its executions is unfinished (ErrProjectRunning otherwise, nothing removed):
	// removes every kept execution of project, each publishing its ExecutionDeleted, then the project's folder of
	// executions, then runs then. No Schedule of project registers until then returns. then must never call back
	// into the ExecutionService (same lock). ErrShuttingDown once Stop began.
	RemoveProject(project string, then func() error) error
}

// Implemented by project's service. Checkout runs under the project's lock (ExecutionSpec.Open), so no method
// calls the ExecutionService: that would deadlock.
type ProjectResolver interface {
	// Opens name, a project of home, to read before an execution. A Git project's clone must be at commit
	// (ErrCommitChanged otherwise); commit "" reads it at its current HEAD, which Commit then reports.
	Open(ctx context.Context, name, commit string) (*ProjectSource, error)
	// Opens name to run. A Git project gets a worktree at commit in <dir>/worktree, which outlives Close and is
	// deleted with dir; a local project's folder is read in place, with no copy, and dir is unused.
	Checkout(ctx context.Context, name, commit, dir string) (*ProjectSource, error)
	// Sets name's shared values, all or none: a Git project's in its marker, over its repository's values file; a
	// local project's in its values file, edited in place and created as values.yaml when absent.
	SaveValues(ctx context.Context, name string, changes []ValueChange) error
	// Edits name's preset file in place, a Git project's in its clone, never committed; one absent is created as
	// <preset>.preset.yaml.
	SavePreset(ctx context.Context, name, preset string, changes []ValueChange) error
	// ErrPresetNotFound when from has no file, ErrPresetExists when to has one; the extension is kept.
	RenamePreset(ctx context.Context, name, from, to string) error
	// ErrPresetNotFound when preset has no file.
	RemovePreset(ctx context.Context, name, preset string) error
}

// One shared value: Value sets it, nil removes it. Type is its parameter's (config.TypeString, …), so that a file
// holds it as a number or a boolean where the type says so.
type ValueChange struct {
	Name, Type string
	Value      *string
}

type RunPlan struct {
	ID   string
	Name string
	Path string
	// What the run reads; the runner never closes it. nil reads Path as it is: a feature file or a folder of them.
	Source *ProjectSource
	// The scenarios to run, nil for every one.
	Selection model.Selection
	// An absent ReportDirectory is created and a non-empty one refuses the run; "" writes no report.
	ReportDirectory string
	// The bus the run publishes on; the runner closes it once it has published its end.
	Events *event.Bus[model.Event]
	// Closing Drain admits no further scenario and lets the running ones finish; nil never drains.
	Drain <-chan struct{}
	// With MaximumConcurrency, configures the graph that runs the plan; the Runner reads both from its configuration.
	Parameters         map[string]string
	PresetParameters   map[string]map[string]string
	Date               time.Time
	MaximumConcurrency int
}
