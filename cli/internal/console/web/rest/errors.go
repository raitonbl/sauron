package rest

import (
	"errors"
	"net/http"
	"slices"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/gin-gonic/gin"
)

// The codes only rest produces; every other code is the use cases'.
const (
	codeInvalidBody          = "INVALID_BODY"
	codeUnsupportedMediaType = "UNSUPPORTED_MEDIA_TYPE"
	codeForbiddenOrigin      = "FORBIDDEN_ORIGIN"
	codeInternal             = "INTERNAL"
)

// An answer of rest's own whose status no appusecase.ErrorKind covers.
type statusError struct {
	status int
	body   *appusecase.Error
}

func (r *statusError) Error() string {
	return r.body.Error()
}

func UnsupportedMediaType(reason string) error {
	return &statusError{status: http.StatusUnsupportedMediaType, body: &appusecase.Error{Code: codeUnsupportedMediaType, Reason: reason}}
}

func ForbiddenOrigin() error {
	return &statusError{status: http.StatusForbidden, body: &appusecase.Error{Code: codeForbiddenOrigin, Reason: "the request came from another origin"}}
}

func invalidBody(reason, message string) *appusecase.Error {
	return &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: codeInvalidBody, Reason: reason, Message: message}
}

// Reads only the error's type and kind: the use case chose 400 against 409 when it built it.
func statusOf(err error) int {
	if r, ok := errors.AsType[*statusError](err); ok {
		return r.status
	}
	e, ok := errors.AsType[*appusecase.Error](err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch e.Kind {
	case appusecase.ErrorKindInvalid:
		return http.StatusBadRequest
	case appusecase.ErrorKindNotFound:
		return http.StatusNotFound
	case appusecase.ErrorKindConflict:
		return http.StatusConflict
	case appusecase.ErrorKindUnavailable:
		return http.StatusServiceUnavailable
	case appusecase.ErrorKindTooLarge:
		return http.StatusRequestEntityTooLarge
	default:
		return http.StatusInternalServerError
	}
}

// Writes the body of the last error recorded with fail, unless something was written or the request's own ctx is done.
// It is the only writer of error bodies and masks every one: a refusal's message and detail reasons, and a 500's whole text. An error that is not a refusal a client can act on is a masked 500, since its text
// may hold a sensitive value; so is a context.Canceled of a request whose client still waits.
func WriteErrors(mask func(string) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		last := c.Errors.Last()
		if last == nil || c.Writer.Written() || c.Request.Context().Err() != nil {
			return
		}
		status := statusOf(last.Err)
		body, err := encode(bodyOf(status, mask, last.Err))
		if err != nil {
			status, body = http.StatusInternalServerError, fallbackInternalErrorBody
		}
		c.Data(status, contentTypeJSON, body)
	}
}

func fail(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Abort()
}

var fallbackInternalErrorBody = []byte(`{"code":"` + codeInternal + `","reason":"an internal error occurred"}`)

func bodyOf(status int, mask func(string) string, err error) *appusecase.Error {
	if status == http.StatusInternalServerError {
		return &appusecase.Error{Code: codeInternal, Reason: "an internal error occurred", Message: mask(err.Error())}
	}
	e, _ := errors.AsType[*appusecase.Error](err)
	if r, ok := errors.AsType[*statusError](err); ok {
		e = r.body
	}
	masked := *e
	masked.Message = mask(e.Message)
	masked.Detail = slices.Clone(e.Detail)
	for i := range masked.Detail {
		masked.Detail[i].Reason = mask(masked.Detail[i].Reason)
	}
	return &masked
}
