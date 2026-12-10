package rest

import (
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type presetController struct {
	scenarios appusecase.UseCase[executionusecase.ListPresetScenariosRequest, *executionusecase.ListPresetScenariosResult]

	list   appusecase.UseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]
	create appusecase.UseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]
	update appusecase.UseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]
	remove appusecase.UseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]
}

func newPresetController(in struct {
	fx.In
	Scenarios appusecase.UseCase[executionusecase.ListPresetScenariosRequest, *executionusecase.ListPresetScenariosResult]

	List   appusecase.UseCase[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult]
	Create appusecase.UseCase[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult]
	Update appusecase.UseCase[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult]
	Remove appusecase.UseCase[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult]
}) *presetController {
	return &presetController{scenarios: in.Scenarios, list: in.List, create: in.Create, update: in.Update, remove: in.Remove}
}

func (ctl *presetController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/project/:name/preset", handle(ctl.list, bindQuery(v, func(c *gin.Context, q listProjectPresetsRequest) executionusecase.ListProjectPresetsRequest {
		return executionusecase.ListProjectPresetsRequest{Project: c.Param("name"), Commit: q.Commit, Scenario: q.Scenario, PageRequest: q.asPageRequest()}
	}), ctl.respondPresets))
	g.GET("/project/:name/preset/:preset/scenario", handle(ctl.scenarios, bindQuery(v, func(c *gin.Context, q listPresetScenariosRequest) executionusecase.ListPresetScenariosRequest {
		return executionusecase.ListPresetScenariosRequest{Project: c.Param("name"), Preset: c.Param("preset"), Commit: q.Commit, PageRequest: q.asPageRequest()}
	}), respondList(identity[executionusecase.PresetScenario])))
	g.POST("/project/:name/preset", handle(ctl.create, bindBody(v, func(c *gin.Context, b createPresetRequest) executionusecase.CreateProjectPresetRequest {
		return executionusecase.CreateProjectPresetRequest{Project: c.Param("name"), Name: b.Name, Values: b.Values}
	}), respondCreated(ctl.response, func(p presetResponse) string { return p.Href })))
	g.PATCH("/project/:name/preset/:preset", handle(ctl.update, bindBody(v, func(c *gin.Context, b updatePresetRequest) executionusecase.UpdateProjectPresetRequest {
		return executionusecase.UpdateProjectPresetRequest{Project: c.Param("name"), Preset: c.Param("preset"), Name: b.Name, Values: b.Values}
	}), respondView(ctl.response, nil)))
	g.DELETE("/project/:name/preset/:preset", handle(ctl.remove, func(c *gin.Context) (executionusecase.RemoveProjectPresetRequest, error) {
		return executionusecase.RemoveProjectPresetRequest{Project: c.Param("name"), Preset: c.Param("preset")}, nil
	}, respondNoContent[*executionusecase.RemoveProjectPresetResult]()))
}

func (ctl *presetController) respondPresets(c *gin.Context, r *executionusecase.ListProjectPresetsResult) error {
	c.Header("X-Scenario-Count", strconv.Itoa(r.NumberOfScenarios))
	return respondList(ctl.response)(c, &r.Page)
}

func (ctl *presetController) response(c *gin.Context, p executionusecase.ProjectPreset) presetResponse {
	href := BasePath + "/project/" + url.PathEscape(c.Param("name")) + "/preset/" + url.PathEscape(p.Name)
	return presetResponse{ProjectPreset: p, Href: href}
}
