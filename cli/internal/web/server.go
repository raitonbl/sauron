package web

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

	"github.com/raitonbl/sauron/cli/internal/web/app"
	"github.com/raitonbl/sauron/cli/internal/web/rest"
)

// shutdownGrace bounds stop's wait for open requests: Shutdown counts a connection with no request yet (a browser's
// preconnect) as idle only after 5 s, so what is left is closed when the grace runs out.
const (
	readHeaderTimeout = 5 * time.Second
	shutdownGrace     = time.Second
)

type MaskSecrets func(string) string

type Server struct {
	api            *rest.API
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
	Mask MaskSecrets
	Log  *zap.Logger
	API  *rest.API
}

func newServer(in serverParams) *Server {
	return &Server{api: in.API, mask: in.Mask, log: in.Log}
}

// Turns gin's redirects and 405 off, so that every unknown /api/ path reaches the API's NoRoute
// as a JSON 404 instead of the web app's page. With no trusted proxy, forwarding headers are ignored.
func newRouter(port int, token string, api *rest.API, mask MaskSecrets, log *zap.Logger, page gin.HandlerFunc) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = false
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	engine.Use(requestLog(log), rest.WriteErrors(mask), recoverer(log, mask))
	engine.Use(securityChain(port, token)...)
	api.Bind(engine.Group(rest.BasePath))
	engine.NoRoute(api.NoRoute(), page)
	return engine, nil
}

// Listens on loopback only. Its requests derive from a context stop cancels, so that an open
// event stream ends and does not hold Shutdown; fx's start context expires, hence WithoutCancel.
func (s *Server) start(ctx context.Context) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen on loopback: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	token := newSessionToken()
	engine, err := newRouter(port, token, s.api, s.mask, s.log, app.Handler())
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
	s.url = "http://127.0.0.1:" + strconv.Itoa(port) + "/?token=" + token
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
