package mcp

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectusecase "github.com/raitonbl/sauron/cli/internal/project/usecase"
)

var update = flag.Bool("update", false, "rewrite testdata/golden")

const testSecret = "s3cr3t"

func testMask(s string) string {
	return strings.ReplaceAll(s, testSecret, "***")
}

func unprimed[R, O any]() appusecase.UseCase[R, O] {
	return &usecasemock.MockBasedUseCase[R, O]{}
}

// Every use case is a mock with no expectation, so any call fails the test.
func newTestParams() serverParams {
	return serverParams{
		Config:          Config{Name: "sauron", Version: "1.0.0", Mask: testMask},
		Info:            unprimed[consoleusecase.GetInfoRequest, *consoleusecase.GetInfoResult](),
		Vocabulary:      unprimed[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult](),
		Plugins:         unprimed[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult](),
		Projects:        unprimed[consoleusecase.ListProjectsRequest, *consoleusecase.ListProjectsResult](),
		Project:         unprimed[projectusecase.GetProjectRequest, *projectusecase.GetProjectResult](),
		AddProject:      unprimed[projectusecase.AddProjectRequest, *projectusecase.AddProjectResult](),
		FetchProject:    unprimed[projectusecase.FetchProjectRequest, *projectusecase.FetchProjectResult](),
		UpdateProject:   unprimed[projectusecase.UpdateProjectRequest, *projectusecase.UpdateProjectResult](),
		RemoveProject:   unprimed[projectusecase.RemoveProjectRequest, *projectusecase.RemoveProjectResult](),
		ProjectFile:     unprimed[projectusecase.ReadProjectFileRequest, *projectusecase.ReadProjectFileResult](),
		Features:        unprimed[executionusecase.ListFeaturesRequest, *executionusecase.ListFeaturesResult](),
		Scenarios:       unprimed[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult](),
		Parameters:      unprimed[executionusecase.ListProjectParametersRequest, *executionusecase.ListProjectParametersResult](),
		Presets:         unprimed[executionusecase.ListProjectPresetsRequest, *executionusecase.ListProjectPresetsResult](),
		CreatePreset:    unprimed[executionusecase.CreateProjectPresetRequest, *executionusecase.CreateProjectPresetResult](),
		UpdatePreset:    unprimed[executionusecase.UpdateProjectPresetRequest, *executionusecase.UpdateProjectPresetResult](),
		RemovePreset:    unprimed[executionusecase.RemoveProjectPresetRequest, *executionusecase.RemoveProjectPresetResult](),
		Validate:        unprimed[executionusecase.ValidateRequest, *executionusecase.ValidateResult](),
		StartExecution:  unprimed[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult](),
		Execution:       unprimed[executionusecase.GetExecutionRequest, *executionusecase.GetExecutionResult](),
		Executions:      unprimed[executionusecase.ListExecutionsRequest, *executionusecase.ListExecutionsResult](),
		CancelExecution: unprimed[executionusecase.CancelExecutionRequest, *executionusecase.CancelExecutionResult](),
		DeleteExecution: unprimed[executionusecase.DeleteExecutionRequest, *executionusecase.DeleteExecutionResult](),
		ScenarioLog:     unprimed[executionusecase.ReadScenarioLogRequest, *executionusecase.ReadScenarioLogResult](),
		WaitExecution:   unprimed[executionusecase.WaitExecutionRequest, *executionusecase.WaitExecutionResult](),
	}
}

// Replaces *field with a mock that answers req once with out and err.
func expect[R, O any](t *testing.T, field *appusecase.UseCase[R, O], req R, out O, err error) {
	t.Helper()
	m := &usecasemock.MockBasedUseCase[R, O]{}
	m.On("Execute", mock.Anything, req).Return(out, err).Once()
	*field = m
	t.Cleanup(func() { m.AssertExpectations(t) })
}

// Connects a client to a server built from in, over an in-memory pipe.
func connect(t *testing.T, in serverParams, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	s := newServer(in)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := s.sdk.Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, opts).Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// got is compared as it is; -update rewrites testdata/golden/<name>.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text
}
