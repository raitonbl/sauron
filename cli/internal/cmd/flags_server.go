package cmd

import (
	"net/http"

	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

// --server: the running Sauron a command asks.
type serverFlags struct {
	server string
}

func (f *serverFlags) bind(flags *pflag.FlagSet) {
	flags.StringVar(&f.server, "server", "", "a running Sauron to ask, http://127.0.0.1:<port> or http://localhost:<port> (default: on 127.0.0.1, the port of web.port)")
}

// The address --server names, else the configuration's port on 127.0.0.1.
func (f serverFlags) address(cfg config.Configuration) string {
	if f.server != "" {
		return f.server
	}
	return client.DefaultServer(cfg.Web.Port)
}

// Refuses, before any graph, an address Sauron never answers on: a usage error.
func (f serverFlags) check(cfg config.Configuration) error {
	_, err := client.New(nil, f.address(cfg))
	return err
}

func (f serverFlags) client(httpClient *http.Client, cfg config.Configuration) (*client.Client, error) {
	return client.New(httpClient, f.address(cfg))
}
