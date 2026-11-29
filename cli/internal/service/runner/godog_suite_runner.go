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
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/runner/report"
)

type godogSuiteRunner struct {
	logger      *zap.Logger
	tracer      trace.Tracer
	initializer service.ScenarioInitializer
}

func newGodogSuiteRunner(logger *zap.Logger, tracer trace.Tracer, initializer service.ScenarioInitializer) suiteRunner {
	return &godogSuiteRunner{logger: logger.Named("executor"), tracer: tracer, initializer: initializer}
}

func (g *godogSuiteRunner) Run(ctx context.Context, s suite) (err error) {
	in, err := newGodogSuiteInput(s)
	if err != nil {
		return fmt.Errorf("executor: %w", err)
	}
	scenarios := &scenarioEventPublisher{features: s.FeaturePublisher, sources: in.sources, runCtx: ctx}
	group := &groupEventPublisher{publish: s.Publish, group: s.Group, stepless: func() {
		for _, scenario := range in.stepless {
			scenarios.stepless(scenario, s.Admission)
		}
	}}
	if in.expected == 0 {
		group.complete()
		return nil
	}

	dirs := &featureWorkDirs{root: s.Root, made: map[string]string{}}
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
	decorators = append(decorators, scenarios.startedDecorator(), &stepEventPublisher{publish: s.Publish, runCtx: ctx}, &timeoutDecorator{timeout: s.Timeout})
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
			Tags:            s.Tags,
			Concurrency:     s.Concurrency,
			// godog reads ./features when it has nothing else; it never should.
			FS: emptyFS{},
		},
	}

	status := godogSuite.Run()
	group.complete()
	ran := int(scenarios.finished.Load())
	telemetry.WithTrace(ctx, g.logger).Debug(
		"suite finished",
		zap.Int("scenarios", ran+len(in.stepless)),
		zap.Int("godog.status", status),
	)

	if ran != in.expected {
		return fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", ran, in.expected, status)
	}
	return nil
}

// decorateInitializer applies decorators around initializer, the first outermost.
func (g *godogSuiteRunner) decorateInitializer(initializer service.ScenarioInitializer, decorators ...scenarioDecorator) service.ScenarioInitializer {
	hooks := scenarioHooks(func(_ *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		initializer(dir, report, sc)
	})
	for _, d := range slices.Backward(decorators) {
		hooks = d.decorate(hooks)
	}
	return func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		hooks(&scenarioHookState{}, dir, report, sc)
	}
}

// godogSuiteInput is what godog reads of a suite, and what it leaves to the suite runner.
type godogSuiteInput struct {
	features []godog.Feature
	sources  featureSources
	// expected counts the scenarios godog runs: those with at least one step.
	expected int
	// stepless are the scenarios without a step, which godog fails before any hook runs.
	stepless []service.Scenario
}

// newGodogSuiteInput hands godog only the scenarios that have steps: godog calls the
// scenario initializer for a stepless one too, then runs none of its hooks.
func newGodogSuiteInput(s suite) (godogSuiteInput, error) {
	in := godogSuiteInput{sources: make(featureSources, len(s.Features))}
	for _, f := range s.Features {
		in.sources[f.Source.Path] = f.Source
		withSteps := 0
		for _, pickle := range f.Pickles {
			if len(pickle.Steps) == 0 {
				in.stepless = append(in.stepless, service.Scenario{Source: f.Source, Pickle: pickle})
				continue
			}
			withSteps++
		}
		in.expected += withSteps
		if withSteps == 0 {
			continue
		}
		contents, err := withoutStepless(f.Contents)
		if err != nil {
			return godogSuiteInput{}, fmt.Errorf("%s: %w", f.Source.Path, err)
		}
		in.features = append(in.features, godog.Feature{Name: f.Source.Path, Contents: contents})
	}
	return in, nil
}

// withoutStepless blanks every line of each scenario without a step of its own, from its
// first tag to the line before the next scenario or rule. Lines keep their numbers, which
// is how events find their scenario.
func withoutStepless(contents []byte) ([]byte, error) {
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(contents), func() string { return "" })
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	starts, stepless := outlineOf(doc)
	if len(stepless) == 0 {
		return contents, nil
	}
	lines := bytes.Split(contents, []byte("\n"))
	for _, sc := range stepless {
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
	return bytes.Join(lines, []byte("\n")), nil
}

// outlineOf lists the first line of every scenario and rule of doc, and its scenarios
// without a step.
func outlineOf(doc *messages.GherkinDocument) (starts []int64, stepless []*messages.Scenario) {
	if doc.Feature == nil {
		return nil, nil
	}
	add := func(sc *messages.Scenario) {
		if sc == nil {
			return
		}
		starts = append(starts, startLine(sc.Location, sc.Tags))
		if len(sc.Steps) == 0 {
			stepless = append(stepless, sc)
		}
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
	return starts, stepless
}

// startLine is the line of an element's first tag, or of its keyword when it has none.
func startLine(keyword *messages.Location, tags []*messages.Tag) int64 {
	line := keyword.Line
	for _, tag := range tags {
		line = min(line, tag.Location.Line)
	}
	return line
}

// featureSources are a suite's feature files by path, which is each pickle's Uri.
type featureSources map[string]service.Source

func (s featureSources) scenario(p *godog.Scenario) service.Scenario {
	return service.Scenario{Source: s[p.Uri], Pickle: p}
}

// featureWorkDirs makes each feature file's folder in root the first time one of its
// scenarios asks, from any of the suite's goroutines. The random suffix keeps every suite,
// and every attempt at one, in folders of its own.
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
	dir, err := os.MkdirTemp(d.root, report.FeatureName(uri)+"-*")
	if err != nil {
		return "", fmt.Errorf("%w: feature dir: %w", errSetup, err)
	}
	d.made[uri] = dir
	return dir, nil
}

// remove deletes every folder made, with what is left in it.
func (d *featureWorkDirs) remove() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	for _, dir := range d.made {
		if err := os.RemoveAll(dir); err != nil {
			errs = append(errs, fmt.Errorf("executor: remove feature dir: %w", err))
		}
	}
	return errors.Join(errs...)
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
