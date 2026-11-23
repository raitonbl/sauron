package mock

import (
	"context"
	"regexp"

	"github.com/stretchr/testify/mock"
)

// MockBasedRuns is the testify mock of service.Runs.
type MockBasedRuns struct {
	mock.Mock
}

func (m *MockBasedRuns) FileIsRun(ctx context.Context, file string, args []string) (context.Context, error) {
	called := m.Called(ctx, file, args)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedRuns) JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error) {
	called := m.Called(ctx, jar, args)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedRuns) ExitCodeShouldBe(ctx context.Context, code int) error {
	return m.Called(ctx, code).Error(0)
}

func (m *MockBasedRuns) OutputShouldContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedRuns) OutputShouldNotContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedRuns) OutputShouldMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedRuns) OutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedRuns) ErrorOutputShouldContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedRuns) ErrorOutputShouldNotContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedRuns) ErrorOutputShouldMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedRuns) ErrorOutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}
