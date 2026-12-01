package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func TestStatusOf(t *testing.T) {
	invalid := func(code string) error { return &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: code} }
	conflict := func(code string) error { return &usecase.Error{Kind: usecase.ErrorKindConflict, Code: code} }
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: usecase.CodeInvalidRequest, err: invalid(usecase.CodeInvalidRequest), want: http.StatusBadRequest},
		{name: codeInvalidBody, err: invalid(codeInvalidBody), want: http.StatusBadRequest},
		{name: usecase.CodePathNotFound, err: invalid(usecase.CodePathNotFound), want: http.StatusBadRequest},
		{name: usecase.CodeInvalidCollection, err: invalid(usecase.CodeInvalidCollection), want: http.StatusBadRequest},
		{name: usecase.CodeConcurrencyAboveLimit, err: invalid(usecase.CodeConcurrencyAboveLimit), want: http.StatusBadRequest},
		{name: usecase.CodeInvalidParameterName, err: invalid(usecase.CodeInvalidParameterName), want: http.StatusBadRequest},
		{name: codeAttributeNotPatchable, err: invalid(codeAttributeNotPatchable), want: http.StatusBadRequest},
		{name: usecase.CodeInvalidStateTransition, err: invalid(usecase.CodeInvalidStateTransition), want: http.StatusBadRequest},
		{name: codeUnsupportedMediaType, err: UnsupportedMediaType("the body must be application/json"), want: http.StatusUnsupportedMediaType},
		{name: codeForbiddenOrigin, err: ForbiddenOrigin(), want: http.StatusForbidden},
		{name: usecase.CodeNotFound, err: &usecase.Error{Kind: usecase.ErrorKindNotFound, Code: usecase.CodeNotFound}, want: http.StatusNotFound},
		{name: usecase.CodeExecutionNameTaken, err: conflict(usecase.CodeExecutionNameTaken), want: http.StatusConflict},
		{name: usecase.CodeReportDirectoryInUse, err: conflict(usecase.CodeReportDirectoryInUse), want: http.StatusConflict},
		{name: usecase.CodeReportDirectoryNotEmpty, err: conflict(usecase.CodeReportDirectoryNotEmpty), want: http.StatusConflict},
		{name: usecase.CodeNotFinished, err: conflict(usecase.CodeNotFinished), want: http.StatusConflict},
		{name: usecase.CodeAlreadyFinished, err: conflict(usecase.CodeAlreadyFinished), want: http.StatusConflict},
		{name: usecase.CodeShuttingDown, err: &usecase.Error{Kind: usecase.ErrorKindUnavailable, Code: usecase.CodeShuttingDown}, want: http.StatusServiceUnavailable},
		{name: "a use-case error with no kind", err: &usecase.Error{Code: "X"}, want: http.StatusInternalServerError},
		{name: "a plain error", err: errors.New("boom"), want: http.StatusInternalServerError},
		{name: "a wrapped use-case error", err: fmt.Errorf("x: %w", invalid(usecase.CodeInvalidRequest)), want: http.StatusBadRequest},
		{
			name: "a conflict detail among request problems is 400",
			err: &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidRequest, Detail: []usecase.FieldError{
				{Field: "name", Code: usecase.CodeExecutionNameTaken}, {Field: "collection", Code: usecase.CodeInvalidCollection},
			}},
			want: http.StatusBadRequest,
		},
		{
			name: "conflicts only are 409",
			err: &usecase.Error{Kind: usecase.ErrorKindConflict, Code: usecase.CodeExecutionNameTaken, Detail: []usecase.FieldError{
				{Field: "name", Code: usecase.CodeExecutionNameTaken}, {Field: "reportDirectory", Code: usecase.CodeReportDirectoryInUse},
			}},
			want: http.StatusConflict,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err

			// Act
			got := statusOf(err)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWriteErrors(t *testing.T) {
	validation := &usecase.ValidateResult{
		State: "INVALID",
		Feature: []usecase.ValidateFeature{
			{Path: "gitlab/merge_request.feature", Name: "Merge request pipelines", NumberOfScenarios: 7},
			{Path: "approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4, Problem: []usecase.ValidateProblem{
				{Type: "UNDEFINED-STEP", Line: 14, Reason: `no sentence matches "the approver \"lead\" approves the job"`},
			}},
			{Path: "release/tags.feature", Name: "Tag releases", NumberOfScenarios: 6},
			{Path: "gitlab/schedules.feature", Name: "Scheduled pipelines", NumberOfScenarios: 5},
			{Path: "packages/publish.feature", Name: "Package publishing", NumberOfScenarios: 5},
		},
	}
	invalid := func(code, reason, message string) error {
		return &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: code, Reason: reason, Message: message}
	}
	conflict := func(code, reason string) error {
		return &usecase.Error{Kind: usecase.ErrorKindConflict, Code: code, Reason: reason}
	}
	mask := func(s string) string { return strings.ReplaceAll(s, "s3cr3t", "***") }
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name: usecase.CodeInvalidRequest,
			err: &usecase.Error{
				Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidRequest,
				Reason: "the execution cannot be created", Message: "3 problems in the request",
				Detail: []usecase.FieldError{
					{Field: "name", Code: usecase.CodeExecutionNameTaken, Reason: "used by a live execution"},
					{Field: "collection", Code: usecase.CodeInvalidCollection, Reason: "1 file has problems"},
					{Field: "maximumConcurrency", Code: usecase.CodeConcurrencyAboveLimit, Reason: "above the limit of 10"},
				},
				Validation: validation,
			},
			wantStatus: http.StatusBadRequest,
		},
		{name: codeInvalidBody, err: invalidBody("the body is not valid JSON", "unexpected end of JSON input"), wantStatus: http.StatusBadRequest},
		{name: usecase.CodePathNotFound, err: invalid(usecase.CodePathNotFound, "the path does not exist", "/home/dev/cli/featurs"), wantStatus: http.StatusBadRequest},
		{
			name:       usecase.CodeInvalidCollection,
			err:        &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidCollection, Reason: "1 file has problems", Validation: validation},
			wantStatus: http.StatusBadRequest,
		},
		{name: usecase.CodeConcurrencyAboveLimit, err: invalid(usecase.CodeConcurrencyAboveLimit, "the maximum concurrency is above the limit of 10", ""), wantStatus: http.StatusBadRequest},
		{name: usecase.CodeInvalidParameterName, err: invalid(usecase.CodeInvalidParameterName, "a parameter name is not valid", "1version"), wantStatus: http.StatusBadRequest},
		{name: codeAttributeNotPatchable, err: invalid(codeAttributeNotPatchable, "only state can be changed", "name"), wantStatus: http.StatusBadRequest},
		{name: usecase.CodeInvalidStateTransition, err: invalid(usecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING", ""), wantStatus: http.StatusBadRequest},
		{name: codeUnsupportedMediaType, err: UnsupportedMediaType("the body must be application/json"), wantStatus: http.StatusUnsupportedMediaType},
		{name: codeForbiddenOrigin, err: ForbiddenOrigin(), wantStatus: http.StatusForbidden},
		{name: usecase.CodeNotFound, err: &usecase.Error{Kind: usecase.ErrorKindNotFound, Code: usecase.CodeNotFound, Reason: "no execution has this id"}, wantStatus: http.StatusNotFound},
		{name: usecase.CodeExecutionNameTaken, err: conflict(usecase.CodeExecutionNameTaken, "the name is used by a live execution"), wantStatus: http.StatusConflict},
		{name: usecase.CodeReportDirectoryInUse, err: conflict(usecase.CodeReportDirectoryInUse, "the report directory is used by a live execution"), wantStatus: http.StatusConflict},
		{name: usecase.CodeReportDirectoryNotEmpty, err: conflict(usecase.CodeReportDirectoryNotEmpty, "the report directory is not empty"), wantStatus: http.StatusConflict},
		{name: usecase.CodeNotFinished, err: conflict(usecase.CodeNotFinished, "the execution has not finished"), wantStatus: http.StatusConflict},
		{name: usecase.CodeAlreadyFinished, err: fmt.Errorf("cancel: %w", conflict(usecase.CodeAlreadyFinished, "the execution has already finished")), wantStatus: http.StatusConflict},
		{
			name:       usecase.CodeShuttingDown,
			err:        &usecase.Error{Kind: usecase.ErrorKindUnavailable, Code: usecase.CodeShuttingDown, Reason: "the server is shutting down"},
			wantStatus: http.StatusServiceUnavailable,
		},
		{name: codeInternal, err: errors.New("dial tcp: token=s3cr3t"), wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			engine := gin.New()
			engine.Use(WriteErrors(mask))
			engine.GET("/", func(c *gin.Context) { fail(c, tt.err) })
			w := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

			// Act
			engine.ServeHTTP(w, r)

			// Assert
			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			assert.NotContains(t, w.Body.String(), "s3cr3t")
			assertGolden(t, "error/"+tt.name+".json", w.Body.Bytes())
		})
	}
}

func TestWriteErrorsWritesNothing(t *testing.T) {
	gone := func(t *testing.T) context.Context {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		return ctx
	}
	live := func(t *testing.T) context.Context { return t.Context() }
	failWith := func(err error) gin.HandlerFunc { return func(c *gin.Context) { fail(c, err) } }
	tests := []struct {
		name            string
		ctx             func(t *testing.T) context.Context
		handler         gin.HandlerFunc
		wantStatus      int
		wantBody        string
		wantContentType string
	}{
		{name: "cancelled", ctx: gone, handler: failWith(context.Canceled), wantStatus: http.StatusOK},
		{name: "cancelled and wrapped", ctx: gone, handler: failWith(fmt.Errorf("list: %w", context.Canceled)), wantStatus: http.StatusOK},
		{name: "a refusal to a client that is gone", ctx: gone, handler: failWith(ForbiddenOrigin()), wantStatus: http.StatusOK},
		{
			name: "a use case cancelled on its own while the client waits", ctx: live, handler: failWith(fmt.Errorf("list: %w", context.Canceled)),
			wantStatus: http.StatusInternalServerError, wantBody: `{"code":"INTERNAL","reason":"an internal error occurred","message":"list: context canceled"}`,
			wantContentType: contentTypeJSON,
		},
		{
			name: "no error writes nothing more", ctx: live, handler: func(c *gin.Context) { c.String(http.StatusOK, "ok") },
			wantStatus: http.StatusOK, wantBody: "ok", wantContentType: "text/plain; charset=utf-8",
		},
		{
			name: "an error after the first byte writes nothing", ctx: live,
			handler: func(c *gin.Context) {
				c.String(http.StatusOK, "partial")
				fail(c, errors.New("boom"))
			},
			wantStatus: http.StatusOK, wantBody: "partial", wantContentType: "text/plain; charset=utf-8",
		},
		{
			name: "an error after an event-stream flush writes nothing", ctx: live,
			handler: func(c *gin.Context) {
				c.Header("Content-Type", "text/event-stream")
				c.Status(http.StatusOK)
				c.Writer.Flush()
				fail(c, errors.New("boom"))
			},
			wantStatus: http.StatusOK, wantContentType: "text/event-stream",
		},
		{
			name: "the last error wins", ctx: live,
			handler: func(c *gin.Context) {
				fail(c, UnsupportedMediaType("the body must be application/json"))
				fail(c, ForbiddenOrigin())
			},
			wantStatus: http.StatusForbidden, wantBody: `{"code":"FORBIDDEN_ORIGIN","reason":"the request came from another origin"}`,
			wantContentType: contentTypeJSON,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			engine := gin.New()
			engine.Use(WriteErrors(func(s string) string { return s }))
			engine.GET("/", tt.handler)
			w := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(tt.ctx(t), http.MethodGet, "/", nil)

			// Act
			engine.ServeHTTP(w, r)

			// Assert
			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantBody, w.Body.String())
			assert.Equal(t, tt.wantContentType, w.Header().Get("Content-Type"))
		})
	}
}

func TestInvalidBody(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{name: "invalid body", err: InvalidBody("the body must be application/json"), wantCode: codeInvalidBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err

			// Act
			e, ok := errors.AsType[*usecase.Error](err)

			// Assert
			require.True(t, ok)
			assert.Equal(t, tt.wantCode, e.Code)
			assert.Equal(t, usecase.ErrorKindInvalid, e.Kind)
		})
	}
}
