package telemetry

import (
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/plugin-sdk/protocol"
)

type loggingTransport struct {
	next   http.RoundTripper
	logger *zap.Logger
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	log := WithTrace(req.Context(), t.logger).With(
		zap.String("http.request.method", req.Method),
		zap.String("url.full", t.redact(req.URL)),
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
func (t *loggingTransport) redact(u *url.URL) string {
	c := *u
	c.User, c.RawQuery, c.ForceQuery = nil, "", false
	return c.String()
}

// Logging sits inside tracing, so the debug line carries the request's span.
func HTTPTransport(next http.RoundTripper, logger *zap.Logger, tp trace.TracerProvider) http.RoundTripper {
	return otelhttp.NewTransport(&loggingTransport{next: next, logger: logger}, otelhttp.WithTracerProvider(tp), otelhttp.WithPropagators(protocol.Propagator()))
}
