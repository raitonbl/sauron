package rest

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const keepAlive = ": keep-alive\n\n"

// fixtureEvent is what the hub sends for testdata/golden/event/<eventType>.json: its envelope on one line.
func fixtureEvent(t *testing.T, eventType string) usecase.StreamEvent {
	t.Helper()
	data := jsontext.Value(goldenFile(t, "event/"+eventType+".json"))
	require.NoError(t, data.Compact())
	var envelope struct {
		EventID   string `json:"eventId"`
		EventType string `json:"eventType"`
	}
	require.NoError(t, json.Unmarshal(data, &envelope))
	return usecase.StreamEvent{ID: envelope.EventID, Type: envelope.EventType, Data: data}
}

func frameOf(e usecase.StreamEvent) string {
	return fmt.Sprintf("id: %s\nevent: %s\ndata: %s\n\n", e.ID, e.Type, e.Data)
}

func subscribed(sub *usecase.SubscribeEventsResult) (*usecase.SubscribeEventsResult, error) {
	return sub, nil
}

func TestEventController(t *testing.T) {
	created := fixtureEvent(t, usecase.EventTypeExecutionCreate)
	scenario := fixtureEvent(t, usecase.EventTypeScenarioStateChange)
	reset := fixtureEvent(t, usecase.EventTypeStreamReset)
	streamHeader := map[string]string{"Content-Type": "text/event-stream", "Cache-Control": "no-store", "X-Accel-Buffering": ""}
	refused := &usecase.Error{
		Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidRequest, Reason: "the stream cannot be opened",
		Detail: []usecase.FieldError{{Field: "executionId", Code: usecase.CodeNotFound, Reason: "no such execution"}},
	}
	tests := []struct {
		name        string
		target      string
		lastEventID string
		wantRequest usecase.SubscribeEventsRequest
		subscribe   func(sub *usecase.SubscribeEventsResult) (*usecase.SubscribeEventsResult, error)
		// script runs while the request is served; the handler must have returned when it ends.
		script     func(events chan<- usecase.StreamEvent, cancel context.CancelFunc)
		wantStatus int
		wantHeader map[string]string
		assertBody func(t *testing.T, body []byte)
		wantClosed int
		// wantFirstFlush is the body at the first flush: empty when the headers go out before any frame.
		wantFirstFlush []string
	}{
		{
			name: "frames", target: BasePath + "/event", subscribe: subscribed,
			script: func(events chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				events <- created
				events <- scenario
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader,
			assertBody: func(t *testing.T, body []byte) { assertGoldenBytes(t, "event-stream.txt", body) },
			wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "request fields", target: BasePath + "/event?executionId=" + executionID, lastEventID: eventID,
			wantRequest: usecase.SubscribeEventsRequest{ExecutionID: executionID, LastEventID: eventID}, subscribe: subscribed,
			script: func(_ chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader, assertBody: exactBody(nil), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "keep-alive", target: BasePath + "/event", subscribe: subscribed,
			script: func(_ chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				time.Sleep(31 * time.Second)
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader,
			assertBody: exactBody([]byte(keepAlive + keepAlive)), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "an event resets nothing it should not", target: BasePath + "/event", subscribe: subscribed,
			script: func(events chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				time.Sleep(10 * time.Second)
				events <- created
				time.Sleep(21 * time.Second)
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader,
			assertBody: exactBody([]byte(frameOf(created) + keepAlive + keepAlive)), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "reset", target: BasePath + "/event", subscribe: subscribed,
			script: func(events chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				events <- reset
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader, assertBody: exactBody([]byte(frameOf(reset))), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "dropped subscriber", target: BasePath + "/event", subscribe: subscribed,
			script: func(events chan<- usecase.StreamEvent, _ context.CancelFunc) {
				events <- created
				close(events)
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader, assertBody: exactBody([]byte(frameOf(created))), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "client gone", target: BasePath + "/event", subscribe: subscribed,
			script: func(_ chan<- usecase.StreamEvent, cancel context.CancelFunc) {
				synctest.Wait()
				cancel()
			},
			wantStatus: http.StatusOK, wantHeader: streamHeader, assertBody: exactBody(nil), wantClosed: 1, wantFirstFlush: []string{""},
		},
		{
			name: "subscribe refused", target: BasePath + "/event?executionId=" + executionID,
			wantRequest: usecase.SubscribeEventsRequest{ExecutionID: executionID},
			subscribe: func(*usecase.SubscribeEventsResult) (*usecase.SubscribeEventsResult, error) {
				return nil, refused
			},
			script:     func(chan<- usecase.StreamEvent, context.CancelFunc) {},
			wantStatus: http.StatusBadRequest, wantHeader: map[string]string{"Content-Type": contentTypeJSON},
			assertBody: func(t *testing.T, body []byte) {
				assert.JSONEq(t, `{"code":"INVALID_REQUEST","reason":"the stream cannot be opened",
					"detail":[{"field":"executionId","code":"NOT_FOUND","reason":"no such execution"}]}`, string(body))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				events := make(chan usecase.StreamEvent)
				closed := 0
				sub := &usecase.SubscribeEventsResult{Events: events, Close: func() { closed++ }}
				out, err := tt.subscribe(sub)
				api, m := newFixture(t)
				m.SubscribeEvents.On("Execute", mock.Anything, tt.wantRequest).Return(out, err).Once()
				engine := serve(t, api)
				ctx, cancel := context.WithCancel(t.Context())
				t.Cleanup(cancel)
				r := httptest.NewRequestWithContext(ctx, http.MethodGet, tt.target, nil)
				r.Header.Set("Last-Event-ID", tt.lastEventID)
				w := newStreamRecorder()
				done := make(chan struct{})

				// Act
				go func() {
					defer close(done)
					engine.ServeHTTP(w, r)
				}()
				tt.script(events, cancel)
				<-done

				// Assert
				m.assertExpectations(t)
				assert.Equal(t, tt.wantStatus, w.Code)
				for k, v := range tt.wantHeader {
					assert.Equal(t, v, w.Header().Get(k), k)
				}
				body := w.Body.String()
				tt.assertBody(t, w.Body.Bytes())
				assert.Equal(t, strings.Count(body, "\nevent: "), strings.Count(body, "\ndata: "), "one data line per frame")
				assert.Subset(t, w.flushed, framePrefixes(body), "flushed after each frame")
				assert.Equal(t, tt.wantClosed, closed)
				assert.Equal(t, tt.wantFirstFlush, w.flushed[:min(1, len(w.flushed))], "headers flushed before the first frame")
			})
		})
	}
}

// framePrefixes is the body as it stood after each frame or comment.
func framePrefixes(body string) []string {
	var prefixes []string
	for i := strings.Index(body, "\n\n"); i >= 0; {
		prefixes = append(prefixes, body[:i+2])
		next := strings.Index(body[i+2:], "\n\n")
		if next < 0 {
			break
		}
		i += 2 + next
	}
	return prefixes
}
