package client

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		server     string
		wantServer string
		wantMsg    string
	}{
		{name: "127.0.0.1 with a port", server: "http://127.0.0.1:7878", wantServer: "http://127.0.0.1:7878"},
		{name: "localhost with a trailing slash", server: "http://localhost:7000/", wantServer: "http://localhost:7000"},
		{name: "another host", server: "http://example.com:7878", wantMsg: "Sauron answers only on"},
		{name: "https", server: "https://127.0.0.1:7878", wantMsg: "Sauron answers only on"},
		{name: "no port", server: "http://127.0.0.1", wantMsg: "Sauron answers only on"},
		{name: "a path", server: "http://127.0.0.1:7878/api", wantMsg: "Sauron answers only on"},
		{name: "credentials", server: "http://u:p@127.0.0.1:7878", wantMsg: "Sauron answers only on"},
		{name: "not a URL", server: "http://127.0.0.1:78 78", wantMsg: "is not a URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			c, err := New(&http.Client{}, tt.server)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantServer, c.Server())
		})
	}
}

func TestDefaultServer(t *testing.T) {
	assert.Equal(t, "http://127.0.0.1:7878", DefaultServer(7878))
}

func TestClientInfo(t *testing.T) {
	// Arrange
	var gotPath, gotAccept string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAccept = r.URL.Path, r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"2.0.0","home":"~/.sauron","repository":{"kind":"gitlab"},"engine":{"name":"ci","kind":"gitlab-ci"},"maximumConcurrency":8}`))
	})

	// Act
	info, err := c.Info(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/info", gotPath)
	assert.Equal(t, "application/json", gotAccept)
	assert.Equal(t, "2.0.0", info.Version)
	assert.Equal(t, "gitlab-ci", info.Engine.Kind)
	assert.Equal(t, 8, info.MaximumConcurrency)
}

func TestClientDo(t *testing.T) {
	tests := []struct {
		name      string
		handler   http.HandlerFunc
		body      any
		wantBody  string
		wantTotal int
		check     func(t *testing.T, err error)
	}{
		{
			name: "a page carries its total",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Total-Count", "12")
				_, _ = w.Write([]byte(`[]`))
			},
			wantBody: `[]`, wantTotal: 12,
		},
		{
			name: "a body is sent as JSON",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Content-Type") != "application/json" {
					w.WriteHeader(http.StatusUnsupportedMediaType)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			},
			body: map[string]string{"state": "CANCELLING"},
		},
		{
			name: "a refusal is an APIError with its detail",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"NOT_FOUND","reason":"no execution named x","detail":[{"field":"name","code":"NOT_FOUND","reason":"unknown"}]}`))
			},
			check: func(t *testing.T, err error) {
				var refused *APIError
				require.ErrorAs(t, err, &refused)
				assert.True(t, refused.NotFound())
				assert.Equal(t, "no execution named x\n  name: unknown", refused.Error())
			},
		},
		{
			name: "a refusal with no Error body keeps its status",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
			},
			check: func(t *testing.T, err error) {
				assert.EqualError(t, err, "the server answered 502 Bad Gateway")
			},
		},
		{
			name: "an answer that is not JSON is not Sauron",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<html></html>`))
			},
			check: func(t *testing.T, err error) {
				var unreachable *UnreachableError
				require.ErrorAs(t, err, &unreachable)
				assert.ErrorIs(t, err, errNotSauron)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newTestClient(t, tt.handler)
			method := http.MethodGet
			if tt.body != nil {
				method = http.MethodPatch
			}

			// Act
			resp, err := c.Do(t.Context(), method, "/execution/x", url.Values{"project": {"p"}}, tt.body)

			// Assert
			if tt.check != nil {
				tt.check(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantBody, string(resp.Body))
			assert.Equal(t, tt.wantTotal, resp.Total)
		})
	}
}

func TestClientUnreachable(t *testing.T) {
	// Arrange
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	c, err := New(&http.Client{}, "http://"+addr)
	require.NoError(t, err)

	// Act
	_, err = c.Info(t.Context())

	// Assert
	var unreachable *UnreachableError
	require.ErrorAs(t, err, &unreachable)
	assert.Contains(t, err.Error(), "cannot reach Sauron at http://"+addr+" (")
	assert.Contains(t, err.Error(), "Start it with \"sauron serve\", or point at another one with --server.")
	assert.False(t, c.Answers(t.Context()))
}

func TestClientAnswers(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    bool
	}{
		{name: "Sauron", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"2.0.0"}`))
		}, want: true},
		{name: "another server", handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(`hello`))
		}},
		{name: "a refusal", handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newTestClient(t, tt.handler)

			// Act
			got := c.Answers(t.Context())

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(srv.Client(), srv.URL)
	require.NoError(t, err)
	return c
}
