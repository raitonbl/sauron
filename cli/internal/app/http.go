package app

import (
	"net/http"

	"go.uber.org/fx"
)

// newHTTPClient is the client every outbound call is made with, configured by each
// member of the graph's "http.client" group (none leaves it plain). It has no timeout
// of its own: each request's ctx bounds it.
func newHTTPClient(in struct {
	fx.In
	Options []func(*http.Client) `group:"http.client"`
}) *http.Client {
	c := &http.Client{}
	for _, configure := range in.Options {
		configure(c)
	}
	return c
}
