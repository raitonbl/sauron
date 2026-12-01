package rest

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const contentTypeText = "text/plain; charset=utf-8"

type collectionController struct {
	list       usecase.UseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]
	parameters usecase.UseCase[usecase.ListCollectionParametersRequest, *usecase.ListCollectionParametersResult]
	file       usecase.UseCase[usecase.ReadCollectionFileRequest, *usecase.ReadCollectionFileResult]
}

func newCollectionController(in struct {
	fx.In
	List       usecase.UseCase[usecase.ListCollectionsRequest, *usecase.ListCollectionsResult]
	Parameters usecase.UseCase[usecase.ListCollectionParametersRequest, *usecase.ListCollectionParametersResult]
	File       usecase.UseCase[usecase.ReadCollectionFileRequest, *usecase.ReadCollectionFileResult]
}) *collectionController {
	return &collectionController{list: in.List, parameters: in.Parameters, file: in.File}
}

func (ctl *collectionController) Bind(g *gin.RouterGroup, v *validator.Validate) {
	g.GET("/collection", handle(ctl.list, bindQuery(v, func(_ *gin.Context, q pageRequest) usecase.ListCollectionsRequest {
		return usecase.ListCollectionsRequest{PageRequest: q.asPageRequest()}
	}), respondList(identity[usecase.Collection])))
	g.GET("/collection/:name/parameter", handle(ctl.parameters, bindQuery(v, func(c *gin.Context, q pageRequest) usecase.ListCollectionParametersRequest {
		return usecase.ListCollectionParametersRequest{Collection: c.Param("name"), PageRequest: q.asPageRequest()}
	}), respondList(identity[usecase.CollectionParameter])))
	g.GET("/collection/:name/file", handle(ctl.file, bindQuery(v, func(c *gin.Context, q readCollectionFileRequest) usecase.ReadCollectionFileRequest {
		return usecase.ReadCollectionFileRequest{Collection: c.Param("name"), Path: q.Path}
	}), func(c *gin.Context, out *usecase.ReadCollectionFileResult) error {
		c.Data(http.StatusOK, contentTypeText, []byte(out.Text))
		return nil
	}))
}
