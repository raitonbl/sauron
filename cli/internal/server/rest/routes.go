package rest

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// UseCases is what server hands the adapter: one field per use case.
type UseCases struct {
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
}

type validationBody struct {
	Path string `json:"path" binding:"required"`
}

// createExecutionBody converts to usecase.CreateExecutionRequest: same fields, its own tags.
type createExecutionBody struct {
	Name               string            `json:"name"               binding:"required"`
	Path               string            `json:"path"               binding:"required"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency" binding:"min=0"`
	ReportDirectory    string            `json:"reportDirectory"    binding:"required"`
}

type listExecutionsQuery struct {
	State string `form:"state"`
	pageQuery
}

type listScenariosQuery struct {
	FeatureID string `form:"featureId"`
	State     string `form:"state"`
	pageQuery
}

// Register adds every endpoint to group, which server creates at BasePath.
func Register(group *gin.RouterGroup, uc UseCases, mask Mask) {
	v := newValidator()
	group.GET("/info", handle(mask, uc.GetInfo, none[usecase.GetInfoRequest], respondJSON[*usecase.GetInfoResult](http.StatusOK, nil)))
	group.GET("/configuration", handle(mask, uc.GetConfiguration, bindQuery(v, func(_ *gin.Context, q pageQuery) usecase.GetConfigurationRequest {
		offset, limit := q.bounds()
		return usecase.GetConfigurationRequest{Offset: offset, Limit: limit}
	}), respondList(identity[usecase.Entry])))
	group.GET("/plugin", handle(mask, uc.ListPlugins, bindQuery(v, func(_ *gin.Context, q pageQuery) usecase.ListPluginsRequest {
		offset, limit := q.bounds()
		return usecase.ListPluginsRequest{Offset: offset, Limit: limit}
	}), respondList(identity[usecase.Plugin])))
	group.GET("/vocabulary", handleVocabulary(mask, uc.Vocabulary))
	group.POST("/validation", handle(mask, uc.Validate, bindBody(v, func(_ *gin.Context, b validationBody) usecase.ValidateRequest {
		return usecase.ValidateRequest(b)
	}), respondJSON[*usecase.ValidateResult](http.StatusOK, nil)))
	group.GET("/execution", handle(mask, uc.ListExecutions, bindQuery(v, func(_ *gin.Context, q listExecutionsQuery) usecase.ListExecutionsRequest {
		offset, limit := q.bounds()
		return usecase.ListExecutionsRequest{State: usecase.ExecutionState(q.State), Offset: offset, Limit: limit}
	}), respondList(viewExecution)))
	group.POST("/execution", handle(mask, uc.CreateExecution, bindBody(v, func(_ *gin.Context, b createExecutionBody) usecase.CreateExecutionRequest {
		return usecase.CreateExecutionRequest(b)
	}), respondCreated))
	group.GET("/execution/:id", handle(mask, uc.GetExecution, func(c *gin.Context) (usecase.GetExecutionRequest, error) {
		return usecase.GetExecutionRequest{ID: c.Param("id")}, nil
	}, respondView(viewExecution, executionEventID)))
	group.PATCH("/execution/:id", handle(mask, uc.CancelExecution, decodePatch, respondView(viewExecution, nil)))
	group.DELETE("/execution/:id", handle(mask, uc.DeleteExecution, func(c *gin.Context) (usecase.DeleteExecutionRequest, error) {
		return usecase.DeleteExecutionRequest{ID: c.Param("id")}, nil
	}, respondNoContent[*usecase.DeleteExecutionResult]()))
	group.GET("/execution/:id/feature", handle(mask, uc.ListFeatures, bindQuery(v, func(c *gin.Context, q pageQuery) usecase.ListFeaturesRequest {
		offset, limit := q.bounds()
		return usecase.ListFeaturesRequest{ExecutionID: c.Param("id"), Offset: offset, Limit: limit}
	}), respondList(identity[usecase.Feature])))
	group.GET("/execution/:id/scenario", handle(mask, uc.ListScenarios, bindQuery(v, func(c *gin.Context, q listScenariosQuery) usecase.ListScenariosRequest {
		offset, limit := q.bounds()
		return usecase.ListScenariosRequest{ExecutionID: c.Param("id"), FeatureID: q.FeatureID, State: q.State, Offset: offset, Limit: limit}
	}), respondList(viewScenario)))
	group.GET("/execution/:id/scenario/:sid", handle(mask, uc.GetScenario, func(c *gin.Context) (usecase.GetScenarioRequest, error) {
		return usecase.GetScenarioRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondView(viewScenario, scenarioEventID)))
	group.GET("/execution/:id/scenario/:sid/log", handle(mask, uc.ReadScenarioLog, bindQuery(v, func(c *gin.Context, q pageQuery) usecase.ReadScenarioLogRequest {
		offset, limit := q.bounds()
		return usecase.ReadScenarioLogRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid"), Offset: offset, Limit: limit}
	}), respondList(identity[usecase.LogEntry])))
	group.GET("/execution/:id/scenario/:sid/trace", handle(mask, uc.ReadScenarioTrace, func(c *gin.Context) (usecase.ReadScenarioTraceRequest, error) {
		return usecase.ReadScenarioTraceRequest{ExecutionID: c.Param("id"), ScenarioID: c.Param("sid")}, nil
	}, respondJSON[*usecase.ReadScenarioTraceResult](http.StatusOK, nil)))
	group.GET("/event", handleEvents(mask, v, uc.SubscribeEvents))
}

// NoRoute answers a path under /api/ with a JSON 404, so that an API path never falls to the web app.
func NoRoute(mask Mask) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path != "/api" && !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		Abort(c, mask, &usecase.Error{Kind: usecase.ErrorKindNotFound, Code: usecase.CodeNotFound, Reason: "no resource has this path"})
	}
}

func none[R any](*gin.Context) (R, error) {
	var r R
	return r, nil
}

func bindBody[B, R any](v *validator.Validate, convert func(*gin.Context, B) R) decoder[R] {
	return func(c *gin.Context) (R, error) {
		var b B
		if err := (jsonBinding{v}).Bind(c.Request, &b); err != nil {
			var r R
			return r, err
		}
		return convert(c, b), nil
	}
}

func bindQuery[Q, R any](v *validator.Validate, convert func(*gin.Context, Q) R) decoder[R] {
	return func(c *gin.Context) (R, error) {
		var q Q
		if err := (queryBinding{v}).Bind(c.Request, &q); err != nil {
			var r R
			return r, err
		}
		return convert(c, q), nil
	}
}

// cancelling is the only state a client may set.
const cancelling usecase.ExecutionState = "CANCELLING"

// decodePatch reports every member but state, and a state other than CANCELLING, together.
func decodePatch(c *gin.Context) (usecase.CancelExecutionRequest, error) {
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

func respondView[T, V any](view func(*gin.Context, T) V, eventID func(T) string) responder[*T] {
	return func(c *gin.Context, out *T) error {
		body, err := encode(view(c, *out))
		if err != nil {
			return err
		}
		if eventID != nil {
			setEventID(c, eventID(*out))
		}
		c.Data(http.StatusOK, contentTypeJSON, body)
		return nil
	}
}

func respondCreated(c *gin.Context, e *usecase.Execution) error {
	view := viewExecution(c, *e)
	body, err := encode(view)
	if err != nil {
		return err
	}
	c.Header("Location", view.Href)
	c.Data(http.StatusCreated, contentTypeJSON, body)
	return nil
}

func executionEventID(e usecase.Execution) string { return e.EventID }

func scenarioEventID(s usecase.Scenario) string { return s.EventID }

// handleVocabulary relays Encode's bytes, identical to export vocabulary's, so the JSON is not json/v2's.
// They are buffered so that an encoding error is still a JSON 500.
func handleVocabulary(mask Mask, uc usecase.UseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]) gin.HandlerFunc {
	return handle(mask, uc, none[usecase.VocabularyRequest], func(c *gin.Context, v *usecase.Vocabulary) error {
		format, contentType := usecase.VocabularyFormatJSON, "application/json"
		if strings.Contains(c.GetHeader("Accept"), "application/yaml") {
			format, contentType = usecase.VocabularyFormatYAML, "application/yaml"
		}
		var buf bytes.Buffer
		if err := v.Encode(&buf, format); err != nil {
			return err
		}
		c.Data(http.StatusOK, contentType, buf.Bytes())
		return nil
	})
}
