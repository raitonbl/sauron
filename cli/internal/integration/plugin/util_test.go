package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	goplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/protocol"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

var (
	errBoom    = errors.New("boom")
	errOther   = errors.New("other")
	errStalled = errors.New("stalled")
)

func newPool(t *testing.T, size int) pond.Pool {
	t.Helper()
	p := pond.NewPool(size)
	t.Cleanup(p.StopAndWait)
	return p
}

// await fails a launch that waits for one that cannot have started yet.
func await(ch <-chan struct{}) error {
	select {
	case <-ch:
		return nil
	case <-time.After(time.Second):
		return errStalled
	}
}

// registry is an extension with one operation, as a plugin author writes it. The
// operation's response may be a function of the request.
type registry struct {
	mock.Mock
}

// bothSides is the plugin's server glue and Sauron's client glue in one, for go-plugin's
// in-process connection, which serves and dispenses from the same plugin.
type bothSides struct {
	goplugin.NetRPCUnsupportedPlugin

	server goplugin.GRPCPlugin
	client extensionPlugin
}

func (b *bothSides) GRPCServer(broker *goplugin.GRPCBroker, s *grpc.Server) error {
	return b.server.GRPCServer(broker, s)
}

func (b *bothSides) GRPCClient(ctx context.Context, broker *goplugin.GRPCBroker, conn *grpc.ClientConn) (any, error) {
	return b.client.GRPCClient(ctx, broker, conn)
}

var testMetadata = extension.Metadata{Name: "registry", Description: "Checks images", Version: "0.3.1"}

func factoryOf(ext extension.Extension, capabilities ...extension.Capability) *MockBasedFactory {
	factory := &MockBasedFactory{}
	factory.On("Capabilities").Return(capabilities)
	factory.On("Metadata").Return(testMetadata)
	factory.On("Schema").Return(extension.Schema(nil))
	factory.On("New", mock.Anything, mock.Anything).Return(ext, nil).Maybe()
	return factory
}

func serve(t *testing.T, factory extension.Factory, relay telemetry.Relay, opts ...extension.Option) *extensionClient {
	t.Helper()
	server, err := extension.NewGRPCPlugin(factory, opts...)
	require.NoError(t, err)
	client, _ := goplugin.TestPluginGRPCConn(t, false, map[string]goplugin.Plugin{
		string(protocol.KindExtension): &bothSides{server: server, client: extensionPlugin{relay: relay}},
	})
	// Close asks the server to shut down (go-plugin's Shutdown RPC), which stops it.
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(string(protocol.KindExtension))
	require.NoError(t, err)
	c, ok := raw.(*extensionClient)
	require.True(t, ok)
	return c
}

type relayedSpans struct {
	mu    sync.Mutex
	spans []*tracepb.Span
}

func (r *relayedSpans) relay(_ context.Context, spans []*tracepb.ResourceSpans) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rs := range spans {
		for _, ss := range rs.GetScopeSpans() {
			r.spans = append(r.spans, ss.GetSpans()...)
		}
	}
	return nil
}

func (r *relayedSpans) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.spans))
	for _, s := range r.spans {
		names = append(names, s.GetName())
	}
	return names
}

func started(t *testing.T, exts map[string]*MockBasedExtension, launchErr map[string]error) *grpcRegistry {
	t.Helper()
	r := &grpcRegistry{plugins: map[string]declaredPlugin{}, pool: newPool(t, max(1, len(exts))), mask: &config.SecretMask{}, checkSettings: true}
	for alias := range exts {
		r.plugins[alias] = declaredPlugin{settings: settingsOf(alias).Settings}
	}
	r.launcher = func(alias, _ string) (pluginExtension, error) { return exts[alias], launchErr[alias] }
	return r
}

// vaultSchema holds one attribute of each kind, and an optional object with a required
// member and a required sensitive one.
var vaultSchema = extension.Schema{
	"name":    {Type: extension.TypeString},
	"retries": {Type: extension.TypeNumber},
	"verbose": {Type: extension.TypeBool},
	"hosts":   {Type: extension.TypeStringList},
	"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
		"url":   {Type: extension.TypeString, Required: true},
		"token": {Type: extension.TypeString, Required: true, Sensitive: true},
		"pin":   {Type: extension.TypeNumber, Sensitive: true},
	}},
}

// nameSchema is the schema of every plugin capableOf builds: settingsOf's.
var nameSchema = extension.Schema{"name": {Type: extension.TypeString}}

func settingsOf(name string) extension.Configuration {
	return extension.Configuration{Settings: map[string]any{"name": name}}
}

func configurable(name string, err error, patterns ...string) *MockBasedExtension {
	ext := capable(patterns...)
	ext.On("Configure", mock.Anything, settingsOf(name)).Return(err).Once()
	return ext
}

func capable(patterns ...string) *MockBasedExtension {
	exprs := make([]expression.Expression, 0, len(patterns))
	for _, p := range patterns {
		exprs = append(exprs, expression.MustParse(p))
	}
	return capableOf(exprs...)
}

func capableOf(exprs ...expression.Expression) *MockBasedExtension {
	ext := &MockBasedExtension{}
	capabilities := make([]extension.Capability, 0, len(exprs))
	for _, e := range exprs {
		capabilities = append(capabilities, extension.Capability{Expression: e, Operation: "/acme.v1.Service/" + e.Text})
	}
	ext.On("Capabilities", mock.Anything).Return(pluginCapabilities{sentences: capabilities, schema: nameSchema, metadata: testMetadata}, nil)
	ext.On("Close").Return(nil)
	return ext
}

func launched(alias string, ext pluginExtension, declaration, operation string) *grpcRegistry {
	return &grpcRegistry{launched: []launchedPlugin{{alias: alias, ext: ext, metadata: testMetadata, capabilities: []extension.Capability{
		{Expression: expression.MustParse(declaration), Operation: operation},
	}}}}
}

func write(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), perm))
}

func (r *registry) Close() error {
	return r.Called().Error(0)
}

func (r *registry) ImageShouldExist(ctx context.Context, req extension.Request) (extension.Response, error) {
	args := r.Called(ctx, req)
	if f, ok := args.Get(0).(func(extension.Request) extension.Response); ok {
		return f(req), args.Error(1)
	}
	resp, _ := args.Get(0).(extension.Response)
	return resp, args.Error(1)
}

func graph(cfg config.Configuration, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Supply(cfg, config.NewSecretMask(cfg), zap.NewNop()),
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Provide(func() telemetry.Relay { return nil }, fx.Annotate(func(lc fx.Lifecycle) pond.Pool {
			p := pond.NewPool(2)
			lc.Append(fx.StopHook(p.StopAndWait))
			return p
		}, fx.ResultTags(`name:"plugins"`))),
		NewFxOptions(),
		fx.Options(opts...),
	)
}

// callStep calls step as godog does, with t's context first, and returns what it returns.
func callStep(t *testing.T, step any, args ...any) (context.Context, error) {
	t.Helper()
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for _, a := range args {
		in = append(in, reflect.ValueOf(a))
	}
	out := reflect.ValueOf(step).Call(in)
	ctx, _ := out[0].Interface().(context.Context)
	err, _ := out[1].Interface().(error)
	return ctx, err
}
