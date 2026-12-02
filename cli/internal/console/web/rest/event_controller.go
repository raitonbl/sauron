package rest

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

const keepAliveInterval = 15 * time.Second

type eventController struct {
	subscribe appusecase.UseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]
}

func newEventController(subscribe appusecase.UseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]) *eventController {
	return &eventController{subscribe: subscribe}
}

// Subscribes before it writes anything, so that a refusal is still a JSON error.
func (ctl *eventController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/event", handle(ctl.subscribe, bindQuery(v, func(c *gin.Context, q subscribeEventsRequest) executionusecase.SubscribeEventsRequest {
		return executionusecase.SubscribeEventsRequest{LastEventID: c.GetHeader("Last-Event-ID"), ExecutionID: q.ExecutionID}
	}), ctl.streamEvents))
}

// Writes each frame by hand: Data is already the envelope JSON the subscription built, which c.SSEvent would re-encode.
// The subscription does not watch the request's context, so the stream ends on it and calls Close.
func (ctl *eventController) streamEvents(c *gin.Context, sub *executionusecase.SubscribeEventsResult) error {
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
