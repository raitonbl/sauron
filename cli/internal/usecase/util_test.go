package usecase

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/service"
	"github.com/delfimarime/sauron/cli/internal/service/discovery"
	"github.com/delfimarime/sauron/cli/internal/service/execution"
)

var errBoom = errors.New("boom")

// baseGraph is what the application gives every use case: cfg and its mask, a silent logger, a no-op
// tracer provider and its tracer, no relay, an HTTP client and a pool. extra adds what one use case needs on top.
func baseGraph(cfg config.Configuration, extra ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.Supply(cfg, config.NewSecretMask(cfg), zap.NewNop(), &http.Client{}),
		fx.Provide(func() telemetry.Relay { return nil }, func(lc fx.Lifecycle) pond.Pool {
			p := pond.NewPool(2)
			lc.Append(fx.StopHook(p.StopAndWait))
			return p
		}),
		fx.Options(extra...),
	)
}

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// newParser is the discovery package's parser, built by its own options.
func newParser(t *testing.T) service.FeatureParser {
	t.Helper()
	var parser service.FeatureParser
	fxtest.New(t, baseGraph(config.Configuration{}), discovery.NewFxOptions(), fx.Populate(&parser))
	return parser
}

// runServices and validateServices are the service layer the commands wire beside each use case.
func runServices() fx.Option {
	return fx.Options(discovery.NewFxOptions(), execution.NewFxOptions())
}

func validateServices() fx.Option {
	return discovery.NewFxOptions()
}
