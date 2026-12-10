package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

const Path = "/mcp"

const cancelling executionusecase.ExecutionState = "CANCELLING"

const instructions = `Sauron runs Gherkin feature files against real repositories and CI pipelines.
A local project's path is the folder where you write its .feature files, directly in it or one folder down. A Git project's path is Sauron's clone: edit your own checkout, push, then call fetch_project.
fetch_project and update_project hard-reset that clone.
remove_project, remove_project_preset, delete_execution and cancel_execution act at once, with no confirmation.`

type Server struct {
	sdk     *mcp.Server
	handler http.Handler
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

// Serves one client on in and out until in ends, which is a normal end, or ctx ends. in is never closed: it is the
// process's standard input.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	err := s.sdk.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}})
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	return fmt.Errorf("stdio: %w", err)
}

// Stateless: each POST is a session of its own, so the server can ask the client nothing. PropagateRequestCancellation
// ends a tool call with its request, on the protocols that allow it.
func newServer(in serverParams) *Server {
	sdk := mcp.NewServer(&mcp.Implementation{Name: in.Config.Name, Version: in.Config.Version}, &mcp.ServerOptions{Instructions: instructions})
	in.addTools(sdk)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk },
		&mcp.StreamableHTTPOptions{Stateless: true, PropagateRequestCancellation: true})
	return &Server{sdk: sdk, handler: handler}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
