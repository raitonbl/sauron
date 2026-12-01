package rest

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// The codes only rest produces; every other code is the use cases'.
const (
	codeInvalidBody           = "INVALID_BODY"
	codeAttributeNotPatchable = "ATTRIBUTE_NOT_PATCHABLE"
	codeUnsupportedMediaType  = "UNSUPPORTED_MEDIA_TYPE"
	codeForbiddenOrigin       = "FORBIDDEN_ORIGIN"
	codeInternal              = "INTERNAL"
)

// An answer of rest's own whose status no usecase.ErrorKind covers.
type statusError struct {
	status int
	body   *usecase.Error
}

func (r *statusError) Error() string {
	return r.body.Error()
}

func UnsupportedMediaType(reason string) error {
	return &statusError{status: http.StatusUnsupportedMediaType, body: &usecase.Error{Code: codeUnsupportedMediaType, Reason: reason}}
}

func ForbiddenOrigin() error {
	return &statusError{status: http.StatusForbidden, body: &usecase.Error{Code: codeForbiddenOrigin, Reason: "the request came from another origin"}}
}

func InvalidBody(reason string) error {
	return invalidBody(reason, "")
}

func invalidBody(reason, message string) *usecase.Error {
	return &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: codeInvalidBody, Reason: reason, Message: message}
}

// Reads only the error's type and kind: the use case chose 400 against 409 when it built it.
func statusOf(err error) int {
	if r, ok := errors.AsType[*statusError](err); ok {
		return r.status
	}
	e, ok := errors.AsType[*usecase.Error](err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch e.Kind {
	case usecase.ErrorKindInvalid:
		return http.StatusBadRequest
	case usecase.ErrorKindNotFound:
		return http.StatusNotFound
	case usecase.ErrorKindConflict:
		return http.StatusConflict
	case usecase.ErrorKindUnavailable:
		return http.StatusServiceUnavailable
	case usecase.ErrorKindTooLarge:
		return http.StatusRequestEntityTooLarge
	default:
		return http.StatusInternalServerError
	}
}

// Writes the body of the last error recorded with fail, unless something was written or the request's own ctx is done.
// It is the only writer of error bodies. An error that is not a refusal a client can act on is a masked 500, since its text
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

func bodyOf(status int, mask func(string) string, err error) *usecase.Error {
	if status == http.StatusInternalServerError {
		return &usecase.Error{Code: codeInternal, Reason: "an internal error occurred", Message: mask(err.Error())}
	}
	if r, ok := errors.AsType[*statusError](err); ok {
		return r.body
	}
	e, _ := errors.AsType[*usecase.Error](err)
	return e
}
