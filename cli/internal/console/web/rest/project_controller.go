package rest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

const contentTypeText = "text/plain; charset=utf-8"

type projectController struct {
	list       appusecase.UseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]
	add        appusecase.UseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]
	get        appusecase.UseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]
	update     appusecase.UseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]
	remove     appusecase.UseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]
	fetch      appusecase.UseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]
	parameters appusecase.UseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]
	file       appusecase.UseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]
}

func newProjectController(in struct {
	fx.In
	List       appusecase.UseCase[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult]
	Add        appusecase.UseCase[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult]
	Get        appusecase.UseCase[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult]
	Update     appusecase.UseCase[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult]
	Remove     appusecase.UseCase[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult]
	Fetch      appusecase.UseCase[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult]
	Parameters appusecase.UseCase[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult]
	File       appusecase.UseCase[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult]
}) *projectController {
	return &projectController{
		list: in.List, add: in.Add, get: in.Get, update: in.Update, remove: in.Remove,
		fetch: in.Fetch, parameters: in.Parameters, file: in.File,
	}
}

func (ctl *projectController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/project", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q pageRequest) consoleusecase.ListProjectsRequest {
		return consoleusecase.ListProjectsRequest{PageRequest: q.asPageRequest()}
	}), respondList(ctl.itemResponse)))
	g.POST("/project", handle(ctl.add, bindBody(v, func(_ *gin.Context, b addProjectRequest) projectusecase.AddProjectRequest {
		return projectusecase.AddProjectRequest(b)
	}), ctl.respondCreated))
	g.GET("/project/:name", handle(ctl.get, func(c *gin.Context) (projectusecase.GetProjectRequest, error) {
		return projectusecase.GetProjectRequest{Name: c.Param("name")}, nil
	}, respondView(ctl.response, nil)))
	g.PATCH("/project/:name", handle(ctl.update, ctl.decodePatch, respondView(ctl.response, nil)))
	g.DELETE("/project/:name", handle(ctl.remove, func(c *gin.Context) (projectusecase.RemoveProjectRequest, error) {
		return projectusecase.RemoveProjectRequest{Name: c.Param("name")}, nil
	}, respondNoContent[*projectusecase.RemoveProjectResult]()))
	g.POST("/project/:name/fetch", handle(ctl.fetch, func(c *gin.Context) (projectusecase.FetchProjectRequest, error) {
		return projectusecase.FetchProjectRequest{Name: c.Param("name")}, nil
	}, respondJSON[*projectusecase.FetchProjectResult](http.StatusOK, nil)))
	g.GET("/project/:name/parameter", handle(ctl.parameters, bindQuery(v, func(c *gin.Context, q listProjectParametersRequest) executionusecase.ListProjectParametersRequest {
		return executionusecase.ListProjectParametersRequest{Project: c.Param("name"), Commit: q.Commit, Scenario: q.Scenario, PageRequest: q.asPageRequest()}
	}), respondProjectParameters))
	g.GET("/project/:name/file", handle(ctl.file, bindQuery(v, func(c *gin.Context, q readProjectFileRequest) projectusecase.ReadProjectFileRequest {
		return projectusecase.ReadProjectFileRequest{Project: c.Param("name"), Commit: q.Commit, Path: q.Path}
	}), func(c *gin.Context, out *projectusecase.ReadProjectFileResult) error {
		c.Data(http.StatusOK, contentTypeText, []byte(out.Text))
		return nil
	}))
}

// respondList's headers and event id, over an object that also holds the index's custom types.
func respondProjectParameters(c *gin.Context, out *executionusecase.ListProjectParametersResult) error {
	body, err := encode(projectParameterListResponse{
		Parameter: append(make([]executionusecase.ProjectParameter, 0, len(out.Items)), out.Items...),
		Type:      append(make([]executionusecase.ProjectType, 0, len(out.Types)), out.Types...),
	})
	if err != nil {
		return err
	}
	c.Header("X-Total-Count", strconv.Itoa(out.Total))
	c.Header("X-Result-Count", strconv.Itoa(len(out.Items)))
	setEventID(c, out.EventID)
	c.Data(http.StatusOK, contentTypeJSON, body)
	return nil
}

func (ctl *projectController) href(name string) string {
	return BasePath + "/project/" + url.PathEscape(name)
}

func (ctl *projectController) response(_ *gin.Context, p projectusecase.Project) projectResponse {
	return projectResponse{Project: p, Href: ctl.href(p.Name)}
}

func (ctl *projectController) itemResponse(_ *gin.Context, p consoleusecase.ProjectItem) projectItemResponse {
	return projectItemResponse{ProjectItem: p, Href: ctl.href(p.Name)}
}

func (ctl *projectController) respondCreated(c *gin.Context, p *projectusecase.Project) error {
	view := ctl.response(c, *p)
	body, err := encode(view)
	if err != nil {
		return err
	}
	c.Header("Location", view.Href)
	c.Data(http.StatusCreated, contentTypeJSON, body)
	return nil
}

// Reports every member but ref, and a ref that is not a string, together.
func (ctl *projectController) decodePatch(c *gin.Context) (projectusecase.UpdateProjectRequest, error) {
	var members map[string]jsontext.Value
	if err := decodeJSON(c.Request, &members); err != nil {
		return projectusecase.UpdateProjectRequest{}, err
	}
	var detail []appusecase.FieldError
	for _, key := range slices.Sorted(maps.Keys(members)) {
		if key != "ref" {
			detail = append(detail, appusecase.FieldError{Field: key, Code: codeAttributeNotPatchable, Reason: "only ref can be changed"})
		}
	}
	var ref string
	if raw, ok := members["ref"]; !ok || json.Unmarshal(raw, &ref) != nil {
		detail = append(detail, appusecase.FieldError{Field: "ref", Code: appusecase.CodeInvalidRequest, Reason: "a branch, tag or commit is required"})
	}
	if len(detail) > 0 {
		const reason = "the project cannot be changed"
		return projectusecase.UpdateProjectRequest{}, &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodeInvalidRequest, Reason: reason, Detail: detail}
	}
	return projectusecase.UpdateProjectRequest{Name: c.Param("name"), Ref: ref}, nil
}
