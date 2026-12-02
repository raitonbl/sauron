package rest

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

type vocabularyController struct {
	get appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]
}

func newVocabularyController(get appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) *vocabularyController {
	return &vocabularyController{get: get}
}

// Relays Encode's bytes, identical to export vocabulary's, so the JSON is not json/v2's.
// They are buffered so that an encoding error is still a JSON 500.
func (ctl *vocabularyController) Bind(g *gin.RouterGroup, _ *validator.Validate) {
	g.GET("/vocabulary", handle(ctl.get, emptyRequest[executionusecase.GetVocabularyRequest], func(c *gin.Context, v *executionusecase.Vocabulary) error {
		format, contentType := appusecase.DocumentFormatJSON, "application/json"
		if strings.Contains(c.GetHeader("Accept"), "application/yaml") {
			format, contentType = appusecase.DocumentFormatYAML, "application/yaml"
		}
		var buf bytes.Buffer
		if err := v.Encode(&buf, format); err != nil {
			return err
		}
		c.Data(http.StatusOK, contentType, buf.Bytes())
		return nil
	}))
}
