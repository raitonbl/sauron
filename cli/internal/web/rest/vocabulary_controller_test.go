package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func vocabularyRouteCases(t *testing.T) []routeCase {
	t.Helper()
	vocabulary := sample[usecase.Vocabulary](t, "vocabulary.json")
	return []routeCase{
		{
			name: "vocabulary, JSON", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/json",
			arrange: func(m *fixtureMocks) {
				m.GetVocabulary.On("Execute", mock.Anything, usecase.GetVocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/json"},
			assertBody: func(t *testing.T, body []byte) {
				t.Helper()
				exactBody(encodeVocabulary(t, &vocabulary, usecase.VocabularyFormatJSON))(t, body)
				assertGolden(t, "vocabulary.json", body)
			},
		},
		{
			name: "vocabulary, YAML", method: http.MethodGet, target: BasePath + "/vocabulary", accept: "application/yaml, */*",
			arrange: func(m *fixtureMocks) {
				m.GetVocabulary.On("Execute", mock.Anything, usecase.GetVocabularyRequest{}).Return(&vocabulary, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": "application/yaml"},
			assertBody: exactBody(encodeVocabulary(t, &vocabulary, usecase.VocabularyFormatYAML)),
		},
	}
}

func TestVocabularyController(t *testing.T) {
	runRoutes(t, vocabularyRouteCases(t))
}
