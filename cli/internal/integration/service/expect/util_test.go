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

// inBubble runs f on a fake clock, with a ctx that ends after a minute, so watches
// finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

// sequence returns a func that answers each call with the next value, then the last one again.
func sequence[T any](vals ...T) func() T {
	n := 0
	return func() T {
		v := vals[min(n, len(vals)-1)]
		n++
		return v
	}
}

// member matches a job and its matrix members, named "name: [values]".
func member(ref, name string) bool {
	return name == ref || strings.HasPrefix(name, ref+": [")
}

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

// newSource returns a source with jobs matched by member.
func newSource(t *testing.T) *MockBasedSource {
	src := &MockBasedSource{}
	src.Test(t)
	t.Cleanup(func() { src.AssertExpectations(t) })
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	return src
}

// newLocator returns a locator that has located testRun.
func newLocator(t *testing.T) *MockBasedLocator {
	l := &MockBasedLocator{}
	l.Test(t)
	t.Cleanup(func() { l.AssertExpectations(t) })
	l.On("Require").Return(nil).Maybe()
	l.On("Current", mock.Anything).Return(testRun, nil).Maybe()
	return l
}

// noProject returns a locator that can never find a run.
func noProject(t *testing.T) *MockBasedLocator {
	l := &MockBasedLocator{}
	l.Test(t)
	t.Cleanup(func() { l.AssertExpectations(t) })
	l.On("Require").Return(errNoProject)
	return l
}

// folder is a scenario's folder at its path.
type folder string

func (f folder) Dir() string { return string(f) }

// newExpectations returns the expectations of testRun, read through src, writing logs
// to a new folder.
func newExpectations(t *testing.T, src Source[int64], opts ...Option) Expectations[int64] {
	return New[int64]("acme", newLocator(t), src, folder(t.TempDir()), opts...)
}
