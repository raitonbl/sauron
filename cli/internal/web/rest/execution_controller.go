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

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// cancelling is the only state a client may set.
const cancelling usecase.ExecutionState = "CANCELLING"

type executionController struct {
	list   usecase.UseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]
	create usecase.UseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
	get    usecase.UseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]
	cancel usecase.UseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]
	delete usecase.UseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]
}

func newExecutionController(in struct {
	fx.In
	List   usecase.UseCase[usecase.ListExecutionsRequest, *usecase.ListExecutionsResult]
	Create usecase.UseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
	Get    usecase.UseCase[usecase.GetExecutionRequest, *usecase.GetExecutionResult]
	Cancel usecase.UseCase[usecase.CancelExecutionRequest, *usecase.CancelExecutionResult]
	Delete usecase.UseCase[usecase.DeleteExecutionRequest, *usecase.DeleteExecutionResult]
}) *executionController {
	return &executionController{list: in.List, create: in.Create, get: in.Get, cancel: in.Cancel, delete: in.Delete}
}

func (ctl *executionController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/execution", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q listExecutionsRequest) usecase.ListExecutionsRequest {
		return usecase.ListExecutionsRequest{State: usecase.ExecutionState(q.State), PageRequest: q.request()}
	}), respondList(ctl.response)))
	g.POST("/execution", handle(ctl.create, bindBody(v, func(_ *gin.Context, b createExecutionRequest) usecase.CreateExecutionRequest {
		return usecase.CreateExecutionRequest(b)
	}), ctl.respondCreated))
	g.GET("/execution/:id", handle(ctl.get, func(c *gin.Context) (usecase.GetExecutionRequest, error) {
		return usecase.GetExecutionRequest{ID: c.Param("id")}, nil
	}, respondView(ctl.response, ctl.executionEventID)))
	g.PATCH("/execution/:id", handle(ctl.cancel, ctl.decodePatch, respondView(ctl.response, nil)))
	g.DELETE("/execution/:id", handle(ctl.delete, func(c *gin.Context) (usecase.DeleteExecutionRequest, error) {
		return usecase.DeleteExecutionRequest{ID: c.Param("id")}, nil
	}, respondNoContent[*usecase.DeleteExecutionResult]()))
}

func (ctl *executionController) response(_ *gin.Context, e usecase.Execution) executionResponse {
	return executionResponse{Execution: e, Href: BasePath + "/execution/" + e.ID}
}

func (ctl *executionController) respondCreated(c *gin.Context, e *usecase.Execution) error {
	view := ctl.response(c, *e)
	body, err := encode(view)
	if err != nil {
		return err
	}
	c.Header("Location", view.Href)
	c.Data(http.StatusCreated, contentTypeJSON, body)
	return nil
}

// decodePatch reports every member but state, and a state other than CANCELLING, together.
func (ctl *executionController) decodePatch(c *gin.Context) (usecase.CancelExecutionRequest, error) {
	var members map[string]jsontext.Value
	if err := decodeJSON(c.Request, &members); err != nil {
		return usecase.CancelExecutionRequest{}, err
	}
	var detail []usecase.FieldError
	for _, key := range slices.Sorted(maps.Keys(members)) {
		if key != "state" {
			detail = append(detail, usecase.FieldError{Field: key, Code: codeAttributeNotPatchable, Reason: "only state can be changed"})
		}
	}
	var state usecase.ExecutionState
	if raw, ok := members["state"]; !ok || json.Unmarshal(raw, &state) != nil || state != cancelling {
		detail = append(detail, usecase.FieldError{Field: "state", Code: usecase.CodeInvalidStateTransition, Reason: "the state can only be changed to CANCELLING"})
	}
	if len(detail) > 0 {
		const reason = "the execution cannot be changed"
		return usecase.CancelExecutionRequest{}, &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidRequest, Reason: reason, Detail: detail}
	}
	return usecase.CancelExecutionRequest{ID: c.Param("id"), State: cancelling}, nil
}

func (ctl *executionController) executionEventID(e usecase.Execution) string { return e.EventID }
