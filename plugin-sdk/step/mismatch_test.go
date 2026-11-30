package step

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMismatchError(t *testing.T) {
	errNotMet := errors.New("expectation not met")
	tests := []struct {
		name    string
		err     *MismatchError
		wantMsg string
		wantIs  error
	}{
		{name: "the reason is the message", err: &MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: fmt.Errorf("%w: job deploy failed", errNotMet)}, wantMsg: "expectation not met: job deploy failed", wantIs: errNotMet},
		{name: "without a reason", err: &MismatchError{Expected: "SUCCEEDED", Actual: "FAILED"}, wantMsg: "expected SUCCEEDED, got FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			msg := tt.err.Error()

			// Assert
			assert.Equal(t, tt.wantMsg, msg)
			if tt.wantIs != nil {
				assert.ErrorIs(t, tt.err, tt.wantIs)
			}
		})
	}
}
