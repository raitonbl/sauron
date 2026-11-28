package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type decoder[R any] func(c *gin.Context) (R, error)

// responder writes out, or returns an error, and handle aborts with it, before it writes anything.
type responder[O any] func(c *gin.Context, out O) error

// handle is the only caller of Execute and Abort for the JSON endpoints.
func handle[R, O any](mask Mask, uc usecase.UseCase[R, O], decode decoder[R], respond responder[O]) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := decode(c)
		if err != nil {
			Abort(c, mask, err)
			return
		}
		out, err := uc.Execute(c.Request.Context(), req)
		if err != nil {
			Abort(c, mask, err)
			return
		}
		if err := respond(c, out); err != nil {
			Abort(c, mask, err)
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
