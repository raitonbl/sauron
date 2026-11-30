package rest

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type vocabularyController struct {
	get usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]
}

func newVocabularyController(get usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]) *vocabularyController {
	return &vocabularyController{get: get}
}

// Relays Encode's bytes, identical to export vocabulary's, so the JSON is not json/v2's.
// They are buffered so that an encoding error is still a JSON 500.
func (ctl *vocabularyController) Bind(g *gin.RouterGroup, _ *validator.Validate) {
	g.GET("/vocabulary", handle(ctl.get, emptyRequest[usecase.GetVocabularyRequest], func(c *gin.Context, v *usecase.Vocabulary) error {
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
	}))
}
