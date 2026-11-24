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
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/service"
)

type godogSuiteRunner struct {
	logger      *zap.Logger
	initializer service.ScenarioInitializer
}

func newSuiteRunner(logger *zap.Logger, initializer service.ScenarioInitializer) suiteRunner {
	return &godogSuiteRunner{logger: logger.Named("executor"), initializer: initializer}
}

func (g *godogSuiteRunner) Run(ctx context.Context, s suite) (_ *report, err error) {
	run := newSuiteRun(s)
	for _, scenario := range run.stepless {
		run.recordStepless(scenario)
	}
	if run.expected == 0 {
		return run.report(), nil
	}

	// A suite cancelled while it waits still runs, so that godog records its scenarios skipped.
	if release, holdErr := s.Permits.holdForSuite(ctx); holdErr == nil {
		defer release()
	}

	dirs := &featureDirs{root: s.Root, made: map[string]string{}}
	defer func() { err = errors.Join(err, dirs.remove()) }()

	initializer := decorateInitializer(g.initializer,
		run.recording,
		withAdmissionCheckDecorator(ctx),
		s.Permits.scenarioPermitDecorator(),
		run.logging,
		withScenarioTimeoutDecorator(s.Timeout))
	godogSuite := godog.TestSuite{
		Name:                "sauron",
		ScenarioInitializer: func(sc *godog.ScenarioContext) { initializer(dirs.dir, sc) },
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: run.features,
			Tags:            s.Tags,
			Concurrency:     s.Concurrency,
			// godog reads ./features when it has nothing else; it never should.
			FS: emptyFS{},
		},
	}

	status := godogSuite.Run()
	telemetry.WithTrace(ctx, g.logger).Debug(
		"suite finished",
		zap.Int("scenarios", len(run.results)),
		zap.Int("godog.status", status),
	)

	if ran := len(run.results) - len(run.stepless); ran != run.expected {
		return nil, fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", ran, run.expected, status)
	}

	return run.report(), nil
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
