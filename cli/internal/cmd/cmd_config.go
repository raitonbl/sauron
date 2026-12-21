package cmd

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func newConfigCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Show what this Sauron was started with",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(newConfigViewCmd(build))
	return c
}

func newConfigViewCmd(build config.BuildInfo) *cobra.Command {
	var flags readFlags
	formats := []components.Format{components.FormatTable, components.FormatJSON, components.FormatYAML}
	c := &cobra.Command{
		Use:   "view",
		Short: "Print the configuration of the running Sauron, else of this machine, one key per line; a secret shows no value",
		Long: "Print the configuration of the running Sauron, one key per line, as the web app's Configuration page shows it.\n\n" +
			"When no Sauron answers, it prints the configuration this machine loads, and says so on the error output. " +
			"A secret key shows <sensitive>, never its value.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runRead(&flags, c, build, formats, func(d configDeps) *http.Client { return d.Client }, func(ctx context.Context, r *reader, d configDeps) error {
				return configView(ctx, r, d.Configuration)
			})
		},
	}
	flags.bind(c, build, formats...)
	return c
}

type configDeps struct {
	fx.In
	Client        *http.Client
	Configuration appusecase.UseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]
}

// The server's entries, or, when no server answers, those local gives for the configuration this command loaded; a
// note on the error output says so.
func configView(ctx context.Context, r *reader, local appusecase.UseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]) error {
	entries, err := r.client.Configuration(ctx)
	if unreachable := new(client.UnreachableError); errors.As(err, &unreachable) {
		if _, err := fmt.Fprintf(r.errOut, "No Sauron answers at %s: this is the configuration this machine loads.\n", r.client.Server()); err != nil {
			return asErrored(fmt.Errorf("print: %w", err))
		}
		entries, err = localEntries(ctx, local)
	}
	if err != nil {
		return err
	}
	if r.format != components.FormatTable {
		return r.check(components.WriteList(r.out, r.format, raws(entries)))
	}
	settings := make([]client.SettingEntry, len(entries))
	for i, e := range entries {
		settings[i] = e.Value
	}
	return r.check(settingsTable(settings).Write(r.out, false))
}

// The entries the web API would answer, from the use case it calls, so both print the same masked keys.
func localEntries(ctx context.Context, uc appusecase.UseCase[consoleusecase.GetConfigurationRequest, *consoleusecase.GetConfigurationResult]) ([]client.Item[client.SettingEntry], error) {
	page, err := uc.Execute(ctx, consoleusecase.GetConfigurationRequest{})
	if err != nil {
		return nil, err
	}
	out := make([]client.Item[client.SettingEntry], len(page.Items))
	for i, e := range page.Items {
		raw, err := json.Marshal(e)
		if err != nil {
			return nil, fmt.Errorf("configuration: %w", err)
		}
		out[i] = client.Item[client.SettingEntry]{Raw: jsontext.Value(raw), Value: client.SettingEntry{Key: e.Key, Value: e.Value, Sensitive: e.Sensitive}}
	}
	return out, nil
}
