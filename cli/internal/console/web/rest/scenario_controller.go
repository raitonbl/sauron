package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type scenarioController struct {
	list  appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	get   appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	log   appusecase.UseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]
	trace appusecase.UseCase[executionusecase.ReadScenarioTraceRequest, *executionusecase.ReadScenarioTraceResult]
}

func newScenarioController(in struct {
	fx.In
	List  appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
	Get   appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	Log   appusecase.UseCase[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult]
	Trace appusecase.UseCase[executionusecase.ReadScenarioTraceRequest, *executionusecase.ReadScenarioTraceResult]
}) *scenarioController {
	return &scenarioController{list: in.List, get: in.Get, log: in.Log, trace: in.Trace}
}

func (ctl *scenarioController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution/:id/scenario", handle(ctl.list, bindQuery(v, func(c *gin.Context, q listScenariosRequest) executionusecase.ListScenariosRequest {
		return executionusecase.ListScenariosRequest{ExecutionID: c.Param("id"), FeatureID: q.FeatureID, State: q.State, PageRequest: q.asPageRequest()}
	}), respondList(ctl.response)))
	g.GET("/execution/:id/scenario/:sid", handle(ctl.get, func(c *gin.Context) (executionusecase.GetScenarioRequest, error) {
		return executionusecase.GetScenarioRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondView(ctl.response, ctl.scenarioEventID)))
	g.GET("/execution/:id/scenario/:sid/log", handle(ctl.log, bindQuery(v, func(c *gin.Context, q pageRequest) executionusecase.ReadScenarioLogRequest {
		return executionusecase.ReadScenarioLogRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid"), PageRequest: q.asPageRequest()}
	}), respondList(identity[executionusecase.LogEntry])))
	g.GET("/execution/:id/scenario/:sid/trace", handle(ctl.trace, func(c *gin.Context) (executionusecase.ReadScenarioTraceRequest, error) {
		return executionusecase.ReadScenarioTraceRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondJSON[*executionusecase.ReadScenarioTraceResult](http.StatusOK, nil)))
}

func (ctl *scenarioController) response(c *gin.Context, s executionusecase.Scenario) scenarioResponse {
	return scenarioResponse{Scenario: s, Href: BasePath + "/execution/" + c.Param("id") + "/scenario/" + s.ID}
}

func (ctl *scenarioController) scenarioEventID(s executionusecase.Scenario) string { return s.EventID }
