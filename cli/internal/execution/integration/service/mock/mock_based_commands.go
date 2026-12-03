package mock

import (
	"context"
	"regexp"

	"github.com/stretchr/testify/mock"
)

type MockBasedCommands struct {
	mock.Mock
}

func (m *MockBasedCommands) FileIsRun(ctx context.Context, file string, args []string) (context.Context, error) {
	called := m.Called(ctx, file, args)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedCommands) JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error) {
	called := m.Called(ctx, jar, args)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedCommands) ExitCodeShouldBe(ctx context.Context, code int) error {
	return m.Called(ctx, code).Error(0)
}

func (m *MockBasedCommands) OutputShouldContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedCommands) OutputShouldNotContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedCommands) OutputShouldMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedCommands) OutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedCommands) ErrorOutputShouldContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedCommands) ErrorOutputShouldNotContain(ctx context.Context, text string) error {
	return m.Called(ctx, text).Error(0)
}

func (m *MockBasedCommands) ErrorOutputShouldMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}

func (m *MockBasedCommands) ErrorOutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error {
	return m.Called(ctx, re).Error(0)
}
