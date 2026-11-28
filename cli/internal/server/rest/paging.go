package rest

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// pageQuery is embedded by every list's query struct. Its fields are strings so that every bad
// value is a validator detail, reported together; max=18 keeps a valid value inside an int.
type pageQuery struct {
	Offset string `form:"offset" binding:"omitempty,number,max=18"`
	Limit  string `form:"limit"  binding:"omitempty,number,max=18,startsnotwith=0"`
}

// request reads a validated query: absent is 0, and a limit of 0 is all.
func (p pageQuery) request() usecase.PageRequest {
	offset, _ := strconv.Atoi(p.Offset)
	limit, _ := strconv.Atoi(p.Limit)
	return usecase.PageRequest{Offset: offset, Limit: limit}
}

func respondList[T, V any](view func(c *gin.Context, item T) V) responder[*usecase.Page[T]] {
	return func(c *gin.Context, page *usecase.Page[T]) error {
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
