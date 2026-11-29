package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type decoder[R any] func(c *gin.Context) (R, error)

// responder writes out, or returns an error, and handle fails with it, before it writes anything.
type responder[O any] func(c *gin.Context, out O) error

// handle is the only caller of Execute and fail for the JSON endpoints.
func handle[R, O any](uc usecase.UseCase[R, O], decode decoder[R], respond responder[O]) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := decode(c)
		if err != nil {
			fail(c, err)
			return
		}
		out, err := uc.Execute(c.Request.Context(), req)
		if err != nil {
			fail(c, err)
			return
		}
		if err := respond(c, out); err != nil {
			fail(c, err)
		}
	}
}

// respondJSON sets X-Event-Id from eventID, when given and not empty.
func respondJSON[O any](status int, eventID func(O) string) responder[O] {
	return func(c *gin.Context, out O) error {
		body, err := encode(out)
		if err != nil {
			return err
		}
		if eventID != nil {
			setEventID(c, eventID(out))
		}
		c.Data(status, contentTypeJSON, body)
		return nil
	}
}

func respondNoContent[O any]() responder[O] {
	return func(c *gin.Context, _ O) error {
		c.Status(http.StatusNoContent)
		return nil
	}
}

func setEventID(c *gin.Context, id string) {
	if id != "" {
		c.Header("X-Event-Id", id)
	}
}

func none[R any](*gin.Context) (R, error) {
	var r R
	return r, nil
}

func bindBody[B, R any](v *validator.Validate, convert func(*gin.Context, B) R) decoder[R] {
	return func(c *gin.Context) (R, error) {
		var b B
		if err := (jsonBinding{v}).Bind(c.Request, &b); err != nil {
			var r R
			return r, err
		}
		return convert(c, b), nil
	}
}

func bindQuery[Q, R any](v *validator.Validate, convert func(*gin.Context, Q) R) decoder[R] {
	return func(c *gin.Context) (R, error) {
		var q Q
		if err := (queryBinding{v}).Bind(c.Request, &q); err != nil {
			var r R
			return r, err
		}
		return convert(c, q), nil
	}
}

func respondView[T, V any](view func(*gin.Context, T) V, eventID func(T) string) responder[*T] {
	return func(c *gin.Context, out *T) error {
		body, err := encode(view(c, *out))
		if err != nil {
			return err
		}
		if eventID != nil {
			setEventID(c, eventID(*out))
		}
		c.Data(http.StatusOK, contentTypeJSON, body)
		return nil
	}
}
