package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func vocabularyRouteCases(t *testing.T) []routeCase {
	t.Helper()
	vocabulary := sample[executionusecase.Vocabulary](t, "vocabulary.json")
	return []routeCase{
		{
			name: "vocabulary, JSON", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/json",
			arrange: func(m *fixtureMocks) {
				m.GetVocabulary.On("Execute", mock.Anything, executionusecase.GetVocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/json"},
			assertBody: func(t *testing.T, body []byte) {
				t.Helper()
				exactBody(encodeVocabulary(t, &vocabulary, appusecase.DocumentFormatJSON))(t, body)
				assertGolden(t, "vocabulary.json", body)
			},
		},
		{
			name: "vocabulary, YAML", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/yaml, */*",
			arrange: func(m *fixtureMocks) {
				m.GetVocabulary.On("Execute", mock.Anything, executionusecase.GetVocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/yaml"},
			assertBody: exactBody(encodeVocabulary(t, &vocabulary, appusecase.DocumentFormatYAML)),
		},
	}
}

func TestVocabularyController(t *testing.T) {
	runRoutes(t, vocabularyRouteCases(t))
}
