package plugin

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/protocol"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

// secretEnv is set in the tests' environment; the plugin process must not see it.
const secretEnv = "SAURON_TEST_SECRET"

// otelEnv is an OTEL_* variable set in the tests' environment; the plugin must not see
// it either: its spans go to Sauron's relay.
const otelEnv = "OTEL_EXPORTER_OTLP_HEADERS"

// stderrLine is what the plugin process writes on stderr before it serves, as a plugin's
// logger would.
const stderrLine = `{"@level":"warn","@message":"spike","@timestamp":"2026-11-25T10:00:00.000000Z","trace.id":"0af7651916cd43dd8448eb211c80319c","image":"nginx"}`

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

func TestServePlugin(t *testing.T) {
	if !servingPlugin() {
		t.Skip("only the plugin process serves")
	}
	_, _ = fmt.Fprintln(os.Stderr, stderrLine)
	_ = extension.Serve(t.Context(), servedFactory(), extension.WithService(registryService, (*registry)(nil)))
}

// servedSchema is the schema of servedFactory's settings.
var servedSchema = extension.Schema{"url": {Type: extension.TypeString, Description: "The registry."}}

// servedFactory declares one sentence, accepts settings with a url and rejects the
// rest. Its operation logs with the SDK's logger and reports, as the "secret" value,
// what the plugin process sees of secretEnv.
func servedFactory() extension.Factory {
	ext := &registry{}
	ext.On("ImageShouldExist", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		ctx, _ := args.Get(0).(context.Context)
		extension.Logger(ctx).Info("checking the image", "image", "nginx")
	}).Return(func(extension.Request) extension.Response {
		secret, ok := os.LookupEnv(secretEnv)
		return extension.Response{Changes: []extension.Change{
			{Key: "secret", Value: secret, Action: extension.ActionSet},
			{Key: "seen", Value: ok, Action: extension.ActionSet},
			{Key: "otel", Value: os.Getenv(otelEnv), Action: extension.ActionSet},
		}}
	}, nil)
	ext.On("Close").Return(nil)
	factory := &MockBasedFactory{}
	factory.On("Capabilities").Return([]extension.Capability{{Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath}})
	factory.On("Metadata").Return(testMetadata)
	factory.On("Schema").Return(servedSchema)
	factory.On("New", mock.Anything, mock.MatchedBy(func(c extension.Configuration) bool { return c.Settings["url"] != nil })).Return(ext, nil)
	factory.On("New", mock.Anything, mock.Anything).Return(nil, &extension.SettingError{Key: "url", Err: errors.New("required")})
	return factory
}

func TestLauncher(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name string
		path string
		// hostVersion, when set, is the protocol version this process speaks; the plugin
		// keeps the SDK's.
		hostVersion uint
		wantMsg     string
	}{
		{name: "a plugin, which declares its sentences, its schema and its metadata and refuses operations before Configure", path: self},
		{name: "no such binary", path: filepath.Join(t.TempDir(), "missing"), wantMsg: "plugin: start"},
		{
			name:        "a host of another protocol version, refused at handshake",
			path:        self,
			hostVersion: 2,
			wantMsg:     "Plugin version: 1, Client versions: [2]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			if tt.hostVersion != 0 {
				saved := protocol.Handshake
				t.Cleanup(func() { protocol.Handshake = saved })
				protocol.Handshake.ProtocolVersion = tt.hostVersion
			}
			launch := newLauncher(hclog.NewNullLogger(), nil, noop.NewTracerProvider())

			// Act
			ext, err := launch("registry", tt.path)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })
			capabilities, err := ext.Capabilities(t.Context())
			require.NoError(t, err)
			assert.Equal(t, pluginCapabilities{
				sentences: []extension.Capability{{Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath}},
				schema:    servedSchema,
				metadata:  testMetadata,
			}, capabilities)
			_, err = ext.Execute(t.Context(), extension.Request{Method: imagePath})
			assert.Equal(t, codes.FailedPrecondition, status.Code(errors.Unwrap(err)))
		})
	}
}

func TestLauncherThenConfigure(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name    string
		cfg     extension.Configuration
		wantKey string
	}{
		{name: "settings the plugin accepts", cfg: extension.Configuration{Settings: map[string]any{"url": "https://nexus.local"}}},
		{name: "settings the plugin rejects", cfg: extension.Configuration{Settings: map[string]any{}}, wantKey: "url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(secretEnv, "token")
			t.Setenv(otelEnv, "authorization=secret")
			relayed := &relayedSpans{}
			ext, err := newLauncher(hclog.NewNullLogger(), relayed.relay, noop.NewTracerProvider())("registry", self)
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })

			// Act
			err = ext.Configure(t.Context(), tt.cfg)

			// Assert
			if tt.wantKey != "" {
				var setting *extension.SettingError
				if assert.ErrorAs(t, err, &setting) {
					assert.Equal(t, tt.wantKey, setting.Key)
				}
				return
			}
			require.NoError(t, err)
			resp, err := ext.Execute(t.Context(), extension.Request{Method: imagePath})
			require.NoError(t, err)
			assert.Equal(t, []extension.Change{
				{Key: "secret", Value: "", Action: extension.ActionSet},
				{Key: "seen", Value: false, Action: extension.ActionSet},
				{Key: "otel", Value: "", Action: extension.ActionSet},
			}, resp.Changes, "the plugin inherits nothing of Sauron's environment")
			// otelgrpc ends the plugin's server span after the response is sent.
			assert.Eventually(t, func() bool { return slices.Contains(relayed.names(), strings.TrimPrefix(imagePath, "/")) },
				5*time.Second, 10*time.Millisecond, "the plugin's spans reach Sauron's relay")
		})
	}
}

func TestLauncherPluginLogsCarryTheTrace(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name           string
		tracerProvider func(t *testing.T) trace.TracerProvider
		wantTrace      bool
	}{
		{
			name: "a span of Sauron's",
			tracerProvider: func(t *testing.T) trace.TracerProvider {
				tp := sdktrace.NewTracerProvider()
				t.Cleanup(func() { _ = tp.Shutdown(context.WithoutCancel(t.Context())) })
				return tp
			},
			wantTrace: true,
		},
		{
			name:           "no traces",
			tracerProvider: func(*testing.T) trace.TracerProvider { return noop.NewTracerProvider() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(zapcore.DebugLevel)
			tp := tt.tracerProvider(t)
			ext, err := newLauncher(newHCLogger(zap.New(core), &config.SecretMask{}), nil, tp)("registry", self)
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })
			require.NoError(t, ext.Configure(t.Context(), extension.Configuration{Settings: map[string]any{"url": "https://nexus.local"}}))
			ctx, span := tp.Tracer("test").Start(t.Context(), "scenario")
			defer span.End()

			// Act
			_, err = ext.Execute(ctx, extension.Request{Method: imagePath})

			// Assert
			require.NoError(t, err)
			var entry observer.LoggedEntry
			require.Eventually(t, func() bool {
				found := logs.FilterMessage("checking the image").All()
				if len(found) == 0 {
					return false
				}
				entry = found[0]
				return true
			}, 5*time.Second, 10*time.Millisecond, "the plugin's line is an entry of its own message")
			fields := entry.ContextMap()
			assert.Equal(t, zapcore.InfoLevel, entry.Level)
			assert.Equal(t, "plugin.registry."+filepath.Base(self), entry.LoggerName)
			assert.Equal(t, "nginx", fields["image"])
			if !tt.wantTrace {
				assert.NotContains(t, fields, "trace.id")
				return
			}
			assert.Equal(t, span.SpanContext().TraceID().String(), fields["trace.id"])
			assert.Regexp(t, `^[0-9a-f]{16}$`, fields["span.id"])
		})
	}
}
