package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/console/server/mcp"
	"github.com/raitonbl/sauron/cli/internal/console/server/rest"
	"github.com/raitonbl/sauron/cli/internal/console/server/ui"
)

// shutdownGrace bounds stop's wait for open requests: Shutdown counts a connection with no request yet (a browser's
// preconnect) as idle only after 5 s, so what is left is closed when the grace runs out.
const (
	readHeaderTimeout = 5 * time.Second
	shutdownGrace     = time.Second
)

type MaskSecrets func(string) string

// Port 0 takes a free one.
type Config struct {
	Port int
}

type Server struct {
	api            *rest.API
	mcp            http.Handler
	cfg            Config
	mask           MaskSecrets
	log            *zap.Logger
	srv            *http.Server
	cancelRequests context.CancelFunc
	url            string
}

func (s *Server) URL() string {
	return s.url
}

type serverParams struct {
	fx.In
	Config Config
	Mask   MaskSecrets
	Log    *zap.Logger
	API    *rest.API
	MCP    *mcp.Server
}

func newServer(in serverParams) *Server {
	return &Server{api: in.API, mcp: in.MCP.Handler(), cfg: in.Config, mask: in.Mask, log: in.Log}
}

// Turns gin's redirects and 405 off, so that every unknown /api/ path reaches the API's NoRoute
// as a JSON 404 instead of the web app's page. With no trusted proxy, forwarding headers are ignored.
// mcpHandler answers every method on mcp.Path, behind the same chain, so that its own 405 is not the page.
func newRouter(port int, api *rest.API, mcpHandler http.Handler, mask MaskSecrets, log *zap.Logger, page gin.HandlerFunc) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = false
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	engine.Use(requestLog(log), rest.WriteErrors(mask), recoverer(log, mask))
	engine.Use(securityChain(port)...)
	api.Bind(engine.Group(rest.BasePath))
	engine.Any(mcp.Path, gin.WrapH(mcpHandler))
	engine.NoRoute(api.NoRoute(), page)
	return engine, nil
}

// Listens on loopback only. Its requests derive from a context stop cancels, so that an open
// event stream ends and does not hold Shutdown; fx's start context expires, hence WithoutCancel.
func (s *Server) start(ctx context.Context) error {
	address := "127.0.0.1:" + strconv.Itoa(s.cfg.Port)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	engine, err := newRouter(port, s.api, s.mcp, s.mask, s.log, ui.Handler())
	if err != nil {
		return errors.Join(err, ln.Close())
	}
	base, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancelRequests = cancel
	s.srv = &http.Server{
		Handler:           engine,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	s.url = "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	go s.serve(ln)
	return nil
}

func (s *Server) serve(ln net.Listener) {
	if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.log.Error("the server stopped", zap.Error(err))
	}
}

func (s *Server) stop(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	s.cancelRequests()
	ctx, cancel := context.WithTimeout(ctx, shutdownGrace)
	defer cancel()
	err := s.srv.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		err = s.srv.Close()
	}
	if err != nil {
		return fmt.Errorf("stop the server: %w", err)
	}
	return nil
}
