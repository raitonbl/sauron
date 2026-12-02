// Package project holds the projects a run reads: the local folders and the Git clones of <home>/projects.
package project

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/project/service"
	"github.com/raitonbl/sauron/cli/internal/project/usecase"
)

type Option func(*options)

type options struct {
	vanishedCleanup bool
}

// The server's: at start, the executions of a project whose folder vanished are deleted.
func WithVanishedCleanup() Option {
	return func(o *options) { o.vanishedCleanup = true }
}

func NewFxOption(opts ...Option) fx.Option {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Options(service.NewFxOption(), usecase.NewFxOption())
	if o.vanishedCleanup {
		return fx.Options(graph, service.NewVanishedCleanupFxOption())
	}
	return graph
}
