package usecase

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvalidRequestNameTaken(t *testing.T) {
	tests := []struct {
		name     string
		detail   []FieldError
		wantKind ErrorKind
		wantCode string
	}{
		{"execution name taken", []FieldError{{Field: "name", Code: CodeExecutionNameTaken}}, ErrorKindConflict, CodeExecutionNameTaken},
		{"project name taken", []FieldError{{Field: "name", Code: CodeProjectNameTaken}}, ErrorKindConflict, CodeProjectNameTaken},
		{"with another problem", []FieldError{{Field: "name", Code: CodeProjectNameTaken}, {Field: "uri", Code: CodeInvalidRequest}}, ErrorKindInvalid, CodeInvalidRequest},
		{"no detail", nil, ErrorKindInvalid, CodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := InvalidRequest("refused", tt.detail)

			// Assert
			assert.Equal(t, tt.wantKind, err.Kind)
			assert.Equal(t, tt.wantCode, err.Code)
		})
	}
}

func TestErrorError(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{"message wins", NotFound("execution", "01X"), "execution 01X does not exist"},
		{"reason without message", Conflict(CodeAlreadyFinished, "the execution has finished"), "the execution has finished"},
		{"cause's text as message", Invalid(CodePathNotFound, "no such path", fs.ErrNotExist), fs.ErrNotExist.Error()},
		{"no cause", Invalid(CodeConcurrencyAboveLimit, "above the limit", nil), "above the limit"},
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

func TestErrorUnwrap(t *testing.T) {
	// Arrange
	e := Invalid(CodePathNotFound, "no such path", fs.ErrNotExist)
	wrapped := fmt.Errorf("x: %w", e)

	// Act
	var target *Error
	isCause := errors.Is(wrapped, fs.ErrNotExist)
	isError := errors.As(wrapped, &target)

	// Assert
	assert.True(t, isCause)
	require.True(t, isError)
	assert.Equal(t, ErrorKindInvalid, target.Kind)
	assert.Equal(t, CodePathNotFound, target.Code)
}
