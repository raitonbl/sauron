package telemetry

import (
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// newHTTPClientOption joins the graph's "http.client" group: it wraps a client's
// transport so each request records a span of tp, sends the trace context along, and
// logs a debug line with its trace, method, URL, status and duration. Logging sits
// inside tracing, so the line carries the request's span.
func newHTTPClientOption(logger *zap.Logger, tp trace.TracerProvider) struct {
	fx.Out
	Option func(*http.Client) `group:"http.client"`
} {
	return struct {
		fx.Out
		Option func(*http.Client) `group:"http.client"`
	}{Option: func(c *http.Client) {
		next := c.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		c.Transport = tracing.HTTPTransport(&loggingTransport{next: next, logger: logger}, tp)
	}}
}

// loggingTransport logs every request next carries.
type loggingTransport struct {
	next   http.RoundTripper
	logger *zap.Logger
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	log := WithTrace(req.Context(), t.logger).With(
		zap.String("http.request.method", req.Method),
		zap.String("url.full", redact(req.URL)),
		zap.Duration("event.duration", time.Since(start)),
	)
	if err != nil {
		log.Debug("http request failed", zap.Error(err))
		return nil, err //nolint:wrapcheck // a transport hands back its own error
	}
	log.Debug("http request", zap.Int("http.response.status_code", resp.StatusCode))
	return resp, nil
}

// redact is u without its credentials and query, which may carry secrets.
func redact(u *url.URL) string {
	c := *u
	c.User, c.RawQuery, c.ForceQuery = nil, "", false
	return c.String()
}
