package app

import "net/http"

// newHTTPClient is the client every outbound call is made with, over telemetry's
// transport. It has no timeout of its own: each request's ctx bounds it.
func newHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport}
}
