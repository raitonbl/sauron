package cmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/dig"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

// Bounds a graph's stop: a task that never ends fails the command instead of hanging it.
const stopTimeout = 15 * time.Second

// Builds the command's graph on the base graph, starts it, calls fn, then stops it even when fn fails, so every stop
// hook runs. A constructor that fails is reported by its own error, without the graph's trace; the error returned is
// masked with the graph's mask.
func execute[T any](ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, T) error, graph fx.Option, opts ...app.Option) error {
	var mask *config.SecretMask
	err := invoke(ctx, fx.Options(fx.Populate(&mask), app.NewFxOption(build, cfg, opts...), graph), fn)
	if mask == nil {
		// An option failed, so no constructor ran: the configuration's secrets are all a mask holds yet.
		mask = config.NewSecretMask(cfg)
	}
	return mask.MaskError(err)
}

// For an error raised before the command's graph exists (opening the source): the configuration's secrets are all
// a mask holds yet.
func maskBeforeGraph(cfg config.Configuration, err error) error {
	return config.NewSecretMask(cfg).MaskError(err)
}

func invoke[T any](ctx context.Context, graph fx.Option, fn func(context.Context, T) error) error {
	var (
		t      T
		tracer trace.Tracer
	)
	fxApp := fx.New(graph, fx.Populate(&t, &tracer))
	if err := fxApp.Err(); err != nil {
		return fmt.Errorf("%w", dig.RootCause(err))
	}
	if err := fxApp.Start(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	spanCtx, span := startCommandSpan(ctx, tracer)
	err := fn(spanCtx, t)
	telemetry.End(span, err)
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if stopErr := fxApp.Stop(stopCtx); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
