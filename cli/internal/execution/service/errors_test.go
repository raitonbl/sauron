package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExecutionServiceErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "not found", err: ErrExecutionNotFound, want: "service: no such execution"},
		{name: "name taken", err: ErrNameTaken, want: "service: name used by a kept execution of the project"},
		{name: "not finished", err: ErrExecutionNotFinished, want: "service: the execution has not finished"},
		{name: "already finished", err: ErrExecutionAlreadyFinished, want: "service: the execution has finished"},
		{name: "shutting down", err: ErrShuttingDown, want: "service: shutting down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.err.Error()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
