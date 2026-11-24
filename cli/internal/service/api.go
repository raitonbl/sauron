// Package service is the service layer the use cases call: the Parser, the DiscoveryService and the ExecutionService.
package service

import (
	"context"
	"errors"
)

var ErrNotImplemented = errors.New("executor: step not implemented")

// ExecutionService runs a plan: every scenario in parallel with the others, up to the
// pool's size, except that a feature file tagged @serial runs its scenarios one after
// another; results keep the order written.
type ExecutionService interface {
	Run(ctx context.Context, plan ExecutionPlan) (*ExecutionResult, error)
}

type DiscoveryService interface {
	Discover(ctx context.Context, path string) ([]Source, error)
}
