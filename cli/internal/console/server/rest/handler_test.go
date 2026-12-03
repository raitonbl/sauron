package rest

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
)

type handleRequest struct{ N int }

type badJSON struct{}

func (badJSON) MarshalJSON() ([]byte, error) { return nil, errors.New("leaks s3cret") }

type handleResult struct {
	V       string `json:"v"`
	EventID string `json:"-"`
	Bad     any    `json:"bad,omitzero"`
}

func TestHandle(t *testing.T) {
	decoded := func(c *gin.Context) (handleRequest, error) { return handleRequest{N: 1}, nil }
	eventID := func(o handleResult) string { return o.EventID }
	mask := func(s string) string { return strings.ReplaceAll(s, "s3cret", "***") }
	tests := []struct {
		name        string
		decode      decoder[handleRequest]
		respond     responder[*handleResult]
		out         *handleResult
		err         error
		wantCalls   int
		wantStatus  int
		wantBody    string
		wantEventID []string
	}{
		{
			name: "the result goes to the responder", decode: decoded, respond: respondJSON[*handleResult],
			out: &handleResult{V: "a", EventID: "01JE"}, wantCalls: 1, wantStatus: http.StatusOK, wantBody: `{"v":"a"}`,
		},
		{
			name: "the event id is a header", decode: decoded, respond: respondView(func(_ *gin.Context, o handleResult) handleResult { return o }, eventID),
			out: &handleResult{V: "a", EventID: "01JE"}, wantCalls: 1, wantStatus: http.StatusOK, wantBody: `{"v":"a"}`, wantEventID: []string{"01JE"},
		},
		{
			name: "an empty event id is no header", decode: decoded, respond: respondView(func(_ *gin.Context, o handleResult) handleResult { return o }, eventID),
			out: &handleResult{V: "a"}, wantCalls: 1, wantStatus: http.StatusOK, wantBody: `{"v":"a"}`,
		},
		{
			name: "no content", decode: decoded, respond: respondNoContent[*handleResult](),
			out: &handleResult{V: "a"}, wantCalls: 1, wantStatus: http.StatusNoContent,
		},
		{
			name: "a decoder error never reaches the use case", respond: respondJSON[*handleResult],
			decode:     func(c *gin.Context) (handleRequest, error) { return handleRequest{}, invalidBody("bad", "") },
			wantStatus: http.StatusBadRequest, wantBody: `{"code":"INVALID_BODY","reason":"bad"}`,
		},
		{
			name: "a use-case error keeps its status", decode: decoded, respond: respondJSON[*handleResult],
			err:       &appusecase.Error{Kind: appusecase.ErrorKindNotFound, Code: appusecase.CodeNotFound, Reason: "no such execution"},
			wantCalls: 1, wantStatus: http.StatusNotFound, wantBody: `{"code":"NOT_FOUND","reason":"no such execution"}`,
		},
		{
			name: "a plain error is a masked 500", decode: decoded, respond: respondJSON[*handleResult],
			err:       errors.New("boom s3cret"),
			wantCalls: 1, wantStatus: http.StatusInternalServerError, wantBody: `{"code":"INTERNAL","reason":"an internal error occurred","message":"boom ***"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			w := httptest.NewRecorder()
			uc := &usecasemock.MockBasedUseCase[handleRequest, *handleResult]{}
			uc.On("Execute", mock.MatchedBy(func(ctx any) bool { return ctx == r.Context() }), handleRequest{N: 1}).
				Return(tt.out, tt.err).Maybe()
			engine := gin.New()
			engine.Use(WriteErrors(mask))
			engine.GET("/", handle(uc, tt.decode, tt.respond))

			// Act
			engine.ServeHTTP(w, r)

			// Assert
			uc.AssertNumberOfCalls(t, "Execute", tt.wantCalls)
			require.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantEventID, w.Header().Values("X-Event-Id"))
			if tt.wantBody == "" {
				assert.Empty(t, w.Body.String())
				return
			}
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}
}

// The encoder's wording belongs to the standard library, so only the envelope and the mask are asserted.
func TestHandleEncodeError(t *testing.T) {
	// Arrange
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	uc := &usecasemock.MockBasedUseCase[handleRequest, *handleResult]{}
	uc.On("Execute", mock.Anything, handleRequest{N: 1}).Return(&handleResult{V: "a", EventID: "01JE", Bad: badJSON{}}, nil)
	decode := func(c *gin.Context) (handleRequest, error) { return handleRequest{N: 1}, nil }
	mask := func(s string) string { return strings.ReplaceAll(s, "s3cret", "***") }
	engine := gin.New()
	engine.Use(WriteErrors(mask))
	engine.GET("/", handle(uc, decode, respondView(func(_ *gin.Context, o handleResult) handleResult { return o }, func(o handleResult) string { return o.EventID })))

	// Act
	engine.ServeHTTP(w, r)

	// Assert
	require.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Empty(t, w.Header().Values("X-Event-Id"))
	var body struct {
		Code    string `json:"code"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "INTERNAL", body.Code)
	assert.Equal(t, "an internal error occurred", body.Reason)
	assert.True(t, strings.HasPrefix(body.Message, "rest: encode: json:"), body.Message)
	assert.Contains(t, body.Message, "***")
	assert.NotContains(t, body.Message, "s3cret")
}
