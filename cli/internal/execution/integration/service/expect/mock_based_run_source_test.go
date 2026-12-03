package expect

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

// Match may return a func(ref, name string) bool and Jobs a func() []Job, called on every
// call. Log writes the string it returns to w, or calls the func(io.Writer) error it
// returns.
type MockBasedRunSource struct {
	mock.Mock
}

func (m *MockBasedRunSource) Run(ctx context.Context, run int64) (Run, error) {
	args := m.Called(ctx, run)
	r, _ := args.Get(0).(Run)
	return r, args.Error(1)
}

func (m *MockBasedRunSource) Jobs(ctx context.Context, run int64, withStart bool) ([]Job, error) {
	args := m.Called(ctx, run, withStart)
	if f, ok := args.Get(0).(func() []Job); ok {
		return f(), args.Error(1)
	}
	jobs, _ := args.Get(0).([]Job)
	return jobs, args.Error(1)
}

func (m *MockBasedRunSource) Log(ctx context.Context, run int64, job Job, w io.Writer) error {
	args := m.Called(ctx, run, job, w)
	if f, ok := args.Get(0).(func(io.Writer) error); ok {
		return f(w)
	}
	if _, err := io.WriteString(w, args.String(0)); err != nil {
		return err
	}
	return args.Error(1)
}

func (m *MockBasedRunSource) Match(ref, name string) bool {
	args := m.Called(ref, name)
	if f, ok := args.Get(0).(func(string, string) bool); ok {
		return f(ref, name)
	}
	return args.Bool(0)
}

type MockBasedTriggerRunSource struct {
	MockBasedRunSource
}

func (m *MockBasedTriggerRunSource) Trigger(ctx context.Context, run int64, jobs []Job, variables []service.Variable) error {
	return m.Called(ctx, run, jobs, variables).Error(0)
}
