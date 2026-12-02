package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

var (
	nameTaken  = appusecase.FieldError{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"}
	badProject = appusecase.FieldError{Field: "path", Code: appusecase.CodeInvalidProject, Reason: "2 files have problems"}
)

func TestInvalidRequest(t *testing.T) {
	tests := []struct {
		name     string
		detail   []appusecase.FieldError
		wantKind appusecase.ErrorKind
		wantCode string
	}{
		{"request problem only", []appusecase.FieldError{{Field: "path", Code: appusecase.CodePathNotFound, Reason: "no such path"}}, appusecase.ErrorKindInvalid, appusecase.CodeInvalidRequest},
		{"conflict only", []appusecase.FieldError{nameTaken}, appusecase.ErrorKindConflict, appusecase.CodeExecutionNameTaken},
		{"mixed", []appusecase.FieldError{nameTaken, badProject}, appusecase.ErrorKindInvalid, appusecase.CodeInvalidRequest},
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
		err  *appusecase.Error
		want string
	}{
		{
			name: "mixed problems",
			err:  invalidRequest("the execution cannot be created", []appusecase.FieldError{nameTaken, badProject}, nil),
			want: `{"code":"INVALID_REQUEST","reason":"the execution cannot be created",` +
				`"message":"the execution cannot be created: name: used by a live execution; path: 2 files have problems",` +
				`"detail":[{"field":"name","code":"EXECUTION_NAME_TAKEN","reason":"used by a live execution"},` +
				`{"field":"path","code":"INVALID_PROJECT","reason":"2 files have problems"}]}`,
		},
		{
			name: "not found",
			err:  appusecase.NotFound("execution", "01X"),
			want: `{"code":"NOT_FOUND","reason":"no such execution","message":"execution 01X does not exist"}`,
		},
		{
			name: "conflict",
			err:  appusecase.Conflict(appusecase.CodeNotFinished, "the execution has not finished"),
			want: `{"code":"NOT_FINISHED","reason":"the execution has not finished"}`,
		},
		{
			name: "with validation",
			err:  invalidRequest("the execution cannot be created", []appusecase.FieldError{badProject}, &ValidateResult{State: "INVALID"}),
			want: `{"code":"INVALID_REQUEST","reason":"the execution cannot be created",` +
				`"message":"the execution cannot be created: path: 2 files have problems",` +
				`"detail":[{"field":"path","code":"INVALID_PROJECT","reason":"2 files have problems"}],` +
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

func TestExecutionErrorOf(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "nil", err: nil, want: nil},
		{
			name: "not found", err: service.ErrExecutionNotFound,
			want: &appusecase.Error{Kind: appusecase.ErrorKindNotFound, Code: appusecase.CodeNotFound, Reason: "no such execution", Message: "execution X does not exist"},
		},
		{
			name: "already finished", err: service.ErrExecutionAlreadyFinished,
			want: &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: appusecase.CodeAlreadyFinished, Reason: "the execution has finished"},
		},
		{
			name: "not finished", err: service.ErrExecutionNotFinished,
			want: &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: appusecase.CodeNotFinished, Reason: "the execution has not finished"},
		},
		{
			name: "shutting down", err: service.ErrShuttingDown,
			want: &appusecase.Error{Kind: appusecase.ErrorKindUnavailable, Code: appusecase.CodeShuttingDown, Reason: "the server is shutting down"},
		},
		{
			name: "wrapped", err: fmt.Errorf("x: %w", service.ErrExecutionNotFinished),
			want: &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: appusecase.CodeNotFinished, Reason: "the execution has not finished"},
		},
		{name: "any other", err: errBoom, want: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := executionErrorOf("X", tt.err)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConflictDetails(t *testing.T) {
	// Arrange
	other := errors.New("open /r: permission denied")
	conflicts := []error{service.ErrNameTaken, other}

	// Act
	got := conflictDetails(conflicts)

	// Assert
	assert.Equal(t, []appusecase.FieldError{
		{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"},
		{Field: "name", Code: appusecase.CodeInvalidRequest, Reason: "open /r: permission denied"},
	}, got)
}
