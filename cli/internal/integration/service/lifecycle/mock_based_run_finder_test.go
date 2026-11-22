package lifecycle

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// MockBasedRunFinder is a testify mock of a RunFinder with int64 IDs, searching by
// step.GitRef. A return value may be a function of the arguments.
type MockBasedRunFinder struct {
	mock.Mock
}

func (m *MockBasedRunFinder) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedRunFinder) Search(ref step.GitRef) step.GitRef {
	ret := m.Called(ref).Get(0)
	if f, ok := ret.(func(step.GitRef) step.GitRef); ok {
		return f(ref)
	}
	t, _ := ret.(step.GitRef)
	return t
}

func (m *MockBasedRunFinder) Find(ctx context.Context, t step.GitRef) ([]RunCandidate[int64], error) {
	args := m.Called(ctx, t)
	if f, ok := args.Get(0).(func(context.Context, step.GitRef) []RunCandidate[int64]); ok {
		return f(ctx, t), args.Error(1)
	}
	runs, _ := args.Get(0).([]RunCandidate[int64])
	return runs, args.Error(1)
}

func (m *MockBasedRunFinder) Record(id int64) {
	m.Called(id)
}
