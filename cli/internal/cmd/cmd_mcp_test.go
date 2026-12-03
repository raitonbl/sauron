package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestServeMCPWith(t *testing.T) {
	sauron := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, `{"version":"1.0.0"}`)
	}
	page := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html></html>")
	}
	tests := []struct {
		name     string
		listener http.HandlerFunc
		serveErr error
		stopErr  error
		wantMsg  string
		// Whether it served and then stopped the executions.
		wantServed bool
	}{
		{name: "a Sauron server on the port is a refusal", listener: sauron, wantMsg: "a Sauron server is running; connect your agent to http://127.0.0.1:<port>/mcp"},
		{name: "another program's 404 on the port serves", listener: http.NotFoundHandler().ServeHTTP, wantServed: true},
		{name: "another program's page on the port serves", listener: page, wantServed: true},
		{name: "nothing on the port serves", wantServed: true},
		{name: "a failed serve still stops the executions", serveErr: errBoom, wantMsg: "serve: boom", wantServed: true},
		{name: "a failed stop is returned", stopErr: errBoom, wantMsg: "shut down: boom", wantServed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			port := freePort(t)
			if tt.listener != nil {
				port = listen(t, tt.listener)
			}
			executions := &servicemock.MockBasedExecutionService{}
			if tt.wantServed {
				executions.On("Stop", mock.Anything).Return(tt.stopErr).Once()
			}
			served := false
			serve := func(context.Context) error {
				served = true
				return tt.serveErr
			}

			// Act
			err := serveMCPWith(t.Context(), port, &http.Client{}, executions, serve)

			// Assert
			executions.AssertExpectations(t)
			assert.Equal(t, tt.wantServed, served)
			if tt.wantMsg == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, strings.Replace(tt.wantMsg, "<port>", strconv.Itoa(port), 1))
		})
	}
}

// --port names the port checked for a server, over web.port.
func TestNewMCPRefusesWhileASauronServerAnswers(t *testing.T) {
	// Arrange
	port := listen(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{}`)
	})
	root := New(build.Name, build.Version, build.Hash)

	// Act
	r := executeWithErrOut(t, root, "mcp", "--config", writeConfig(t, specLocalRepository), "--port", strconv.Itoa(port))

	// Assert
	assert.EqualError(t, r.err, "a Sauron server is running; connect your agent to http://127.0.0.1:"+strconv.Itoa(port)+"/mcp")
	assert.Empty(t, r.out)
}

// The agent reads stdout as the protocol, so every line on it is a JSON-RPC message.
func TestNewMCPWritesOnlyTheProtocolToStdout(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_LOG_LEVEL", "debug")
	stdin, toCmd := io.Pipe()
	fromCmd, stdout := io.Pipe()
	root := New(build.Name, build.Version, build.Hash)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(io.Discard)
	// A free port, so that a Sauron server on the default one does not refuse the command.
	root.SetArgs([]string{"mcp", "--config", writeConfig(t, specLocalRepository), "--port", strconv.Itoa(freePort(t))})
	done := make(chan error, 1)
	go func() {
		err := root.ExecuteContext(t.Context())
		_ = stdout.Close()
		done <- err
	}()
	lines := bufio.NewScanner(fromCmd)
	lines.Buffer(nil, 1<<20)
	send := func(msg string) {
		_, err := io.WriteString(toCmd, msg+"\n")
		require.NoError(t, err)
	}
	// Reads up to the response with id, checking that every line before it is JSON-RPC.
	receive := func(id int) map[string]any {
		for lines.Scan() {
			var msg map[string]any
			require.NoError(t, json.Unmarshal(lines.Bytes(), &msg), "a line on stdout is not JSON: %q", lines.Text())
			require.Equal(t, "2.0", msg["jsonrpc"])
			if msg["id"] == float64(id) {
				return msg
			}
		}
		require.FailNow(t, "stdout ended before the response", "id %d: %v", id, lines.Err())
		return nil
	}

	// Act
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`)
	initialized := receive(1)
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := receive(2)
	require.NoError(t, toCmd.Close())
	err := <-done
	rest, readErr := io.ReadAll(fromCmd)

	// Assert
	assert.NotNil(t, initialized["result"])
	result, ok := tools["result"].(map[string]any)
	require.True(t, ok, "tools/list: %v", tools)
	assert.Len(t, result["tools"], 21)
	require.NoError(t, err, "a closed stdin is a normal end")
	require.NoError(t, readErr)
	assert.Empty(t, rest)
}

// A port of 127.0.0.1 on which nothing listens.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

// Serves h on a port of 127.0.0.1 for the test's life.
func listen(t *testing.T, h http.HandlerFunc) int {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().(*net.TCPAddr).Port
}
