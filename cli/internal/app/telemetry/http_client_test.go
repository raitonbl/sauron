package telemetry

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// roundTripper answers every request with its response and error.
type roundTripper struct {
	resp *http.Response
	err  error
}

func (r roundTripper) RoundTrip(*http.Request) (*http.Response, error) { return r.resp, r.err }

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestNewHTTPClientOption(t *testing.T) {
	tests := []struct {
		name string
		next http.RoundTripper
	}{
		{name: "wraps the default transport when the client has none"},
		{name: "wraps the client's transport", next: roundTripper{resp: &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			core, logs := observer.New(zapcore.DebugLevel)
			c := &http.Client{Transport: tt.next}

			// Act
			newHTTPClientOption(zap.New(core), tp).Option(c)

			// Assert
			require.IsType(t, &otelhttp.Transport{}, c.Transport, "every request records a span")
			if tt.next == nil {
				return
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://gitlab.local/api/v4/projects", http.NoBody)
			require.NoError(t, err)
			resp, err := c.Transport.RoundTrip(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			require.Len(t, recorder.Ended(), 1, "the span is the injected provider's")
			require.Equal(t, 1, logs.Len(), "the request reached the client's transport through the logger")
			assert.Equal(t, recorder.Ended()[0].SpanContext().TraceID().String(), logs.All()[0].ContextMap()["trace.id"], "logged inside the span")
		})
	}
}

func TestLoggingTransportRoundTrip(t *testing.T) {
	errDial := errors.New("connection refused")
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	tests := []struct {
		name       string
		ctx        func(context.Context) context.Context
		next       roundTripper
		wantMsg    string
		wantFields map[string]any
		wantErr    error
	}{
		{
			name:       "a response",
			next:       roundTripper{resp: &http.Response{StatusCode: http.StatusCreated}},
			wantMsg:    "http request",
			wantFields: map[string]any{"http.request.method": "POST", "url.full": "https://gitlab.local/api/v4/projects", "http.response.status_code": int64(http.StatusCreated)},
		},
		{
			name:       "a failure",
			next:       roundTripper{err: errDial},
			wantMsg:    "http request failed",
			wantFields: map[string]any{"http.request.method": "POST", "error": errDial.Error()},
			wantErr:    errDial,
		},
		{
			name:       "inside a span",
			ctx:        func(ctx context.Context) context.Context { return trace.ContextWithSpanContext(ctx, sc) },
			next:       roundTripper{resp: &http.Response{StatusCode: http.StatusOK}},
			wantMsg:    "http request",
			wantFields: map[string]any{"trace.id": sc.TraceID().String(), "span.id": sc.SpanID().String()},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(zapcore.DebugLevel)
			transport := &loggingTransport{next: tt.next, logger: zap.New(core)}
			ctx := t.Context()
			if tt.ctx != nil {
				ctx = tt.ctx(ctx)
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://user:secret@gitlab.local/api/v4/projects?private_token=t", http.NoBody)
			require.NoError(t, err)

			// Act
			resp, err := transport.RoundTrip(req)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Same(t, tt.next.resp, resp)
			}
			require.Equal(t, 1, logs.Len())
			entry := logs.All()[0]
			assert.Equal(t, zapcore.DebugLevel, entry.Level)
			assert.Equal(t, tt.wantMsg, entry.Message)
			fields := entry.ContextMap()
			for k, v := range tt.wantFields {
				assert.Equal(t, v, fields[k], k)
			}
			assert.NotContains(t, fields["url.full"], "secret", "no credentials")
			assert.NotContains(t, fields["url.full"], "private_token", "no query")
		})
	}
}

func TestHTTPTransport(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	var traceparent string
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		traceparent = req.Header.Get("traceparent")
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
	})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://gitlab.local/api/v4/projects", nil)
	require.NoError(t, err)

	// Act
	resp, err := httpTransport(next, tp).RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	// Assert
	require.Len(t, recorder.Ended(), 1, "the span is tp's")
	assert.Contains(t, traceparent, recorder.Ended()[0].SpanContext().TraceID().String(), "the trace context is sent")
}
