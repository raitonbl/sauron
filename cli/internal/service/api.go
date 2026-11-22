// Package service is the service layer the use cases call. It has three parts:
//
//   - the Parser, the thin Gherkin layer: it parses feature files and compiles each
//     scenario (Scenario Outline rows included) into gherkin's pickles;
//   - the DiscoveryService: it resolves the path a user gives, a feature file or a book
//     (a directory of feature files), into its feature files;
//   - the ExecutionService: it parses every feature file before anything runs, and
//     hands each one to its executor, on cucumber/godog, as a batch of its own. The
//     batches run in parallel on the application's pool; the scenarios of a batch run
//     one after another.
//
// Only what the commands and use cases need is exported: the two services, their plans
// and results, and the Parser with the feature types.
package service

import (
	"context"
	"errors"
)

// ErrNotImplemented is the error of a step that no sentence of the vocabulary matches
// yet. Until the vocabulary exists every step is one.
var ErrNotImplemented = errors.New("executor: step not implemented")

// ExecutionService runs a plan: every feature file in parallel with the others, up to
// the pool's size, and the scenarios of each one after another.
type ExecutionService interface {
	Run(ctx context.Context, plan ExecutionPlan) (*ExecutionResult, error)
}

// DiscoveryService resolves the path a user gives into its feature files: the file
// itself (<feature>.feature), or the feature files directly inside a book
// (<book>/<feature>.feature), one Source each. The ExecutionService runs what it
// finds; a use case that only reads the feature files, such as validate, calls it too.
type DiscoveryService interface {
	Discover(ctx context.Context, path string) ([]Source, error)
}
