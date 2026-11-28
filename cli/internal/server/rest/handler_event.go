package rest

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const keepAliveInterval = 15 * time.Second

type subscribeQuery struct {
	ExecutionID string `form:"executionId"`
}

// handleEvents subscribes before it writes anything, so that a refusal is still a JSON error.
func handleEvents(mask Mask, v *validator.Validate, uc usecase.UseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]) gin.HandlerFunc {
	return handle(mask, uc, bindQuery(v, func(c *gin.Context, q subscribeQuery) usecase.SubscribeEventsRequest {
		return usecase.SubscribeEventsRequest{LastEventID: c.GetHeader("Last-Event-ID"), ExecutionID: q.ExecutionID}
	}), streamEvents)
}

// streamEvents writes each frame by hand: Data is already the hub's JSON, which c.SSEvent would re-encode.
// The hub does not watch the request's context, so the stream ends on it and Close tells the hub.
func streamEvents(c *gin.Context, sub *usecase.SubscribeEventsResult) error {
	defer sub.Close()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	// Stream flushes only after its first step, which blocks until an event or a keep-alive.
	c.Writer.Flush()
	ticker := time.NewTicker(keepAliveInterval)
	defer ticker.Stop()
	done := c.Request.Context().Done()
	c.Stream(func(w io.Writer) bool {
		select {
		case e, ok := <-sub.Events:
			if !ok {
				return false
			}
			_, err := fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", e.ID, e.Type, e.Data)
			return err == nil
		case <-ticker.C:
			_, err := io.WriteString(w, ": keep-alive\n\n")
			return err == nil
		case <-done:
			return false
		}
	})
	return nil
}
