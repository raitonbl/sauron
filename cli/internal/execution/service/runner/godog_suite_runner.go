package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sync"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner/report"
)

type godogSuiteRunner struct {
	logger      *zap.Logger
	tracer      trace.Tracer
	initializer service.ScenarioInitializer
}

func newGodogSuiteRunner(logger *zap.Logger, tracer trace.Tracer, initializer service.ScenarioInitializer) suiteRunner {
	return &godogSuiteRunner{logger: logger.Named("runner"), tracer: tracer, initializer: initializer}
}

func (g *godogSuiteRunner) Run(ctx context.Context, s suite) (err error) {
	in, err := newGodogSuiteInput(s)
	if err != nil {
		return fmt.Errorf("runner: %w", err)
	}
	scenarios := &scenarioEventPublisher{featurePublisher: s.FeaturePublisher, sources: in.sources, runCtx: ctx}
	group := &groupEventPublisher{publish: s.Publish, group: s.Group, finishSteplessScenarios: func() {
		for _, scenario := range in.stepless {
			scenarios.finishStepless(scenario, s.Admission)
		}
	}}
	if in.scenariosWithSteps == 0 {
		group.complete()
		return nil
	}

	dirs := &featureWorkDirs{root: s.RunWorkDir, made: map[string]string{}}
	defer func() { err = errors.Join(err, dirs.remove()) }()

	activity := &engineActivityEventPublisher{publish: s.Publish, sources: in.sources}
	decorators := []scenarioDecorator{scenarios.finishedDecorator(), &slotDecorator{admission: s.Admission, slots: s.Slots}}
	if s.TelemetryFiles != nil {
		decorators = append(decorators, s.TelemetryFiles.closeDecorator())
	}
	decorators = append(decorators, &spanDecorator{tracer: g.tracer})
	if s.TelemetryFiles != nil {
		decorators = append(decorators, s.TelemetryFiles.openDecorator())
	}
	decorators = append(decorators, scenarios.startedDecorator(), &stepEventPublisher{publish: s.Publish, runCtx: ctx}, &timeoutDecorator{timeout: s.Timeout}, newScenarioIdentityDecorator(s.ExecutionID, s.ExecutionName, s.Features))
	initializer := g.decorateInitializer(g.initializer, decorators...)
	godogSuite := godog.TestSuite{
		Name:                 "sauron",
		TestSuiteInitializer: group.register,
		ScenarioInitializer:  func(sc *godog.ScenarioContext) { initializer(dirs.dir, activity.report, sc) },
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: in.features,
			Tags:            s.TagFilter,
			Concurrency:     s.Concurrency,
			// godog reads ./features when it has nothing else; it never should.
			FS: emptyFS{},
		},
	}

	status := godogSuite.Run()
	group.complete()
	ran := int(scenarios.finishedCount.Load())
	telemetry.LoggerWithTrace(ctx, g.logger).Debug(
		"suite finished",
		zap.Int("scenarios", ran+len(in.stepless)),
		zap.Int("godog.status", status),
	)

	if ran != in.scenariosWithSteps {
		return fmt.Errorf("runner: godog ran %d of %d scenarios (status %d)", ran, in.scenariosWithSteps, status)
	}
	return nil
}

// The first decorator is the outermost.
func (g *godogSuiteRunner) decorateInitializer(initializer service.ScenarioInitializer, decorators ...scenarioDecorator) service.ScenarioInitializer {
	hooks := scenarioHookRegistrar(func(_ *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		initializer(dir, report, sc)
	})
	for _, d := range slices.Backward(decorators) {
		hooks = d.decorate(hooks)
	}
	return func(dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		hooks(&scenarioHookState{}, dir, report, sc)
	}
}

type godogSuiteInput struct {
	features           []godog.Feature
	sources            featureSources
	scenariosWithSteps int
	// The scenarios without a step, which godog fails before any hook runs.
	stepless []model.SourcedPickle
}

// Hands godog only the suite's scenarios that have steps: godog calls the scenario initializer for a stepless one
// too, then runs none of its hooks, and it would run a scenario the selection left out.
func newGodogSuiteInput(s suite) (godogSuiteInput, error) {
	in := godogSuiteInput{sources: make(featureSources, len(s.Features))}
	for _, f := range s.Features {
		in.sources[f.Source.Path] = f.Source
		kept := map[int64]bool{}
		for _, pickle := range f.Pickles {
			if len(pickle.Steps) == 0 {
				in.stepless = append(in.stepless, model.SourcedPickle{Source: f.Source, Pickle: pickle})
				continue
			}
			kept[model.SourcedPickle{Pickle: pickle}.Line()] = true
			in.scenariosWithSteps++
		}
		if len(kept) == 0 {
			continue
		}
		contents, err := keepingOnly(f.Contents, kept)
		if err != nil {
			return godogSuiteInput{}, fmt.Errorf("%s: %w", f.Source.Path, err)
		}
		in.features = append(in.features, godog.Feature{Name: f.Source.Path, Contents: contents})
	}
	return in, nil
}

// By path, which is each pickle's Uri.
type featureSources map[string]model.FeatureSource

func (s featureSources) sourcedPickle(p *godog.Scenario) model.SourcedPickle {
	return model.SourcedPickle{Source: s[p.Uri], Pickle: p}
}

// Makes each feature file's folder under root on first use, from any of the suite's goroutines.
// The random suffix gives every suite, and every attempt at one, folders of its own.
type featureWorkDirs struct {
	root string
	mu   sync.Mutex
	made map[string]string
}

func (d *featureWorkDirs) dir(uri string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if dir, ok := d.made[uri]; ok {
		return dir, nil
	}
	dir, err := os.MkdirTemp(d.root, report.FeatureFileBaseName(uri)+"-*")
	if err != nil {
		return "", fmt.Errorf("%w: feature dir: %w", errSetup, err)
	}
	d.made[uri] = dir
	return dir, nil
}

func (d *featureWorkDirs) remove() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, dir := range d.made {
		if err := os.RemoveAll(dir); err != nil {
			errs = append(errs, fmt.Errorf("runner: remove feature dir: %w", err))
		}
	}
	return errors.Join(errs...)
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// Keeps the scenarios, and an outline's example rows, whose pickle is at a line of kept. Every other scenario is
// blanked from its first tag to the line before the next scenario or rule, and every other row is made a comment.
// Lines keep their numbers, which is how events find their scenario.
func keepingOnly(contents []byte, kept map[int64]bool) ([]byte, error) {
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(contents), func() string { return "" })
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	starts, scenarios := startLinesAndScenariosOf(doc)
	lines := bytes.Split(contents, []byte("\n"))
	for _, sc := range scenarios {
		rows := exampleRowsOf(sc)
		keptRows := slices.ContainsFunc(rows, func(row *messages.TableRow) bool { return kept[row.Location.Line] })
		switch {
		case len(rows) == 0 && kept[sc.Location.Line]:
		case keptRows:
			for _, row := range rows {
				if !kept[row.Location.Line] {
					lines[row.Location.Line-1] = []byte("#")
				}
			}
		default:
			blankScenario(lines, sc, starts)
		}
	}
	return bytes.Join(lines, []byte("\n")), nil
}

func exampleRowsOf(sc *messages.Scenario) []*messages.TableRow {
	var rows []*messages.TableRow
	for _, examples := range sc.Examples {
		rows = append(rows, examples.TableBody...)
	}
	return rows
}

// From its first tag to the line before the next scenario or rule.
func blankScenario(lines [][]byte, sc *messages.Scenario, starts []int64) {
	to := int64(len(lines))
	for _, start := range starts {
		if start > sc.Location.Line {
			to = min(to, start-1)
		}
	}
	for line := startLine(sc.Location, sc.Tags); line <= to; line++ {
		lines[line-1] = nil
	}
}

func startLinesAndScenariosOf(doc *messages.GherkinDocument) (starts []int64, scenarios []*messages.Scenario) {
	if doc.Feature == nil {
		return nil, nil
	}
	add := func(sc *messages.Scenario) {
		if sc == nil {
			return
		}
		starts = append(starts, startLine(sc.Location, sc.Tags))
		scenarios = append(scenarios, sc)
	}
	for _, child := range doc.Feature.Children {
		add(child.Scenario)
		if child.Rule == nil {
			continue
		}
		starts = append(starts, startLine(child.Rule.Location, child.Rule.Tags))
		for _, rc := range child.Rule.Children {
			add(rc.Scenario)
		}
	}
	return starts, scenarios
}

func startLine(keyword *messages.Location, tags []*messages.Tag) int64 {
	line := keyword.Line
	for _, tag := range tags {
		line = min(line, tag.Location.Line)
	}
	return line
}
