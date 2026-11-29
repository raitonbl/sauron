package usecase

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/protocol"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

const deployerService = "acme.deployer.v1.DeployerService"

// refuse is the setting that makes the test plugin refuse its settings, with the
// setting's value as the error: a graph that must not configure the plugins sends it,
// so it fails to start if it ever does.
const refuse = "refuse"

// errConfigured is what validate's test plugin answers if it is ever configured.
var errConfigured = errors.New("validate must not configure the plugins")

// leak is the environment the test plugin fails to deploy to, with its auth settings in the error.
const leak = "leak"

// deployer is the test plugin's extension: its one sentence takes the custom
// placeholder {environment}.
type deployer struct {
	auth map[string]any
}

func (*deployer) Close() error { return nil }

func (d *deployer) Deploy(_ context.Context, _ extension.Request, environment string) (extension.Response, error) {
	if environment == leak {
		return extension.Response{}, fmt.Errorf("deploy with %v at %v: refused", d.auth["token"], d.auth["url"])
	}
	return extension.Response{}, nil
}

const (
	deployerName        = "deployer"
	deployerDescription = "Deploys to environments"
	deployerVersion     = "1.2.3"
)

type deployerFactory struct{}

func (deployerFactory) Metadata() extension.Metadata {
	return extension.Metadata{Name: deployerName, Description: deployerDescription, Version: deployerVersion}
}

func (deployerFactory) Capabilities() []extension.Capability {
	return []extension.Capability{{Expression: expression.MustParse(`deploy to "{environment}"`), Operation: "/" + deployerService + "/Deploy"}}
}

// Schema holds one attribute of each kind, refuse among them, and an optional object
// with a required sensitive member.
func (deployerFactory) Schema() extension.Schema {
	return extension.Schema{
		refuse:    {Type: extension.TypeString},
		"retries": {Type: extension.TypeNumber},
		"verbose": {Type: extension.TypeBool},
		"hosts":   {Type: extension.TypeStringList},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"url":   {Type: extension.TypeString, Required: true},
			"token": {Type: extension.TypeString, Required: true, Sensitive: true},
		}},
	}
}

func (deployerFactory) New(_ context.Context, c extension.Configuration) (extension.Extension, error) {
	if reason, ok := c.Settings[refuse]; ok {
		return nil, fmt.Errorf("%v", reason)
	}
	auth, _ := c.Settings["auth"].(map[string]any)
	return &deployer{auth: auth}, nil
}

// TestMain makes the test binary its own plugin: started by Sauron, it finds go-plugin's
// magic cookie and runs only TestServePlugin, so the plugin serves on a test's ctx.
func TestMain(m *testing.M) {
	if servingPlugin() {
		flag.Parse()
		_ = flag.Set("test.run", "^TestServePlugin$")
	}
	m.Run()
}

func servingPlugin() bool {
	return os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue
}

// TestServePlugin is the plugin process, which serves the deployer; it runs only there.
func TestServePlugin(t *testing.T) {
	if !servingPlugin() {
		t.Skip("only the plugin process serves")
	}
	_ = extension.Serve(t.Context(), deployerFactory{}, extension.WithService(deployerService, (*deployer)(nil)))
}
