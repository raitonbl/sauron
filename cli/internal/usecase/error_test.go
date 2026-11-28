package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	nameTaken      = FieldError{Field: "name", Code: CodeExecutionNameTaken, Reason: "used by a live execution"}
	directoryInUse = FieldError{Field: "reportDirectory", Code: CodeReportDirectoryInUse, Reason: "used by a live execution"}
	badCollection  = FieldError{Field: "path", Code: CodeInvalidCollection, Reason: "2 files have problems"}
)

func TestInvalidRequest(t *testing.T) {
	tests := []struct {
		name     string
		detail   []FieldError
		wantKind ErrorKind
		wantCode string
	}{
		{"request problem only", []FieldError{{Field: "path", Code: CodePathNotFound, Reason: "no such path"}}, ErrorKindInvalid, CodeInvalidRequest},
		{"conflict only", []FieldError{nameTaken}, ErrorKindConflict, CodeExecutionNameTaken},
		{"two conflicts", []FieldError{nameTaken, directoryInUse}, ErrorKindConflict, CodeExecutionNameTaken},
		{"mixed", []FieldError{nameTaken, badCollection}, ErrorKindInvalid, CodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reason := "the execution cannot be created"

			// Act
			err := invalidRequest(reason, tt.detail, nil)

			// Assert
			assert.Equal(t, tt.wantKind, err.Kind)
			assert.Equal(t, tt.wantCode, err.Code)
			assert.Equal(t, reason, err.Reason)
			assert.Equal(t, tt.detail, err.Detail)
		})
	}
}

func TestErrorJSON(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "mixed problems",
			err:  invalidRequest("the execution cannot be created", []FieldError{nameTaken, badCollection}, nil),
			want: `{"code":"INVALID_REQUEST","reason":"the execution cannot be created",` +
				`"message":"the execution cannot be created: name: used by a live execution; path: 2 files have problems",` +
				`"detail":[{"field":"name","code":"EXECUTION_NAME_TAKEN","reason":"used by a live execution"},` +
				`{"field":"path","code":"INVALID_COLLECTION","reason":"2 files have problems"}]}`,
		},
		{
			name: "not found",
			err:  notFound("execution", "01X"),
			want: `{"code":"NOT_FOUND","reason":"no such execution","message":"execution 01X does not exist"}`,
		},
		{
			name: "conflict",
			err:  conflict(CodeNotFinished, "the execution has not finished"),
			want: `{"code":"NOT_FINISHED","reason":"the execution has not finished"}`,
		},
		{
			name: "with validation",
			err:  invalidRequest("the execution cannot be created", []FieldError{badCollection}, &ValidateResult{State: "INVALID"}),
			want: `{"code":"INVALID_REQUEST","reason":"the execution cannot be created",` +
				`"message":"the execution cannot be created: path: 2 files have problems",` +
				`"detail":[{"field":"path","code":"INVALID_COLLECTION","reason":"2 files have problems"}],` +
				`"validation":{"state":"INVALID"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := json.Marshal(tt.err)

			// Assert
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(got))
		})
	}
}

func TestErrorError(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{"message wins", notFound("execution", "01X"), "execution 01X does not exist"},
		{"reason without message", conflict(CodeAlreadyFinished, "the execution has finished"), "the execution has finished"},
		{"cause's text as message", invalid(CodePathNotFound, "no such path", fs.ErrNotExist), fs.ErrNotExist.Error()},
		{"no cause", invalid(CodeConcurrencyAboveLimit, "above the limit", nil), "above the limit"},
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
	e := invalid(CodePathNotFound, "no such path", fs.ErrNotExist)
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
