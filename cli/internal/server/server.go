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

	"github.com/raitonbl/sauron/cli/internal/server/rest"
	"github.com/raitonbl/sauron/cli/internal/server/webapp"
)

// shutdownGrace bounds the wait for open requests on
// stop: Shutdown counts a connection with no request yet (a browser's preconnect) as idle only after
// 5 s, so the rest is closed when the grace runs out.
const (
	readHeaderTimeout = 5 * time.Second
	shutdownGrace     = time.Second
)

// Mask hides the configuration's sensitive values in a text sent to the client or the log.
type Mask func(string) string

type Server struct {
	api    *rest.API
	mask   Mask
	log    *zap.Logger
	srv    *http.Server
	cancel context.CancelFunc
	url    string
}

func (s *Server) URL() string {
	return s.url
}

func newServer(lc fx.Lifecycle, in struct {
	fx.In
	Mask Mask
	Log  *zap.Logger
	API  *rest.API
},
) *Server {
	s := &Server{api: in.API, mask: in.Mask, log: in.Log}
	lc.Append(fx.Hook{OnStart: s.start, OnStop: s.stop})
	return s
}

// newEngine turns gin's redirects and 405 off, so that every unknown /api/ path reaches the API's NoRoute
// as a JSON 404 instead of the web app's page. With no trusted proxy, forwarding headers are ignored.
func newEngine(port int, token string, api *rest.API, mask Mask, log *zap.Logger, web http.Handler) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = false
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	engine.Use(requestLog(log), rest.Errors(mask), recoverer(log, mask))
	engine.Use(securityChain(port, token)...)
	api.Register(engine.Group(rest.BasePath))
	engine.NoRoute(api.NoRoute(), page(web))
	return engine, nil
}

// page resets the 404 gin presets on NoRoute, so that web's implicit 200 stays a 200.
func page(web http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Status(http.StatusOK)
		web.ServeHTTP(c.Writer, c.Request)
	}
}

// start listens on loopback only. Its requests derive from a context stop cancels, so that an open
// event stream ends and does not hold Shutdown; fx's start context expires, hence WithoutCancel.
func (s *Server) start(ctx context.Context) error {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen on loopback: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	token := newToken()
	engine, err := newEngine(port, token, s.api, s.mask, s.log, webapp.Handler())
	if err != nil {
		return errors.Join(err, ln.Close())
	}
	base, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel = cancel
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
	s.cancel()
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
