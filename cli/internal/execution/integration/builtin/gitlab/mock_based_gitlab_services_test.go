package gitlab

import (
	"bytes"

	"github.com/stretchr/testify/mock"
	gl "gitlab.com/gitlab-org/api/client-go"
)

// Each mock embeds the client-go interface it stands for and implements only the methods
// the tests call: any other method panics on the nil interface. The variadic request
// options are matched as one argument.

type MockBasedPipelinesService struct {
	mock.Mock
	gl.PipelinesServiceInterface
}

func (m *MockBasedPipelinesService) GetPipeline(pid any, pipeline int64, options ...gl.RequestOptionFunc) (*gl.Pipeline, *gl.Response, error) {
	args := m.Called(pid, pipeline, options)
	v, _ := args.Get(0).(*gl.Pipeline)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedPipelinesService) CancelPipelineBuild(pid any, pipeline int64, options ...gl.RequestOptionFunc) (*gl.Pipeline, *gl.Response, error) {
	args := m.Called(pid, pipeline, options)
	v, _ := args.Get(0).(*gl.Pipeline)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedPipelinesService) ListProjectPipelines(pid any, opt *gl.ListProjectPipelinesOptions, options ...gl.RequestOptionFunc) ([]*gl.PipelineInfo, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).([]*gl.PipelineInfo)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedPipelinesService) CreatePipeline(pid any, opt *gl.CreatePipelineOptions, options ...gl.RequestOptionFunc) (*gl.Pipeline, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).(*gl.Pipeline)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedJobsService struct {
	mock.Mock
	gl.JobsServiceInterface
}

func (m *MockBasedJobsService) ListPipelineJobs(pid any, pipelineID int64, opts *gl.ListJobsOptions, options ...gl.RequestOptionFunc) ([]*gl.Job, *gl.Response, error) {
	args := m.Called(pid, pipelineID, opts, options)
	v, _ := args.Get(0).([]*gl.Job)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedJobsService) PlayJob(pid any, jobID int64, opt *gl.PlayJobOptions, options ...gl.RequestOptionFunc) (*gl.Job, *gl.Response, error) {
	args := m.Called(pid, jobID, opt, options)
	v, _ := args.Get(0).(*gl.Job)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedJobsService) DownloadSingleArtifactsFile(pid any, jobID int64, artifactPath string, options ...gl.RequestOptionFunc) (*bytes.Reader, *gl.Response, error) {
	args := m.Called(pid, jobID, artifactPath, options)
	v, _ := args.Get(0).(*bytes.Reader)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedCommitsService struct {
	mock.Mock
	gl.CommitsServiceInterface
}

func (m *MockBasedCommitsService) CreateCommit(pid any, opt *gl.CreateCommitOptions, options ...gl.RequestOptionFunc) (*gl.Commit, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).(*gl.Commit)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedBranchesService struct {
	mock.Mock
	gl.BranchesServiceInterface
}

func (m *MockBasedBranchesService) GetBranch(pid any, branch string, options ...gl.RequestOptionFunc) (*gl.Branch, *gl.Response, error) {
	args := m.Called(pid, branch, options)
	v, _ := args.Get(0).(*gl.Branch)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedBranchesService) DeleteBranch(pid any, branch string, options ...gl.RequestOptionFunc) (*gl.Response, error) {
	args := m.Called(pid, branch, options)
	resp, _ := args.Get(0).(*gl.Response)
	return resp, args.Error(1)
}

type MockBasedMergeRequestsService struct {
	mock.Mock
	gl.MergeRequestsServiceInterface
}

func (m *MockBasedMergeRequestsService) UpdateMergeRequest(pid any, mergeRequest int64, opt *gl.UpdateMergeRequestOptions, options ...gl.RequestOptionFunc) (*gl.MergeRequest, *gl.Response, error) {
	args := m.Called(pid, mergeRequest, opt, options)
	v, _ := args.Get(0).(*gl.MergeRequest)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedMergeRequestsService) CreateMergeRequest(pid any, opt *gl.CreateMergeRequestOptions, options ...gl.RequestOptionFunc) (*gl.MergeRequest, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).(*gl.MergeRequest)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedMergeRequestsService) GetMergeRequest(pid any, mergeRequest int64, opt *gl.GetMergeRequestsOptions, options ...gl.RequestOptionFunc) (*gl.MergeRequest, *gl.Response, error) {
	args := m.Called(pid, mergeRequest, opt, options)
	v, _ := args.Get(0).(*gl.MergeRequest)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedMergeRequestsService) CreateMergeRequestPipeline(pid any, mergeRequest int64, options ...gl.RequestOptionFunc) (*gl.PipelineInfo, *gl.Response, error) {
	args := m.Called(pid, mergeRequest, options)
	v, _ := args.Get(0).(*gl.PipelineInfo)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedRepositoryFilesService struct {
	mock.Mock
	gl.RepositoryFilesServiceInterface
}

func (m *MockBasedRepositoryFilesService) GetFile(pid any, fileName string, opt *gl.GetFileOptions, options ...gl.RequestOptionFunc) (*gl.File, *gl.Response, error) {
	args := m.Called(pid, fileName, opt, options)
	v, _ := args.Get(0).(*gl.File)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedRepositoryFilesService) GetFileMetaData(pid any, fileName string, opt *gl.GetFileMetaDataOptions, options ...gl.RequestOptionFunc) (*gl.File, *gl.Response, error) {
	args := m.Called(pid, fileName, opt, options)
	v, _ := args.Get(0).(*gl.File)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedProjectsService struct {
	mock.Mock
	gl.ProjectsServiceInterface
}

func (m *MockBasedProjectsService) GetProject(pid any, opt *gl.GetProjectOptions, options ...gl.RequestOptionFunc) (*gl.Project, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).(*gl.Project)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

type MockBasedGraphQL struct {
	mock.Mock
	gl.GraphQLInterface
}

func (m *MockBasedGraphQL) Do(query gl.GraphQLQuery, response any, options ...gl.RequestOptionFunc) (*gl.Response, error) {
	args := m.Called(query, response, options)
	resp, _ := args.Get(0).(*gl.Response)
	return resp, args.Error(1)
}

type MockBasedProjectVariablesService struct {
	mock.Mock
	gl.ProjectVariablesServiceInterface
}

func (m *MockBasedProjectVariablesService) ListVariables(pid any, opt *gl.ListProjectVariablesOptions, options ...gl.RequestOptionFunc) ([]*gl.ProjectVariable, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).([]*gl.ProjectVariable)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedProjectVariablesService) CreateVariable(pid any, opt *gl.CreateProjectVariableOptions, options ...gl.RequestOptionFunc) (*gl.ProjectVariable, *gl.Response, error) {
	args := m.Called(pid, opt, options)
	v, _ := args.Get(0).(*gl.ProjectVariable)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedProjectVariablesService) UpdateVariable(pid any, key string, opt *gl.UpdateProjectVariableOptions, options ...gl.RequestOptionFunc) (*gl.ProjectVariable, *gl.Response, error) {
	args := m.Called(pid, key, opt, options)
	v, _ := args.Get(0).(*gl.ProjectVariable)
	resp, _ := args.Get(1).(*gl.Response)
	return v, resp, args.Error(2)
}

func (m *MockBasedProjectVariablesService) RemoveVariable(pid any, key string, opt *gl.RemoveProjectVariableOptions, options ...gl.RequestOptionFunc) (*gl.Response, error) {
	args := m.Called(pid, key, opt, options)
	resp, _ := args.Get(0).(*gl.Response)
	return resp, args.Error(1)
}
