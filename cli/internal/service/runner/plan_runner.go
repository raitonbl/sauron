// Package runner runs a run's feature files on godog.
package runner

import (
	"context"
	"errors"
	"fmt"

	"github.com/alitto/pond/v2"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type planRunner struct {
	parser     service.FeatureParser
	discovery  service.DiscoveryService
	runner     suiteRunner
	plugins    service.PluginService
	build      config.BuildInfo
	cfg        config.Configuration
	mask       *config.SecretMask
	traceFiles traceFileRouter
	// scenarioPondPool is the pool every execution's scenarios draw their slots from; suitePondPool runs their suites.
	scenarioPondPool pond.Pool
	suitePondPool    pond.Pool
	// submit runs a run's long-lived tasks on the app pool.
	submit func(task func()) error
}

func newPlanRunner(in struct {
	fx.In
	Parser           service.FeatureParser
	Discovery        service.DiscoveryService
	Plugins          service.PluginService
	Logger           *zap.Logger
	Tracer           trace.Tracer
	Initializer      service.ScenarioInitializer
	Build            config.BuildInfo
	Cfg              config.Configuration
	Mask             *config.SecretMask
	Router           *telemetry.TraceFileRouter
	ScenarioPondPool pond.Pool `name:"scenarioPondPool"`
	SuitePondPool    pond.Pool `name:"suitePondPool"`
	AppPondPool      pond.Pool `name:"appPondPool"`
}) service.Runner {
	return &planRunner{
		parser: in.Parser, discovery: in.Discovery, runner: newGodogSuiteRunner(in.Logger, in.Tracer, in.Initializer),
		plugins: in.Plugins, build: in.Build, cfg: in.Cfg, mask: in.Mask, traceFiles: in.Router, scenarioPondPool: in.ScenarioPondPool, suitePondPool: in.SuitePondPool, submit: in.AppPondPool.Go,
	}
}

func (s *planRunner) Run(ctx context.Context, plan service.RunPlan) (err error) {
	suites, err := s.parse(ctx, plan.Path)
	if err != nil {
		return err
	}
	// The plugins are read on each run: they are listed only once they have started.
	r, err := newRun(suites, plan, s.plugins.List(), s.runner, s.build, s.cfg, s.mask, s.traceFiles, s.scenarioPondPool, s.suitePondPool, s.submit)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, r.close()) }()
	return r.start(ctx)
}

// parse reads every feature file, and plans the suites, before anything runs. A file that
// cannot be read fails the run before a group error does.
func (s *planRunner) parse(ctx context.Context, path string) (suitePlan, error) {
	sources, err := s.discovery.Discover(ctx, path)
	if err != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", err)
	}
	features := make([]service.FeatureFile, 0, len(sources))
	var groupErr error
	for _, src := range sources {
		feature, err := s.parser.Parse(ctx, src)
		switch {
		case err == nil:
		case len(feature.Pickles) == 0:
			return suitePlan{}, fmt.Errorf("execution: %w", err)
		case groupErr == nil:
			groupErr = s.firstOf(err)
		}
		features = append(features, feature)
	}
	if groupErr != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", groupErr)
	}
	return s.planSuites(features), nil
}

// firstOf gives the first error err joins: a run reports one group error, validate them all.
func (s *planRunner) firstOf(err error) error {
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return joined.Unwrap()[0]
	}
	return err
}
