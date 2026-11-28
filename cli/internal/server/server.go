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
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// shutdownGrace bounds the wait for open requests on
// stop: Shutdown counts a connection with no request yet (a browser's preconnect) as idle only after
// 5 s, so the rest is closed when the grace runs out.
const (
	readHeaderTimeout = 5 * time.Second
	shutdownGrace     = time.Second
)

// Mask lets cmd supply the mask without importing rest.
type Mask = rest.Mask

type Server struct {
	useCases rest.UseCases
	mask     Mask
	log      *zap.Logger
	srv      *http.Server
	cancel   context.CancelFunc
	url      string
}

func (s *Server) URL() string {
	return s.url
}

func newServer(lc fx.Lifecycle, in struct {
	fx.In
	Mask              Mask
	Log               *zap.Logger
	GetInfo           usecase.UseCase[usecase.GetInfoRequest, *usecase.GetInfoResult]
	GetConfiguration  usecase.UseCase[usecase.GetConfigurationRequest, *usecase.GetConfigurationResult]
	ListPlugins       usecase.UseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]
	Vocabulary        usecase.UseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]
	Validate          usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]
	ListExecutions    usecase.UseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]
	CreateExecution   usecase.UseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
	GetExecution      usecase.UseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]
	CancelExecution   usecase.UseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]
	DeleteExecution   usecase.UseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]
	ListFeatures      usecase.UseCase[usecase.ListFeaturesRequest, *usecase.ListFeaturesResult]
	ListScenarios     usecase.UseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]
	GetScenario       usecase.UseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]
	ReadScenarioLog   usecase.UseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]
	ReadScenarioTrace usecase.UseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]
	SubscribeEvents   usecase.UseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]
},
) *Server {
	s := &Server{
		mask: in.Mask,
		log:  in.Log,
		useCases: rest.UseCases{
			GetInfo:           in.GetInfo,
			GetConfiguration:  in.GetConfiguration,
			ListPlugins:       in.ListPlugins,
			Vocabulary:        in.Vocabulary,
			Validate:          in.Validate,
			ListExecutions:    in.ListExecutions,
			CreateExecution:   in.CreateExecution,
			GetExecution:      in.GetExecution,
			CancelExecution:   in.CancelExecution,
			DeleteExecution:   in.DeleteExecution,
			ListFeatures:      in.ListFeatures,
			ListScenarios:     in.ListScenarios,
			GetScenario:       in.GetScenario,
			ReadScenarioLog:   in.ReadScenarioLog,
			ReadScenarioTrace: in.ReadScenarioTrace,
			SubscribeEvents:   in.SubscribeEvents,
		},
	}
	lc.Append(fx.Hook{OnStart: s.start, OnStop: s.stop})
	return s
}

// newEngine turns gin's redirects and 405 off, so that every unknown /api/ path reaches rest.NoRoute
// as a JSON 404 instead of the web app's page. With no trusted proxy, forwarding headers are ignored.
func newEngine(port int, token string, uc rest.UseCases, mask rest.Mask, log *zap.Logger, web http.Handler) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = false
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	engine.Use(requestLog(log), recoverer(log, mask), secure(port, token, mask))
	rest.Register(engine.Group(rest.BasePath), uc, mask)
	engine.NoRoute(rest.NoRoute(mask), page(web))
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
	engine, err := newEngine(port, token, s.useCases, s.mask, s.log, webapp.Handler())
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
