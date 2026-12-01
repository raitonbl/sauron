package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const collectionFileText = "Feature: Deploy\n\n  Scenario: The pipeline passes\n    Given a pipeline for \"{{ .Parameters.version }}\"\n"

func collectionRouteCases(t *testing.T) []routeCase {
	t.Helper()
	collections := sample[[]usecase.Collection](t, "collection-list.json")
	parameters := []usecase.CollectionParameter{
		{
			Name: "environment", NumberOfScenarios: 3, Schema: usecase.ParameterSchema{Type: "string", Enum: []any{"dev", "staging", "prod"}},
			Default: new("dev"), Description: "Where the release goes.", Examples: []string{"staging"},
		},
		{Name: "replicas", NumberOfScenarios: 12, Schema: usecase.ParameterSchema{Type: "integer", Minimum: new(1.0), Maximum: new(5.0)}},
	}
	tooLarge := &usecase.Error{Kind: usecase.ErrorKindTooLarge, Code: usecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
	return []routeCase{
		{
			name: "collection", method: http.MethodGet, target: BasePath + "/collection?offset=1&limit=3",
			arrange: func(m *fixtureMocks) {
				m.ListCollections.On("Execute", mock.Anything, usecase.ListCollectionsRequest{Offset: 1, Limit: 3}).
					Return(&usecase.Page[usecase.Collection]{Items: collections, Total: len(collections) + 1}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "4"}, assertBody: goldenBody("collection-list.json"),
		},
		{
			name: "parameters", method: http.MethodGet, target: BasePath + "/collection/features/parameter?limit=2",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, usecase.ListCollectionParametersRequest{Collection: "features", PageRequest: usecase.PageRequest{Limit: 2}}).
					Return(&usecase.Page[usecase.CollectionParameter]{Items: parameters, Total: 3}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "3", "X-Result-Count": "2"}, assertBody: goldenBody("collection-parameter-list.json"),
		},
		{
			name: "the parameters of an unknown collection", method: http.MethodGet, target: BasePath + "/collection/missing/parameter",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, usecase.ListCollectionParametersRequest{Collection: "missing"}).
					Return(nil, sampleError(t, usecase.CodeNotFound, usecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: errorBody(usecase.CodeNotFound),
		},
		{
			name: "a file", method: http.MethodGet, target: BasePath + "/collection/features/file?path=nested%2Fdeploy.feature",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, usecase.ReadCollectionFileRequest{Collection: "features", Path: "nested/deploy.feature"}).
					Return(&usecase.ReadCollectionFileResult{Text: collectionFileText}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": contentTypeText},
			assertBody: func(t *testing.T, body []byte) { t.Helper(); assertGoldenBytes(t, "collection-file.txt", body) },
		},
		{
			name: "a file that is too large", method: http.MethodGet, target: BasePath + "/collection/features/file?path=large.feature",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, usecase.ReadCollectionFileRequest{Collection: "features", Path: "large.feature"}).Return(nil, tooLarge).Once()
			},
			wantStatus: http.StatusRequestEntityTooLarge, assertBody: errorBody(usecase.CodeFileTooLarge),
		},
		{
			name: "a missing file", method: http.MethodGet, target: BasePath + "/collection/features/file?path=missing.feature",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, usecase.ReadCollectionFileRequest{Collection: "features", Path: "missing.feature"}).
					Return(nil, sampleError(t, usecase.CodeNotFound, usecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: errorBody(usecase.CodeNotFound),
		},
	}
}

func TestCollectionController(t *testing.T) {
	runRoutes(t, collectionRouteCases(t))
}
