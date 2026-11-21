package telemetry

import (
	"net/http"
	"net/url"
	"time"

	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// newHTTPClient is the HTTP client every outside system is reached with: each request
// records a span and sends the trace context along (tracing.HTTPClient), and logs a
// debug line with its trace, method, URL, status and duration. It has no timeout of
// its own: the ctx of each request bounds it.
func newHTTPClient(logger *zap.Logger) *http.Client {
	return tracing.HTTPClient(&http.Client{Transport: &loggingTransport{next: http.DefaultTransport, logger: logger}})
}

// loggingTransport logs every request next carries. It sits inside the tracing
// transport, so the line carries the request's span.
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
