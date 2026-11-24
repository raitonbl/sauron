package workspace

import (
	"context"
	"errors"
	"io"
	"testing"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

var errBoom = errors.New("boom")

// newFileState returns the State of a scenario; each test sets what it expects.
func newFileState(t *testing.T) *servicemock.MockBasedFileState {
	files := &servicemock.MockBasedFileState{}
	files.Test(t)
	t.Cleanup(func() { files.AssertExpectations(t) })
	return files
}

// writes is a fetch that writes content on each attempt and returns what errs returns
// for that attempt, counted from 1; attempts counts the calls.
func writes(content string, attempts *int, errs func(attempt int) error) FetchFunc {
	return func(_ context.Context, w io.Writer) error {
		*attempts++
		if _, err := io.WriteString(w, content); err != nil {
			return Retryable(err)
		}
		if errs == nil {
			return nil
		}
		return errs(*attempts)
	}
}
