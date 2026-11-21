package builtin

import "net/http"

// newHTTPClient is the client every built-in provider reaches its system with, over
// telemetry's transport. It has no timeout of its own: each request's ctx bounds it.
func newHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport}
}
