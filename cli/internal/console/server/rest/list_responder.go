package rest

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func respondList[T, V any](view func(c *gin.Context, item T) V) responder[*appusecase.Page[T]] {
	return func(c *gin.Context, page *appusecase.Page[T]) error {
		items := make([]V, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, view(c, item))
		}
		body, err := encode(items)
		if err != nil {
			return err
		}
		c.Header("X-Total-Count", strconv.Itoa(page.Total))
		c.Header("X-Result-Count", strconv.Itoa(len(items)))
		setEventID(c, page.EventID)
		c.Data(http.StatusOK, contentTypeJSON, body)
		return nil
	}
}

func identity[T any](_ *gin.Context, item T) T {
	return item
}
