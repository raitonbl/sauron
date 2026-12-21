package cmd

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

func TestNewVersionCmd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/info" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"2.0.0","hash":"def","home":"/h","repository":{},"engine":{},"maximumConcurrency":1}`))
	}))
	t.Cleanup(srv.Close)
	tests := []struct {
		name     string
		args     func(t *testing.T) []string
		want     string
		wantMsg  string
		wantKind Kind
	}{
		{
			name: "the client and the server that answers",
			args: func(*testing.T) []string { return []string{"--server", srv.URL} },
			want: "Client:  1.0.0-SNAPSHOT (abc)\nServer:  2.0.0 (def)  " + srv.URL + "\n",
		},
		{
			name: "a server that does not answer is <none>",
			args: func(t *testing.T) []string {
				return []string{"--server", "http://127.0.0.1:" + strconv.Itoa(freePort(t))}
			},
			want: "Client:  1.0.0-SNAPSHOT (abc)\nServer:  <none>  cannot reach http://127.0.0.1:",
		},
		{
			name: "a configuration that does not load is <none>",
			args: func(t *testing.T) []string {
				return []string{"--config", filepath.Join(t.TempDir(), "absent.yaml")}
			},
			want: "Client:  1.0.0-SNAPSHOT (abc)\nServer:  <none>  config: read ",
		},
		{
			name:     "an address Sauron never answers on",
			args:     func(*testing.T) []string { return []string{"--server", "http://example.com:7878"} },
			wantMsg:  "Sauron answers only on",
			wantKind: KindUsage,
		},
		{name: "takes no argument", args: func(*testing.T) []string { return []string{"extra"} }, wantMsg: `unknown command "extra"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_HOME", t.TempDir())
			c := newVersionCmd(build)

			// Act
			out, err := executeCommand(t, c, tt.args(t)...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, tt.wantKind, KindOf(err))
				return
			}
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(out, tt.want), out)
		})
	}
}

func TestPrintVersion(t *testing.T) {
	// Arrange
	out, _ := newWriter(t, errWrite)

	// Act
	err := printVersion(out, "Client:", "1.0.0", "")

	// Assert
	require.ErrorIs(t, err, errWrite)
	assert.Equal(t, KindErrored, KindOf(err))
}

func TestVersionWithReachesTheInfoRoute(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"2.0.0"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(srv.Client(), srv.URL)
	require.NoError(t, err)
	var out strings.Builder

	// Act
	err = versionWith(t.Context(), &out, c)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "Server:  2.0.0  "+srv.URL+"\n", out.String())
}
