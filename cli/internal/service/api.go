// Package service is the service layer the use cases call: the Parser, the DiscoveryService and the ExecutionService.
package service

import (
	"context"
	"errors"
)

var ErrNotImplemented = errors.New("executor: step not implemented")

// ExecutionService runs a plan: the ungrouped scenarios in parallel, each group's one at a
// time in the order written, and never more than the run's limit at once; results keep
// the order written.
type ExecutionService interface {
	Run(ctx context.Context, plan ExecutionPlan) (*ExecutionResult, error)
}

type DiscoveryService interface {
	Discover(ctx context.Context, path string) ([]Source, error)
}
