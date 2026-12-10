package rest

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

const (
	addProjectBodyFixture    = "project-add.json"
	browseBodyFixture        = "repository-tree-request.json"
	updateProjectBodyFixture = "project-update.json"
	saveValuesBodyFixture    = "project-value-request.json"
)

const projectFileText = "Feature: Deploy\n\n  Scenario: The pipeline passes\n    Given a pipeline for \"{{ .Parameters.version }}\"\n"

func projectRouteCases(t *testing.T) []routeCase {
	t.Helper()
	parameters := []executionusecase.ProjectParameter{
		{
			Name: "environment", NumberOfScenarios: 3, Schema: executionusecase.ParameterSchema{Type: "string", Enum: []any{"dev", "staging", "prod"}},
			ValueSource: "default", Default: new("dev"), Description: "Where the release goes.", Examples: []string{"staging"},
		},
		{Name: "replicas", NumberOfScenarios: 12, Schema: executionusecase.ParameterSchema{Type: "integer", Minimum: new(1.0), Maximum: new(5.0)}, Required: true},
	}
	gitProject := projectusecase.Project{
		Name: "ci", Kind: "git", Path: "/home/dev/.sauron/projects/ci", Description: "CI pipelines of Acme", Tags: []string{"release", "smoke"},
		NumberOfFeatures: 5, URI: "https://git.example/acme/ci.git", Ref: "main", SubPath: "features",
		AddedAt: time.Date(2026, time.November, 20, 10, 15, 0, 0, time.UTC),
	}
	types := []executionusecase.ProjectType{
		{
			Name: "version", Schema: executionusecase.ParameterSchema{Type: "string", Pattern: `^[0-9]+\.[0-9]+\.[0-9]+$`},
			Description: "A release number.", Examples: []string{"0.1.0"},
		},
		{Name: "zone", Schema: executionusecase.ParameterSchema{Type: "string", Enum: []any{"eu", "us"}}},
	}
	gotProject := gitProject
	gotProject.PresetsChanged = true
	localProject := projectusecase.Project{Name: "features", Kind: "local", Path: "/home/dev/.sauron/projects/features", Tags: []string{}, NumberOfFeatures: 3}
	items := projectItems(t, gitProject, localProject)
	addBody := string(goldenFile(t, addProjectBodyFixture))
	addRequest := projectusecase.AddProjectRequest{
		URI: gitProject.URI, Ref: "main", SubPath: "features", Name: "ci", Description: gitProject.Description, Tags: gitProject.Tags,
	}
	treeBody := string(goldenFile(t, browseBodyFixture))
	tree := &projectusecase.BrowseRepositoryResult{
		Commit: "0123abcdef0123abcdef0123abcdef0123abcdef",
		Folder: []projectusecase.RepositoryFolder{
			{Path: "", NumberOfFeatures: 0},
			{
				Path: "features", NumberOfFeatures: 5, Index: true, IndexFile: "index.yaml", ValuesFile: "values.yaml",
				NumberOfScenarios: new(27), NumberOfParameters: new(2), NumberOfTypes: new(0),
				Name: "ci", Description: "CI pipelines of Acme", Tags: []string{"release", "smoke"},
			},
		},
	}
	conflict := func(code string) error { return sampleError(t, code, appusecase.ErrorKindConflict) }
	gitFailed := sampleError(t, appusecase.CodeGitFailed, appusecase.ErrorKindInvalid)
	tooLarge := &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
	return []routeCase{
		{
			name: "list", method: http.MethodGet, target: BasePath + "/project?offset=1&limit=2",
			arrange: func(m *fixtureMocks) {
				m.ListProjects.On("Execute", mock.Anything, consoleusecase.ListProjectsRequest{PageRequest: appusecase.PageRequest{Offset: 1, Limit: 2}}).
					Return(&appusecase.Page[consoleusecase.ProjectItem]{Items: items, Total: 3, EventID: eventID}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "3", "X-Result-Count": "2", "X-Event-Id": eventID},
			assertBody: goldenBody("project-list.json"),
		},
		{
			name: "add", method: http.MethodPost, target: BasePath + "/project", body: addBody,
			arrange: func(m *fixtureMocks) {
				m.AddProject.On("Execute", mock.Anything, addRequest).Return(&gitProject, nil).Once()
			},
			wantStatus: http.StatusCreated, wantHeader: map[string]string{"Location": BasePath + "/project/ci"}, assertBody: goldenBody("project.json"),
		},
		{
			name: "add without a uri and a name", method: http.MethodPost, target: BasePath + "/project", body: `{}`,
			arrange: func(m *fixtureMocks) {
				m.AddProject.On("Execute", mock.Anything, projectusecase.AddProjectRequest{}).
					Return(nil, appusecase.InvalidRequest("refused", []appusecase.FieldError{requiredField("uri"), requiredField("name")})).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(requiredField("uri"), requiredField("name")),
		},
		{
			name: "add with a name taken", method: http.MethodPost, target: BasePath + "/project", body: addBody,
			arrange: func(m *fixtureMocks) {
				m.AddProject.On("Execute", mock.Anything, addRequest).Return(nil, conflict(appusecase.CodeProjectNameTaken)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/PROJECT_NAME_TAKEN.json"),
		},
		{
			name: "add when git fails", method: http.MethodPost, target: BasePath + "/project", body: addBody,
			arrange: func(m *fixtureMocks) {
				m.AddProject.On("Execute", mock.Anything, addRequest).Return(nil, gitFailed).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/GIT_FAILED.json"),
		},
		{
			name: "get", method: http.MethodGet, target: BasePath + "/project/ci",
			arrange: func(m *fixtureMocks) {
				m.GetProject.On("Execute", mock.Anything, projectusecase.GetProjectRequest{Name: "ci"}).Return(&gotProject, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("project-get.json"),
		},
		{
			name: "get a project that does not exist", method: http.MethodGet, target: BasePath + "/project/missing",
			arrange: func(m *fixtureMocks) {
				m.GetProject.On("Execute", mock.Anything, projectusecase.GetProjectRequest{Name: "missing"}).
					Return(nil, sampleError(t, appusecase.CodeNotFound, appusecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: goldenBody("error/NOT_FOUND.json"),
		},
		{
			name: "remove", method: http.MethodDelete, target: BasePath + "/project/ci",
			arrange: func(m *fixtureMocks) {
				m.RemoveProject.On("Execute", mock.Anything, projectusecase.RemoveProjectRequest{Name: "ci"}).Return(&projectusecase.RemoveProjectResult{}, nil).Once()
			},
			wantStatus: http.StatusNoContent, assertBody: exactBody(nil),
		},
		{
			name: "remove while an execution runs", method: http.MethodDelete, target: BasePath + "/project/ci",
			arrange: func(m *fixtureMocks) {
				m.RemoveProject.On("Execute", mock.Anything, projectusecase.RemoveProjectRequest{Name: "ci"}).Return(nil, conflict(appusecase.CodeProjectRunning)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/PROJECT_RUNNING.json"),
		},
		{
			name: "fetch", method: http.MethodPost, target: BasePath + "/project/ci/fetch",
			arrange: func(m *fixtureMocks) {
				m.FetchProject.On("Execute", mock.Anything, projectusecase.FetchProjectRequest{Name: "ci"}).
					Return(&projectusecase.FetchProjectResult{Commit: tree.Commit}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("project-fetch.json"),
		},
		{
			name: "fetch of a local project", method: http.MethodPost, target: BasePath + "/project/features/fetch",
			arrange: func(m *fixtureMocks) {
				m.FetchProject.On("Execute", mock.Anything, projectusecase.FetchProjectRequest{Name: "features"}).Return(&projectusecase.FetchProjectResult{}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: jsonBody(`{}`),
		},
		{
			name: "fetch when git fails", method: http.MethodPost, target: BasePath + "/project/ci/fetch",
			arrange: func(m *fixtureMocks) {
				m.FetchProject.On("Execute", mock.Anything, projectusecase.FetchProjectRequest{Name: "ci"}).Return(nil, gitFailed).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/GIT_FAILED.json"),
		},
		{
			name: "browse a repository", method: http.MethodPost, target: BasePath + "/repository/tree", body: treeBody,
			arrange: func(m *fixtureMocks) {
				m.BrowseRepository.On("Execute", mock.Anything, projectusecase.BrowseRepositoryRequest{URI: gitProject.URI, Ref: "main"}).Return(tree, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("repository-tree.json"),
		},
		{
			name: "browse without a uri", method: http.MethodPost, target: BasePath + "/repository/tree", body: `{}`,
			arrange: func(m *fixtureMocks) {
				m.BrowseRepository.On("Execute", mock.Anything, projectusecase.BrowseRepositoryRequest{}).
					Return(nil, appusecase.InvalidRequest("refused", []appusecase.FieldError{requiredField("uri")})).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(requiredField("uri")),
		},
		{
			name: "browse when git fails", method: http.MethodPost, target: BasePath + "/repository/tree", body: treeBody,
			arrange: func(m *fixtureMocks) {
				m.BrowseRepository.On("Execute", mock.Anything, projectusecase.BrowseRepositoryRequest{URI: gitProject.URI, Ref: "main"}).Return(nil, gitFailed).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/GIT_FAILED.json"),
		},
		{
			name: "parameters", method: http.MethodGet, target: BasePath + "/project/features/parameter?limit=2&commit=0123abc&scenario=deploy.feature&scenario=a.feature%3AName",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, executionusecase.ListProjectParametersRequest{
					Project: "features", Commit: "0123abc", Scenario: []string{"deploy.feature", "a.feature:Name"}, PageRequest: appusecase.PageRequest{Limit: 2},
				}).Return(&executionusecase.ListProjectParametersResult{Items: parameters, Total: 3}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "3", "X-Result-Count": "2"}, assertBody: goldenBody("project-parameter-list.json"),
		},
		{
			name: "no parameters", method: http.MethodGet, target: BasePath + "/project/features/parameter",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, executionusecase.ListProjectParametersRequest{Project: "features"}).
					Return(&executionusecase.ListProjectParametersResult{}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "0", "X-Result-Count": "0"}, assertBody: jsonBody(`[]`),
		},
		{
			name: "types", method: http.MethodGet, target: BasePath + "/project/features/type?limit=2&commit=0123abc",
			arrange: func(m *fixtureMocks) {
				m.ListTypes.On("Execute", mock.Anything, executionusecase.ListProjectTypesRequest{
					Project: "features", Commit: "0123abc", PageRequest: appusecase.PageRequest{Limit: 2},
				}).Return(&executionusecase.ListProjectTypesResult{Items: types, Total: 3}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "3", "X-Result-Count": "2"}, assertBody: goldenBody("project-type-list.json"),
		},
		{
			name: "no types", method: http.MethodGet, target: BasePath + "/project/features/type",
			arrange: func(m *fixtureMocks) {
				m.ListTypes.On("Execute", mock.Anything, executionusecase.ListProjectTypesRequest{Project: "features"}).
					Return(&executionusecase.ListProjectTypesResult{}, nil).Once()
			},
			wantStatus: http.StatusOK, wantHeader: map[string]string{"X-Total-Count": "0", "X-Result-Count": "0"}, assertBody: jsonBody(`[]`),
		},
		{
			name: "types with a limit that is not a number", method: http.MethodGet, target: BasePath + "/project/features/type?limit=abc",
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(fieldError("limit", appusecase.CodeInvalidRequest, "must be a whole number")),
		},
		{
			name: "the types of an unknown project", method: http.MethodGet, target: BasePath + "/project/missing/type",
			arrange: func(m *fixtureMocks) {
				m.ListTypes.On("Execute", mock.Anything, executionusecase.ListProjectTypesRequest{Project: "missing"}).
					Return(nil, sampleError(t, appusecase.CodeNotFound, appusecase.ErrorKindNotFound)).Once()
			},
			wantStatus: http.StatusNotFound, assertBody: errorBody(appusecase.CodeNotFound),
		},
		{
			name: "the types at a commit the clone left", method: http.MethodGet, target: BasePath + "/project/ci/type?commit=0123abc",
			arrange: func(m *fixtureMocks) {
				m.ListTypes.On("Execute", mock.Anything, executionusecase.ListProjectTypesRequest{Project: "ci", Commit: "0123abc"}).
					Return(nil, conflict(appusecase.CodeCommitChanged)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/COMMIT_CHANGED.json"),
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
			name: "the parameters at a commit the clone left", method: http.MethodGet, target: BasePath + "/project/ci/parameter?commit=0123abc",
			arrange: func(m *fixtureMocks) {
				m.ListParameters.On("Execute", mock.Anything, executionusecase.ListProjectParametersRequest{Project: "ci", Commit: "0123abc"}).
					Return(nil, conflict(appusecase.CodeCommitChanged)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/COMMIT_CHANGED.json"),
		},
		{
			name: "a file", method: http.MethodGet, target: BasePath + "/project/features/file?path=deploy.feature&commit=0123abc",
			arrange: func(m *fixtureMocks) {
				m.ReadFile.On("Execute", mock.Anything, projectusecase.ReadProjectFileRequest{Project: "features", Commit: "0123abc", Path: "deploy.feature"}).
					Return(&projectusecase.ReadProjectFileResult{MaskedText: projectFileText}, nil).Once()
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
			name: "a project's ref changed", method: http.MethodPatch, target: BasePath + "/project/features", body: string(goldenFile(t, updateProjectBodyFixture)),
			arrange: func(m *fixtureMocks) {
				m.UpdateProject.On("Execute", mock.Anything, projectusecase.UpdateProjectRequest{Name: "features", Ref: "release"}).
					Return(&projectusecase.Project{Name: "features", Kind: "git", Path: "/home/dev/.sauron/projects/features", Tags: []string{}, Ref: "release"}, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: jsonBodyField("href", BasePath+"/project/features"),
		},
		{
			name: "a project's other member changed", method: http.MethodPatch, target: BasePath + "/project/features", body: `{"ref":"release","uri":"x"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(fieldError("uri", appusecase.CodeAttributeNotPatchable, "only ref can be changed")),
		},
		{
			name: "a project's values saved", method: http.MethodPatch, target: BasePath + "/project/features/value", body: string(goldenFile(t, saveValuesBodyFixture)),
			arrange: func(m *fixtureMocks) {
				m.SaveValues.On("Execute", mock.Anything, executionusecase.SaveProjectValuesRequest{
					Project: "features", Values: map[string]*string{"environment": new("staging"), "replicas": new("3"), "region": nil},
				}).Return(&executionusecase.SaveProjectValuesResult{}, nil).Once()
			},
			wantStatus: http.StatusNoContent, assertBody: exactBody(nil),
		},
		{
			name: "a project's value that is not a text", method: http.MethodPatch, target: BasePath + "/project/features/value", body: `{"replicas":3,"on":true,"env":"dev"}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(
				fieldError("values.on", appusecase.CodeInvalidRequest, "a text, or null to remove the value"),
				fieldError("values.replicas", appusecase.CodeInvalidRequest, "a text, or null to remove the value"),
			),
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

// Home's cards as the services would join them from execution-list.json: the newest execution of each project, and
// its unfinished ones.
func projectItems(t *testing.T, projects ...projectusecase.Project) []consoleusecase.ProjectItem {
	t.Helper()
	executions := sample[[]executionusecase.Execution](t, "execution-list.json")
	items := make([]consoleusecase.ProjectItem, len(projects))
	for i, p := range projects {
		items[i].Project = p
		for _, e := range executions {
			if e.Project != p.Name {
				continue
			}
			items[i].NumberOfExecutions++
			if items[i].LatestExecution == nil || e.CreationDate.After(items[i].LatestExecution.CreationDate) {
				items[i].LatestExecution = new(e)
			}
			if !e.State.Finished() {
				items[i].NumberOfRunningExecutions++
			}
		}
	}
	return items
}

func TestSamplesOfProjectsAndExecutionsAgree(t *testing.T) {
	// Arrange
	listed := map[string]executionusecase.Execution{}
	for _, e := range sample[[]executionusecase.Execution](t, "execution-list.json") {
		listed[e.ID] = e
	}

	// Act
	cards := sample[[]consoleusecase.ProjectItem](t, "project-list.json")

	// Assert
	for _, card := range cards {
		t.Run(card.Name, func(t *testing.T) {
			require.NotNil(t, card.LatestExecution)
			assert.Equal(t, listed[card.LatestExecution.ID], *card.LatestExecution)
			assert.Equal(t, card.Name, card.LatestExecution.Project)
		})
	}
}
