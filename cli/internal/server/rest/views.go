package rest

import (
	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const BasePath = "/api/v1"

// The views embed the use case's type: a MarshalJSON on it would be promoted and drop href.
type executionView struct {
	usecase.Execution
	Href string `json:"href"`
}

type scenarioView struct {
	usecase.Scenario
	Href string `json:"href"`
}

func viewExecution(_ *gin.Context, e usecase.Execution) executionView {
	return executionView{Execution: e, Href: BasePath + "/execution/" + e.ID}
}

func viewScenario(c *gin.Context, s usecase.Scenario) scenarioView {
	return scenarioView{Scenario: s, Href: BasePath + "/execution/" + c.Param("id") + "/scenario/" + s.ID}
}
