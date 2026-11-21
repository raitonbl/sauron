package workflow

import (
	"context"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/stretchr/testify/mock"
)

// MockBasedRepository is the testify mock of Repository.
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

func (m *MockBasedRepository) NewBranchMatching(ctx context.Context, pattern string, base string) (context.Context, error) {
	args := m.Called(ctx, pattern, base)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) FileIsStagedWith(ctx context.Context, path string, content *godog.DocString) (context.Context, error) {
	args := m.Called(ctx, path, content)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) NpmPackageVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	args := m.Called(ctx, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) NpmPackageVersionInIsStagedAs(ctx context.Context, path string, version string) (context.Context, error) {
	args := m.Called(ctx, path, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) MavenProjectVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	args := m.Called(ctx, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) MavenProjectVersionInIsStagedAs(ctx context.Context, path string, version string) (context.Context, error) {
	args := m.Called(ctx, path, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) GoVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	args := m.Called(ctx, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) GoVersionInIsStagedAs(ctx context.Context, path string, version string) (context.Context, error) {
	args := m.Called(ctx, path, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) GoToolchainIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	args := m.Called(ctx, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) GoToolchainInIsStagedAs(ctx context.Context, path string, version string) (context.Context, error) {
	args := m.Called(ctx, path, version)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) CommitIsPushed(ctx context.Context, params *godog.Table) (context.Context, error) {
	args := m.Called(ctx, params)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedRepository) MergeRequestIsOpenedInto(ctx context.Context, into string, params *godog.Table) (context.Context, error) {
	args := m.Called(ctx, into, params)
	return nextContext(args, ctx), args.Error(1)
}

// MockBasedRepositoryFactory is the testify mock of RepositoryFactory.
type MockBasedRepositoryFactory struct {
	mock.Mock
}

func (m *MockBasedRepositoryFactory) New(state plugin.State) (Repository, error) {
	args := m.Called(state)
	r, _ := args.Get(0).(Repository)
	return r, args.Error(1)
}
