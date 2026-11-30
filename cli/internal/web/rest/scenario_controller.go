package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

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

func (ctl *scenarioController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution/:id/scenario", handle(ctl.list, bindQuery(v, func(c *gin.Context, q listScenariosRequest) usecase.ListScenariosRequest {
		return usecase.ListScenariosRequest{ExecutionID: c.Param("id"), FeatureID: q.FeatureID, State: q.State, PageRequest: q.asPageRequest()}
	}), respondList(ctl.response)))
	g.GET("/execution/:id/scenario/:sid", handle(ctl.get, func(c *gin.Context) (usecase.GetScenarioRequest, error) {
		return usecase.GetScenarioRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondView(ctl.response, ctl.scenarioEventID)))
	g.GET("/execution/:id/scenario/:sid/log", handle(ctl.log, bindQuery(v, func(c *gin.Context, q pageRequest) usecase.ReadScenarioLogRequest {
		return usecase.ReadScenarioLogRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid"), PageRequest: q.asPageRequest()}
	}), respondList(identity[usecase.LogEntry])))
	g.GET("/execution/:id/scenario/:sid/trace", handle(ctl.trace, func(c *gin.Context) (usecase.ReadScenarioTraceRequest, error) {
		return usecase.ReadScenarioTraceRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondJSON[*usecase.ReadScenarioTraceResult](http.StatusOK, nil)))
}

func (ctl *scenarioController) response(c *gin.Context, s usecase.Scenario) scenarioResponse {
	return scenarioResponse{Scenario: s, Href: BasePath + "/execution/" + c.Param("id") + "/scenario/" + s.ID}
}

func (ctl *scenarioController) scenarioEventID(s usecase.Scenario) string { return s.EventID }
