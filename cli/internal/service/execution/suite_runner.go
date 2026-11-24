package execution

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/service"
)

type godogSuiteRunner struct {
	logger      *zap.Logger
	tracer      trace.Tracer
	initializer service.ScenarioInitializer
}

func newSuiteRunner(logger *zap.Logger, tracer trace.Tracer, initializer service.ScenarioInitializer) suiteRunner {
	return &godogSuiteRunner{logger: logger.Named("executor"), tracer: tracer, initializer: initializer}
}

func (g *godogSuiteRunner) Run(ctx context.Context, s suite) (err error) {
	in := newGodogSuiteInput(s)
	tracker := &scenarioEventTracker{monitor: s.Monitor, sources: in.sources}
	for _, scenario := range in.stepless {
		tracker.trackStepless(scenario)
	}
	if in.expected == 0 {
		return nil
	}

	// A suite not admitted while it waits still runs, so that godog records its scenarios skipped.
	if release, holdErr := s.Permits.holdForSuite(s.Admission); holdErr == nil {
		defer release()
	}

	dirs := &featureDirs{root: s.Root, made: map[string]string{}}
	defer func() { err = errors.Join(err, dirs.remove()) }()

	initializer := decorateInitializer(g.initializer,
		tracker.withFinishedEventDecorator,
		withAdmissionCheckDecorator(s.Admission),
		s.Permits.scenarioPermitDecorator(tracker.withWaitEventDecorator),
		withScenarioSpansDecorator(g.tracer),
		tracker.withStartAndStepEventsDecorator,
		withScenarioTimeoutDecorator(s.Timeout))
	godogSuite := godog.TestSuite{
		Name:                "sauron",
		ScenarioInitializer: func(sc *godog.ScenarioContext) { initializer(dirs.dir, sc) },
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
	ran := int(tracker.finished.Load())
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

// godogSuiteInput is what godog reads of a suite, and what it leaves to the suite runner.
type godogSuiteInput struct {
	features []godog.Feature
	sources  scenarioSources
	// expected counts the scenarios godog runs: those with at least one step.
	expected int
	// stepless are the scenarios without a step, which godog fails before any hook runs.
	stepless []service.Scenario
}

func newGodogSuiteInput(s suite) godogSuiteInput {
	in := godogSuiteInput{sources: make(scenarioSources, len(s.Features))}
	for _, f := range s.Features {
		in.sources[f.Source.Path] = f.Source
		if len(f.Pickles) > 0 {
			in.features = append(in.features, godog.Feature{Name: f.Source.Path, Contents: f.Contents})
		}
		for _, pickle := range f.Pickles {
			if len(pickle.Steps) == 0 {
				in.stepless = append(in.stepless, service.Scenario{Source: f.Source, Pickle: pickle})
				continue
			}
			in.expected++
		}
	}
	return in
}

// scenarioSources are a suite's feature files by path, which is each pickle's Uri.
type scenarioSources map[string]service.Source

func (s scenarioSources) scenario(p *godog.Scenario) service.Scenario {
	return service.Scenario{Source: s[p.Uri], Pickle: p}
}

// featureDirs makes each feature file's folder in root the first time one of its
// scenarios asks, from any of the suite's goroutines. The random suffix keeps every suite,
// and every attempt at one, in folders of its own.
type featureDirs struct {
	root string
	mu   sync.Mutex
	made map[string]string
}

func (d *featureDirs) dir(uri string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if dir, ok := d.made[uri]; ok {
		return dir, nil
	}
	dir, err := os.MkdirTemp(d.root, featureName(uri)+"-*")
	if err != nil {
		return "", fmt.Errorf("%w: feature dir: %w", errSetup, err)
	}
	d.made[uri] = dir
	return dir, nil
}

// remove deletes every folder made, with what is left in it.
func (d *featureDirs) remove() error {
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

func featureName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
