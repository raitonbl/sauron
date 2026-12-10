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

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func TestStatusOf(t *testing.T) {
	invalid := func(code string) error {
		return &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: code}
	}
	conflict := func(code string) error {
		return &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: code}
	}
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: appusecase.CodeInvalidRequest, err: invalid(appusecase.CodeInvalidRequest), want: http.StatusBadRequest},
		{name: codeInvalidBody, err: invalid(codeInvalidBody), want: http.StatusBadRequest},
		{name: appusecase.CodePathNotFound, err: invalid(appusecase.CodePathNotFound), want: http.StatusBadRequest},
		{name: appusecase.CodeInvalidProject, err: invalid(appusecase.CodeInvalidProject), want: http.StatusBadRequest},
		{name: appusecase.CodeConcurrencyAboveLimit, err: invalid(appusecase.CodeConcurrencyAboveLimit), want: http.StatusBadRequest},
		{name: appusecase.CodeInvalidParameterName, err: invalid(appusecase.CodeInvalidParameterName), want: http.StatusBadRequest},
		{name: appusecase.CodeAttributeNotPatchable, err: invalid(appusecase.CodeAttributeNotPatchable), want: http.StatusBadRequest},
		{name: appusecase.CodeInvalidStateTransition, err: invalid(appusecase.CodeInvalidStateTransition), want: http.StatusBadRequest},
		{name: codeUnsupportedMediaType, err: UnsupportedMediaType("the body must be application/json"), want: http.StatusUnsupportedMediaType},
		{name: codeForbiddenOrigin, err: ForbiddenOrigin(), want: http.StatusForbidden},
		{name: appusecase.CodeNotFound, err: &appusecase.Error{Kind: appusecase.ErrorKindNotFound, Code: appusecase.CodeNotFound}, want: http.StatusNotFound},
		{name: appusecase.CodeExecutionNameTaken, err: conflict(appusecase.CodeExecutionNameTaken), want: http.StatusConflict},
		{name: appusecase.CodeProjectNameTaken, err: conflict(appusecase.CodeProjectNameTaken), want: http.StatusConflict},
		{name: appusecase.CodeProjectRunning, err: conflict(appusecase.CodeProjectRunning), want: http.StatusConflict},
		{name: appusecase.CodeCommitChanged, err: conflict(appusecase.CodeCommitChanged), want: http.StatusConflict},
		{name: appusecase.CodeGitFailed, err: invalid(appusecase.CodeGitFailed), want: http.StatusBadRequest},
		{name: appusecase.CodeNotFinished, err: conflict(appusecase.CodeNotFinished), want: http.StatusConflict},
		{name: appusecase.CodeAlreadyFinished, err: conflict(appusecase.CodeAlreadyFinished), want: http.StatusConflict},
		{name: appusecase.CodeShuttingDown, err: &appusecase.Error{Kind: appusecase.ErrorKindUnavailable, Code: appusecase.CodeShuttingDown}, want: http.StatusServiceUnavailable},
		{name: appusecase.CodeFileTooLarge, err: &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge}, want: http.StatusRequestEntityTooLarge},
		{name: "a use-case error with no kind", err: &appusecase.Error{Code: "X"}, want: http.StatusInternalServerError},
		{name: "a plain error", err: errors.New("boom"), want: http.StatusInternalServerError},
		{name: "a wrapped use-case error", err: fmt.Errorf("x: %w", invalid(appusecase.CodeInvalidRequest)), want: http.StatusBadRequest},
		{
			name: "a conflict detail among request problems is 400",
			err: &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidRequest, Detail: []appusecase.FieldError{
				{Field: "name", Code: appusecase.CodeExecutionNameTaken}, {Field: "project", Code: appusecase.CodeInvalidProject},
			}},
			want: http.StatusBadRequest,
		},
		{
			name: "conflicts only are 409",
			err: &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: appusecase.CodeExecutionNameTaken, Detail: []appusecase.FieldError{
				{Field: "name", Code: appusecase.CodeExecutionNameTaken},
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
	validation := &executionusecase.ValidateResult{
		State: "INVALID",
		Feature: []executionusecase.ValidateFeature{
			{Path: "merge_request.feature", Name: "Merge request pipelines", NumberOfScenarios: 7, Selected: true},
			{Path: "approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4, Problem: []executionusecase.ValidateProblem{
				{Type: "UNDEFINED-STEP", Line: 14, Reason: `no sentence matches "the approver \"lead\" approves the job"`},
			}, Selected: true},
			{Path: "tags.feature", Name: "Tag releases", NumberOfScenarios: 6, Selected: true},
			{Path: "schedules.feature", Name: "Scheduled pipelines", NumberOfScenarios: 5, Selected: true},
			{Path: "publish.feature", Name: "Package publishing", NumberOfScenarios: 5, Selected: true},
		},
	}
	invalid := func(code, reason, message string) error {
		return &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: code, Reason: reason, Message: message}
	}
	conflict := func(code, reason string) error {
		return &appusecase.Error{Kind: appusecase.ErrorKindConflict, Code: code, Reason: reason}
	}
	mask := func(s string) string { return strings.ReplaceAll(s, "s3cr3t", "***") }
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name: appusecase.CodeInvalidRequest,
			err: &appusecase.Error{
				Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidRequest,
				Reason: "the execution cannot be created", Message: "3 problems in the request",
				Detail: []appusecase.FieldError{
					{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"},
					{Field: "project", Code: appusecase.CodeInvalidProject, Reason: "1 file has problems"},
					{Field: "maximumConcurrency", Code: appusecase.CodeConcurrencyAboveLimit, Reason: "above the limit of 10"},
				},
				Validation: validation,
			},
			wantStatus: http.StatusBadRequest,
		},
		{name: codeInvalidBody, err: invalidBody("the body is not valid JSON", "unexpected end of JSON input"), wantStatus: http.StatusBadRequest},
		{name: appusecase.CodePathNotFound, err: invalid(appusecase.CodePathNotFound, "the path does not exist", "/home/dev/cli/featurs"), wantStatus: http.StatusBadRequest},
		{
			name:       appusecase.CodeInvalidProject,
			err:        &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidProject, Reason: "1 file has problems", Validation: validation},
			wantStatus: http.StatusBadRequest,
		},
		{name: appusecase.CodeConcurrencyAboveLimit, err: invalid(appusecase.CodeConcurrencyAboveLimit, "the maximum concurrency is above the limit of 10", ""), wantStatus: http.StatusBadRequest},
		{name: appusecase.CodeInvalidParameterName, err: invalid(appusecase.CodeInvalidParameterName, "a parameter name is not valid", "1version"), wantStatus: http.StatusBadRequest},
		{name: appusecase.CodeAttributeNotPatchable, err: invalid(appusecase.CodeAttributeNotPatchable, "only state can be changed", "name"), wantStatus: http.StatusBadRequest},
		{name: appusecase.CodeInvalidStateTransition, err: invalid(appusecase.CodeInvalidStateTransition, "the state can only be changed to CANCELLING", ""), wantStatus: http.StatusBadRequest},
		{name: codeUnsupportedMediaType, err: UnsupportedMediaType("the body must be application/json"), wantStatus: http.StatusUnsupportedMediaType},
		{name: codeForbiddenOrigin, err: ForbiddenOrigin(), wantStatus: http.StatusForbidden},
		{name: appusecase.CodeNotFound, err: &appusecase.Error{Kind: appusecase.ErrorKindNotFound, Code: appusecase.CodeNotFound, Reason: "no execution has this id"}, wantStatus: http.StatusNotFound},
		{name: appusecase.CodeExecutionNameTaken, err: conflict(appusecase.CodeExecutionNameTaken, "the name is used by a live execution"), wantStatus: http.StatusConflict},
		{name: appusecase.CodeProjectNameTaken, err: conflict(appusecase.CodeProjectNameTaken, "a project of this name exists"), wantStatus: http.StatusConflict},
		{name: appusecase.CodeProjectRunning, err: conflict(appusecase.CodeProjectRunning, "an execution of the project runs"), wantStatus: http.StatusConflict},
		{name: appusecase.CodeCommitChanged, err: conflict(appusecase.CodeCommitChanged, "the project was fetched again: fetch again to read it"), wantStatus: http.StatusConflict},
		{
			name:       appusecase.CodeGitFailed,
			err:        invalid(appusecase.CodeGitFailed, "git failed", "git: fatal: repository 'https://git.example/acme/ci.git/' not found"),
			wantStatus: http.StatusBadRequest,
		},
		{name: appusecase.CodeNotFinished, err: conflict(appusecase.CodeNotFinished, "the execution has not finished"), wantStatus: http.StatusConflict},
		{name: appusecase.CodeAlreadyFinished, err: fmt.Errorf("cancel: %w", conflict(appusecase.CodeAlreadyFinished, "the execution has already finished")), wantStatus: http.StatusConflict},
		{
			name:       appusecase.CodeShuttingDown,
			err:        &appusecase.Error{Kind: appusecase.ErrorKindUnavailable, Code: appusecase.CodeShuttingDown, Reason: "the server is shutting down"},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       appusecase.CodeFileTooLarge,
			err:        &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"},
			wantStatus: http.StatusRequestEntityTooLarge,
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

func TestWriteErrorsMasksRefusals(t *testing.T) {
	// Arrange
	err := &appusecase.Error{
		Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeGitFailed, Reason: "git failed", Message: "git: token=s3cr3t", FailureCause: "AUTH",
		Detail: []appusecase.FieldError{{Field: "uri", Code: appusecase.CodeInvalidRequest, Reason: "token=s3cr3t"}},
	}
	engine := gin.New()
	engine.Use(WriteErrors(func(s string) string { return strings.ReplaceAll(s, "s3cr3t", "***") }))
	engine.GET("/", func(c *gin.Context) { fail(c, err) })
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

	// Act
	engine.ServeHTTP(w, r)

	// Assert
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"code":"GIT_FAILED","reason":"git failed","message":"git: token=***","cause":"AUTH","detail":[{"field":"uri","code":"INVALID_REQUEST","reason":"token=***"}]}`, w.Body.String())
	assert.Equal(t, "git: token=s3cr3t", err.Message, "the use case's error is not changed")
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
