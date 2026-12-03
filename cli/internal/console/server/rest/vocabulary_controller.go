package rest

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

// Relays Encode's bytes, identical to export vocabulary's, so the JSON is not json/v2's.
// They are buffered so that an encoding error is still a JSON 500.
func newVocabularyController(get appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) controllerFunc {
	return func(g *gin.RouterGroup, _ *validator.Validate) {
		g.GET("/vocabulary", handle(get, emptyRequest[executionusecase.GetVocabularyRequest], func(c *gin.Context, v *executionusecase.Vocabulary) error {
			format, contentType := appusecase.DocumentFormatJSON, "application/json"
			if strings.Contains(c.GetHeader("Accept"), "application/yaml") {
				format, contentType = appusecase.DocumentFormatYAML, "application/yaml"
			}
			b, err := v.Encode(format)
			if err != nil {
				return err
			}
			c.Data(http.StatusOK, contentType, b)
			return nil
		}))
	}
}
