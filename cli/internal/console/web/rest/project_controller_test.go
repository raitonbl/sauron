package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

const projectFileText = "Feature: Deploy\n\n  Scenario: The pipeline passes\n    Given a pipeline for \"{{ .Parameters.version }}\"\n"

func projectRouteCases(t *testing.T) []routeCase {
	t.Helper()
	parameters := []executionusecase.ProjectParameter{
		{
			Name: "environment", NumberOfScenarios: 3, Schema: executionusecase.ParameterSchema{Type: "string", Enum: []any{"dev", "staging", "prod"}},
			Default: new("dev"), Description: "Where the release goes.", Examples: []string{"staging"},
		},
		{Name: "replicas", NumberOfScenarios: 12, Schema: executionusecase.ParameterSchema{Type: "integer", Minimum: new(1.0), Maximum: new(5.0)}},
	}
	tooLarge := &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
	return []routeCase{
		{
			name: "parameters", method: http.MethodGet, target: BasePath + "/project/features/parameter?limit=2&commit=0123abc&scenario=deploy.feature&scenario=a.feature%3AName",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, executionusecase.ListProjectParametersRequest{
					Project: "features", Commit: "0123abc", Scenario: []string{"deploy.feature", "a.feature:Name"}, PageRequest: appusecase.PageRequest{Limit: 2},
				}).Return(&appusecase.Page[executionusecase.ProjectParameter]{Items: parameters, Total: 3}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "3", "X-Result-Count": "2"}, assertBody: goldenBody("project-parameter-list.json"),
		},
		{
			name: "the parameters of an unknown project", method: http.MethodGet, target: BasePath + "/project/missing/parameter",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, executionusecase.ListProjectParametersRequest{Project: "missing"}).
					Return(nil, sampleError(t, appusecase.CodeNotFound, appusecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: errorBody(appusecase.CodeNotFound),
		},
		{
			name: "a file", method: http.MethodGet, target: BasePath + "/project/features/file?path=deploy.feature&commit=0123abc",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, projectusecase.ReadProjectFileRequest{Project: "features", Commit: "0123abc", Path: "deploy.feature"}).
					Return(&projectusecase.ReadProjectFileResult{Text: projectFileText}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"Content-Type": contentTypeText},
			assertBody: func(t *testing.T, body []byte) { t.Helper(); assertGoldenBytes(t, "project-file.txt", body) },
		},
		{
			name: "a file that is too large", method: http.MethodGet, target: BasePath + "/project/features/file?path=large.feature",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, projectusecase.ReadProjectFileRequest{Project: "features", Path: "large.feature"}).Return(nil, tooLarge).Once()
			},
			wantStatus: http.StatusRequestEntityTooLarge, assertBody: errorBody(appusecase.CodeFileTooLarge),
		},
		{
			name: "a project's ref changed", method: http.MethodPatch, target: BasePath + "/project/features", body: `{"ref":"release"}`,
			arrange: func(m *fixtureMocks) {
				m.UpdateProject.On("Execute", mock.Anything, projectusecase.UpdateProjectRequest{Name: "features", Ref: "release"}).
					Return(&projectusecase.Project{Name: "features", Kind: "git", Path: "/home/dev/.sauron/projects/features", Tags: []string{}, Ref: "release"}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: jsonBodyField("href", BasePath+"/project/features"),
		},
		{
			name: "a project's other member changed", method: http.MethodPatch, target: BasePath + "/project/features", body: `{"ref":"release","uri":"x"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(fieldError("uri", codeAttributeNotPatchable, "only ref can be changed")),
		},
		{
			name: "a project patched without a ref", method: http.MethodPatch, target: BasePath + "/project/features", body: `{"ref":1}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(fieldError("ref", appusecase.CodeInvalidRequest, "a branch, tag or commit is required")),
		},
	}
}

func TestProjectController(t *testing.T) {
	runRoutes(t, projectRouteCases(t))
}
