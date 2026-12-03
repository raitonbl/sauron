package expect

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/mock"
)

const testRun int64 = 901

var (
	errBoom         = errors.New("boom")
	errNoProject    = errors.New("acme: no project")
	errNoEquivalent = errors.New("status has no equivalent")
	errOwned        = errors.New("acme: status has no equivalent")
)

// A fake clock and a ctx that ends after a minute: watches finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

// Returns a func that answers each call with the next value, then the last one again.
func sequence[T any](vals ...T) func() T {
	n := 0
	return func() T {
		v := vals[min(n, len(vals)-1)]
		n++
		return v
	}
}

// A matrix member is named "name: [values]".
func matchesJobOrMember(ref, name string) bool {
	return name == ref || strings.HasPrefix(name, ref+": [")
}

func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func newSource(t *testing.T) *MockBasedRunSource {
	src := &MockBasedRunSource{}
	src.Test(t)
	t.Cleanup(func() { src.AssertExpectations(t) })
	src.On("Match", mock.Anything, mock.Anything).Return(matchesJobOrMember).Maybe()
	return src
}

func newLocator(t *testing.T) *MockBasedRunLocator {
	l := &MockBasedRunLocator{}
	l.Test(t)
	t.Cleanup(func() { l.AssertExpectations(t) })
	l.On("RequireRun").Return(nil).Maybe()
	l.On("CurrentRun", mock.Anything).Return(testRun, nil).Maybe()
	return l
}

func newLocatorWithoutProject(t *testing.T) *MockBasedRunLocator {
	l := &MockBasedRunLocator{}
	l.Test(t)
	t.Cleanup(func() { l.AssertExpectations(t) })
	l.On("RequireRun").Return(errNoProject)
	return l
}

func newFolder(dir string) *MockBasedScenarioFolder {
	f := &MockBasedScenarioFolder{}
	f.On("Dir").Return(dir).Maybe()
	return f
}

func newExpectations(t *testing.T, src RunSource[int64], opts ...Option) Expectations[int64] {
	return New[int64]("acme", newLocator(t), src, newFolder(t.TempDir()), opts...)
}
