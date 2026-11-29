package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type listScenariosQuery struct {
	FeatureID string `form:"featureId"`
	State     string `form:"state"`
	pageQuery
}

type scenarioController struct {
	list  usecase.UseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]
	get   usecase.UseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]
	log   usecase.UseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]
	trace usecase.UseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]
}

func newScenarioController(in struct {
	fx.In
	List  usecase.UseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]
	Get   usecase.UseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]
	Log   usecase.UseCase[usecase.ReadScenarioLogRequest, *usecase.ReadScenarioLogResult]
	Trace usecase.UseCase[usecase.ReadScenarioTraceRequest, *usecase.ReadScenarioTraceResult]
}) *scenarioController {
	return &scenarioController{list: in.List, get: in.Get, log: in.Log, trace: in.Trace}
}

func (ctl *scenarioController) register(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution/:id/scenario", handle(ctl.list, bindQuery(v, func(c *gin.Context, q listScenariosQuery) usecase.ListScenariosRequest {
		return usecase.ListScenariosRequest{ExecutionID: c.Param("id"), FeatureID: q.FeatureID, State: q.State, PageRequest: q.request()}
	}), respondList(viewScenario)))
	g.GET("/execution/:id/scenario/:sid", handle(ctl.get, func(c *gin.Context) (usecase.GetScenarioRequest, error) {
		return usecase.GetScenarioRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondView(viewScenario, scenarioEventID)))
	g.GET("/execution/:id/scenario/:sid/log", handle(ctl.log, bindQuery(v, func(c *gin.Context, q pageQuery) usecase.ReadScenarioLogRequest {
		return usecase.ReadScenarioLogRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid"), PageRequest: q.request()}
	}), respondList(identity[usecase.LogEntry])))
	g.GET("/execution/:id/scenario/:sid/trace", handle(ctl.trace, func(c *gin.Context) (usecase.ReadScenarioTraceRequest, error) {
		return usecase.ReadScenarioTraceRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondJSON[*usecase.ReadScenarioTraceResult](http.StatusOK, nil)))
}

func scenarioEventID(s usecase.Scenario) string { return s.EventID }
