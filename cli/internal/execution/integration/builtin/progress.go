package builtin

import (
	"context"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

// The core's extension.WatchProgress: each probe that keeps a wait waiting is logged, at debug, as a progress line
// of the step whose ctx it has.
func watchProgress(log *zap.Logger, waitingFor string) watch.Option {
	return watch.WithProgress(func(ctx context.Context, attempt int, pending string) {
		sentence := "Waiting for " + waitingFor + ": " + pending
		telemetry.LoggerWithTrace(ctx, log).Debug(sentence, zap.String(extension.ProgressKey, sentence), zap.Int(extension.AttemptKey, attempt))
	})
}
