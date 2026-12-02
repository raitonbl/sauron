package workspace

import (
	"context"
	"errors"
	"io"
	"testing"

	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

var errBoom = errors.New("boom")

func newFileState(t *testing.T) *servicemock.MockBasedFileState {
	files := &servicemock.MockBasedFileState{}
	files.Test(t)
	t.Cleanup(func() { files.AssertExpectations(t) })
	return files
}

// errs is given the attempt, counted from 1.
func fetchWriting(content string, attempts *int, errs func(attempt int) error) FetchFunc {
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
