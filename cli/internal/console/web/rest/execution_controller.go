package rest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

// The only state a client may set.
const cancelling executionusecase.ExecutionState = "CANCELLING"

type executionController struct {
	list   appusecase.UseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]
	create appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
	get    appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	cancel appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
	delete appusecase.UseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]
}

func newExecutionController(in struct {
	fx.In
	List   appusecase.UseCase[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult]
	Create appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
	Get    appusecase.UseCase[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult]
	Cancel appusecase.UseCase[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult]
	Delete appusecase.UseCase[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult]
}) *executionController {
	return &executionController{list: in.List, create: in.Create, get: in.Get, cancel: in.Cancel, delete: in.Delete}
}

func (ctl *executionController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q listExecutionsRequest) executionusecase.ListExecutionsRequest {
		var states []executionusecase.ExecutionState
		for _, s := range q.State {
			states = append(states, executionusecase.ExecutionState(s))
		}
		return executionusecase.ListExecutionsRequest{Project: q.Project, State: states, PageRequest: q.asPageRequest()}
	}), respondList(ctl.response)))
	g.POST("/execution", handle(ctl.create, bindBody(v, func(_ *gin.Context, b createExecutionRequest) executionusecase.CreateExecutionRequest {
		return executionusecase.CreateExecutionRequest(b)
	}), ctl.respondCreated))
	g.GET("/execution/:id", handle(ctl.get, func(c *gin.Context) (executionusecase.GetExecutionRequest, error) {
		return executionusecase.GetExecutionRequest{ID: c.Param("id")}, nil
	}, respondView(ctl.response, ctl.executionEventID)))
	g.PATCH("/execution/:id", handle(ctl.cancel, ctl.decodePatch, respondView(ctl.response, nil)))
	g.DELETE("/execution/:id", handle(ctl.delete, func(c *gin.Context) (executionusecase.DeleteExecutionRequest, error) {
		return executionusecase.DeleteExecutionRequest{ID: c.Param("id")}, nil
	}, respondNoContent[*executionusecase.DeleteExecutionResult]()))
}

func (ctl *executionController) response(_ *gin.Context, e executionusecase.Execution) executionResponse {
	return executionResponse{Execution: e, Href: BasePath + "/execution/" + e.ID}
}

func (ctl *executionController) respondCreated(c *gin.Context, e *executionusecase.Execution) error {
	view := ctl.response(c, *e)
	body, err := encode(view)
	if err != nil {
		return err
	}
	c.Header("Location", view.Href)
	c.Data(http.StatusCreated, contentTypeJSON, body)
	return nil
}

// Reports every member but state, and a state other than CANCELLING, together.
func (ctl *executionController) decodePatch(c *gin.Context) (executionusecase.CancelExecutionRequest, error) {
	var members map[string]jsontext.Value
	if err := decodeJSON(c.Request, &members); err != nil {
		return executionusecase.CancelExecutionRequest{}, err
	}
	var detail []appusecase.FieldError
	for _, key := range slices.Sorted(maps.Keys(members)) {
		if key != "state" {
			detail = append(detail, appusecase.FieldError{Field: key, Code: codeAttributeNotPatchable, Reason: "only state can be changed"})
		}
	}
	var state executionusecase.ExecutionState
	if raw, ok := members["state"]; !ok || json.Unmarshal(raw, &state) != nil || state != cancelling {
		detail = append(detail, appusecase.FieldError{Field: "state", Code: appusecase.CodeInvalidStateTransition, Reason: "the state can only be changed to CANCELLING"})
	}
	if len(detail) > 0 {
		const reason = "the execution cannot be changed"
		return executionusecase.CancelExecutionRequest{}, &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidRequest, Reason: reason, Detail: detail}
	}
	return executionusecase.CancelExecutionRequest{ID: c.Param("id"), State: cancelling}, nil
}

func (ctl *executionController) executionEventID(e executionusecase.Execution) string {
	return e.EventID
}
