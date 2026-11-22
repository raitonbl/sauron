package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// MockBasedRepository is the testify mock of provider.Repository.
type MockBasedRepository struct {
	mock.Mock
}

func (m *MockBasedRepository) Project(ctx context.Context, project string) (context.Context, error) {
	args := m.Called(ctx, project)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error) {
	args := m.Called(ctx, id)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) Branch(ctx context.Context, branch string) (context.Context, error) {
	args := m.Called(ctx, branch)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) NewBranch(ctx context.Context, name string, base string) (context.Context, error) {
	args := m.Called(ctx, name, base)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error) {
	args := m.Called(ctx, glob, base)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error) {
	args := m.Called(ctx, path, content)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) VersionIsStaged(ctx context.Context, eco provider.Ecosystem, path string, version string) (context.Context, error) {
	args := m.Called(ctx, eco, path, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) CommitIsPushed(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error) {
	args := m.Called(ctx, into)
	return nextContext(args, ctx), args.Error(1)
}
