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
	codeUnauthenticated       = "UNAUTHENTICATED"
	codeForbiddenOrigin       = "FORBIDDEN_ORIGIN"
	codeInternal              = "INTERNAL"
)

// Mask hides the configuration's sensitive values in a text sent to the client.
type Mask func(string) string

// refusal is an answer of rest's own whose status no usecase.ErrorKind covers.
type refusal struct {
	status int
	body   *usecase.Error
}

func (r *refusal) Error() string {
	return r.body.Error()
}

func Unauthenticated() error {
	return &refusal{status: http.StatusUnauthorized, body: &usecase.Error{Code: codeUnauthenticated, Reason: "open the link the server printed to sign in"}}
}

func ForbiddenOrigin() error {
	return &refusal{status: http.StatusForbidden, body: &usecase.Error{Code: codeForbiddenOrigin, Reason: "the request came from another origin"}}
}

func InvalidBody(reason string) error {
	return invalidBody(reason, "")
}

func invalidBody(reason, message string) *usecase.Error {
	return &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: codeInvalidBody, Reason: reason, Message: message}
}

// statusOf reads only the error's type and kind: the use case chose 400 against 409 when it built it.
func statusOf(err error) int {
	if r, ok := errors.AsType[*refusal](err); ok {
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
	default:
		return http.StatusInternalServerError
	}
}

// Abort writes err's body and stops the chain. Any error that is not a refusal a client can act on
// is a masked 500, since its text may hold a sensitive value. A request whose own context is done has
// no one to answer, so it gets nothing; any other context.Canceled is the masked 500.
func Abort(c *gin.Context, mask Mask, err error) {
	c.Abort()
	if c.Request.Context().Err() != nil {
		return
	}
	status := statusOf(err)
	body, encodeErr := encode(bodyOf(status, mask, err))
	if encodeErr != nil {
		status, body = http.StatusInternalServerError, internalBody
	}
	c.Data(status, contentTypeJSON, body)
}

// internalBody is the answer when even an error body cannot be encoded.
var internalBody = []byte(`{"code":"` + codeInternal + `","reason":"an internal error occurred"}`)

func bodyOf(status int, mask Mask, err error) *usecase.Error {
	if status == http.StatusInternalServerError {
		return &usecase.Error{Code: codeInternal, Reason: "an internal error occurred", Message: mask(err.Error())}
	}
	if r, ok := errors.AsType[*refusal](err); ok {
		return r.body
	}
	e, _ := errors.AsType[*usecase.Error](err)
	return e
}
