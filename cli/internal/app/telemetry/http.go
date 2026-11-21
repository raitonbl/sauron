package telemetry

import (
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// newTransport is the transport every outside system is reached with: each request
// records a span of tp and sends the trace context along, and logs a debug line with
// its trace, method, URL, status and duration.
func newTransport(logger *zap.Logger, tp trace.TracerProvider) http.RoundTripper {
	return tracing.HTTPTransport(&loggingTransport{next: http.DefaultTransport, logger: logger}, tp)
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
