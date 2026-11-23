package mock

import (
	"context"
	"regexp"

	"github.com/stretchr/testify/mock"
)

// MockBasedFiles is the testify mock of service.Files.
type MockBasedFiles struct {
	mock.Mock
}

func (m *MockBasedFiles) FileShouldContain(ctx context.Context, file, text string) error {
	return m.Called(ctx, file, text).Error(0)
}

func (m *MockBasedFiles) FileShouldNotContain(ctx context.Context, file, text string) error {
	return m.Called(ctx, file, text).Error(0)
}

func (m *MockBasedFiles) FileShouldMatch(ctx context.Context, file string, re *regexp.Regexp) error {
	return m.Called(ctx, file, re).Error(0)
}

func (m *MockBasedFiles) FileShouldNotMatch(ctx context.Context, file string, re *regexp.Regexp) error {
	return m.Called(ctx, file, re).Error(0)
}
