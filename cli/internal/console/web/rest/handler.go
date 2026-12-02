package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

type decoder[R any] func(c *gin.Context) (R, error)

// A responder returns its error before it writes anything.
type responder[O any] func(c *gin.Context, out O) error

func handle[R, O any](uc appusecase.UseCase[R, O], decode decoder[R], respond responder[O]) gin.HandlerFunc {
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

func respondJSON[O any](c *gin.Context, out O) error {
	body, err := encode(out)
	if err != nil {
		return err
	}
	c.Data(http.StatusOK, contentTypeJSON, body)
	return nil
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

func emptyRequest[R any](*gin.Context) (R, error) {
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

// Answers 201 with the view and its Location.
func respondCreated[T, V any](view func(*gin.Context, T) V, location func(V) string) responder[*T] {
	return func(c *gin.Context, out *T) error {
		v := view(c, *out)
		body, err := encode(v)
		if err != nil {
			return err
		}
		c.Header("Location", location(v))
		c.Data(http.StatusCreated, contentTypeJSON, body)
		return nil
	}
}
