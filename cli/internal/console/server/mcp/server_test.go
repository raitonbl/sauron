package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func TestServerListsTheTools(t *testing.T) {
	// Arrange
	session := connect(t, newTestParams(), nil)

	// Act
	res, err := session.ListTools(t.Context(), nil)

	// Assert
	require.NoError(t, err)
	got, err := json.MarshalIndent(res.Tools, "", "  ")
	require.NoError(t, err)
	assertGolden(t, "tools.json", append(got, '\n'))
}

func TestHandler(t *testing.T) {
	const toolsList = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	tests := []struct {
		name            string
		method          string
		body            string
		wantStatus      int
		wantAllow       string
		wantContentType string
		wantBody        string
	}{
		{name: "GET is refused", method: http.MethodGet, wantStatus: http.StatusMethodNotAllowed, wantAllow: http.MethodPost},
		{name: "DELETE is refused", method: http.MethodDelete, wantStatus: http.StatusMethodNotAllowed, wantAllow: http.MethodPost},
		{
			name: "a tools/list POST is answered as an event stream", method: http.MethodPost, body: toolsList,
			wantStatus: http.StatusOK, wantContentType: "text/event-stream", wantBody: `"name":"wait_execution"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(newServer(newTestParams()).Handler())
			t.Cleanup(srv.Close)
			req, err := http.NewRequestWithContext(t.Context(), tt.method, srv.URL, strings.NewReader(tt.body))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")

			// Act
			resp, err := srv.Client().Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(resp.Body)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			assert.Equal(t, tt.wantAllow, resp.Header.Get("Allow"))
			assert.Contains(t, resp.Header.Get("Content-Type"), tt.wantContentType)
			assert.Contains(t, string(body), tt.wantBody)
		})
	}
}

func TestServerServesOneServerOnBothTransports(t *testing.T) {
	// Arrange
	in := newTestParams()
	info := usecasemock.MockBasedUseCase[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult]{}
	info.On("Execute", mock.Anything, consoleusecase.GetInfoRequest{}).Return(&consoleusecase.Info{Version: "1.0.0", Home: "/home"}, nil).Twice()
	in.Info = &info
	s := newServer(in)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	stdio := serveStdio(t, s)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	transports := []mcp.Transport{&mcp.StreamableClientTransport{Endpoint: srv.URL}, stdio}

	for _, transport := range transports {
		session, err := client.Connect(t.Context(), transport, nil)
		require.NoError(t, err)

		// Act
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_info"})

		// Assert
		require.NoError(t, err)
		assert.False(t, res.IsError)
		assert.Contains(t, textOf(t, res), `"home":"/home"`)
		require.NoError(t, session.Close())
	}
	info.AssertExpectations(t)
}

func TestServeStdio(t *testing.T) {
	tests := []struct {
		name    string
		end     func(cancel context.CancelFunc, stdin io.Closer)
		wantErr error
	}{
		{name: "the end of its input is a normal end", end: func(_ context.CancelFunc, stdin io.Closer) { _ = stdin.Close() }},
		{name: "the end of ctx ends it with its input still open", end: func(cancel context.CancelFunc, _ io.Closer) { cancel() }, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stdin, stdinWriter := io.Pipe()
			done := make(chan error, 1)
			go func() { done <- newServer(newTestParams()).ServeStdio(ctx, stdin, io.Discard) }()

			// Act
			tt.end(cancel, stdinWriter)

			// Assert
			select {
			case err := <-done:
				assert.ErrorIs(t, err, tt.wantErr)
			case <-time.After(5 * time.Second):
				t.Fatal("ServeStdio did not return")
			}
		})
	}
}

// Runs s.ServeStdio over pipes for the test's life; the returned transport is its client's end.
func serveStdio(t *testing.T, s *Server) mcp.Transport {
	t.Helper()
	stdin, toServer := io.Pipe()
	fromServer, stdout := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.ServeStdio(context.WithoutCancel(t.Context()), stdin, stdout) }()
	t.Cleanup(func() {
		_ = toServer.Close()
		assert.NoError(t, <-done)
		_ = stdout.Close()
	})
	return &mcp.IOTransport{Reader: fromServer, Writer: toServer}
}
