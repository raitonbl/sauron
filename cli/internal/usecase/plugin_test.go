package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

const deployerService = "acme.deployer.v1.DeployerService"

// refuse is the setting that makes the test plugin refuse its settings, with the
// setting's value as the error: a graph that must not configure the plugins sends it,
// so it fails to start if it ever does.
const refuse = "refuse"

// errConfigured is what validate's test plugin answers if it is ever configured.
var errConfigured = errors.New("validate must not configure the plugins")

// deployer is the test plugin's extension: its one sentence takes the custom
// placeholder {environment}.
type deployer struct{}

func (*deployer) Close() error { return nil }

func (*deployer) Deploy(context.Context, extension.Request, string) (extension.Response, error) {
	return extension.Response{}, nil
}

type deployerFactory struct{}

func (deployerFactory) Capabilities() []extension.Capability {
	return []extension.Capability{{Expression: expression.MustParse(`deploy to "{environment}"`), Operation: "/" + deployerService + "/Deploy"}}
}

func (deployerFactory) New(_ context.Context, c extension.Configuration) (extension.Extension, error) {
	if reason, ok := c.Settings[refuse]; ok {
		return nil, fmt.Errorf("%v", reason)
	}
	return &deployer{}, nil
}

// TestMain makes the test binary a plugin: started by Sauron, it finds go-plugin's
// magic cookie and serves the deployer instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue {
		_ = extension.Serve(context.Background(), deployerFactory{}, extension.WithService(deployerService, (*deployer)(nil)))
		return
	}
	m.Run()
}
