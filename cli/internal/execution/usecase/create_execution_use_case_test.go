package usecase

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

var validOneFeature = &ValidateResult{State: validationOK, Feature: []ValidateFeature{{Path: "deploy.feature", Name: "Deploy", NumberOfScenarios: 1}}}

func validCreate(name string) CreateExecutionRequest {
	return CreateExecutionRequest{Name: name, Project: "features"}
}

// A work directory that holds one collection, features.
func newWorkDirectory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "features"), 0o750))
	return dir
}

type validateMock = usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]

type parametersMock = usecasemock.MockBasedUseCase[ListProjectParametersRequest, *ListProjectParametersResult]

func validates(validate *validateMock, result *ValidateResult, err error) {
	validate.On("Execute", mock.Anything, mock.Anything).Return(result, err).Once()
}

func TestCreateExecutionUseCase(t *testing.T) {
	limit := config.MachineConcurrencyLimit()
	aboveLimit := appusecase.FieldError{Field: "maximumConcurrency", Code: appusecase.CodeConcurrencyAboveLimit, Reason: "more than this machine's limit of " + strconv.Itoa(limit)}
	invalidCollection := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{
		{Path: "a.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "x"}}},
		{Path: "b.feature"},
	}}
	twoBadFiles := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{
		{Path: "a.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "x"}}},
		{Path: "b.feature"},
		{Path: "c.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "y"}}},
	}}
	nameTaken := appusecase.FieldError{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"}
	started := model.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
		Parameters: map[string]string{"version": "0.1.0"}, MaximumConcurrency: 1,
		State: model.ExecutionStateStarting, CreationDate: testNow, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
	}
	created := NewExecution(started)
	schedules := func(snapshot model.ExecutionSnapshot, err error) func(*testing.T, string, CreateExecutionRequest, *servicemock.MockBasedExecutionService, *validateMock) {
		return func(_ *testing.T, _ string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
			validates(validate, validOneFeature, nil)
			executions.On("Schedule", mock.Anything, mock.Anything).Return(snapshot, err).Once()
		}
	}
	noConflict := func(result *ValidateResult, err error) func(*testing.T, string, CreateExecutionRequest, *servicemock.MockBasedExecutionService, *validateMock) {
		return func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
			validates(validate, result, err)
			executions.On("Conflicts", mock.Anything, req.Name).Return(nil, nil).Once()
		}
	}
	valid := func(*testing.T) CreateExecutionRequest { return validCreate("Release check") }
	text := ParameterSchema{Type: config.TypeString}
	stages := ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "staging", "prod"}}
	replicas := ParameterSchema{Type: config.TypeInteger, Maximum: new(5.0)}
	tests := []struct {
		name           string
		req            func(t *testing.T) CreateExecutionRequest
		setup          func(t *testing.T, workDirectory string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock)
		used           []ProjectParameter
		neverCalled    []string
		want           *Execution
		wantKind       appusecase.ErrorKind
		wantCode       string
		wantReason     string
		wantMessage    string
		wantDetail     []appusecase.FieldError
		wantValidation any
	}{
		{
			name: "created",
			req: func(*testing.T) CreateExecutionRequest {
				return CreateExecutionRequest{
					Name: "  Release check ", Project: "features", Parameters: map[string]string{"version": "0.1.0", "unused": "x"},
					Tags: []string{" Release ", "smoke-1"}, Description: " Before the tag ",
				}
			},
			setup: func(_ *testing.T, workDirectory string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				validate.On("Execute", mock.Anything, ValidateRequest{Project: "features"}).Return(validOneFeature, nil).Once()
				executions.On("Schedule", mock.Anything, service.ExecutionSpec{
					Name:               "Release check",
					Path:               filepath.Join(workDirectory, "features"),
					Project:            "features",
					WorkDirectory:      workDirectory,
					Parameters:         map[string]string{"version": "0.1.0"},
					MaximumConcurrency: 1,
					Tags:               []string{"release", "smoke-1"},
					Description:        "Before the tag",
				}).Return(started, nil).Once()
			},
			used:        []ProjectParameter{{Name: "version", NumberOfScenarios: 1, Schema: text}},
			neverCalled: []string{"Conflicts"},
			want:        &created,
		},
		{
			name: "everything empty",
			req:  func(*testing.T) CreateExecutionRequest { return CreateExecutionRequest{} },
			setup: func(_ *testing.T, _ string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", mock.Anything, "").Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: name: is required; project: is required",
			wantDetail: []appusecase.FieldError{
				{Field: "name", Code: appusecase.CodeInvalidRequest, Reason: "is required"},
				{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: "is required"},
			},
		},
		{
			name: "a collection outside the work directory",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Project = ".."
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", mock.Anything, req.Name).Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: " + reasonCollectionNotAName,
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		},
		{
			name: "a collection the work directory does not hold",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Project = "smoke"
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", mock.Anything, req.Name).Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: " + reasonCollectionNotFound,
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionNotFound}},
		},
		{
			name: "concurrency below one",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = -1
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: maximumConcurrency: must be at least 1",
			wantDetail:  []appusecase.FieldError{{Field: "maximumConcurrency", Code: appusecase.CodeInvalidRequest, Reason: "must be at least 1"}},
		},
		{
			name: "concurrency above the machine's limit",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = limit + 1
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: maximumConcurrency: " + aboveLimit.Reason,
			wantDetail:  []appusecase.FieldError{aboveLimit},
		},
		{
			name: "parameter names",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"a-b": "1", "9x": "2", "ok": "3"}
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.9x: letters, digits and underscores only; parameters.a-b: letters, digits and underscores only",
			wantDetail: []appusecase.FieldError{
				{Field: "parameters.9x", Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
				{Field: "parameters.a-b", Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
			},
		},
		{
			name: "tags",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Tags = []string{"a", "b_c", "A", "d", "", strings.Repeat("e", 33)}
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: tags: more than 5 tags; tags.1: 1 to 32 lowercase letters, digits and dashes; tags.2: appears more than once; tags.4: 1 to 32 lowercase letters, digits and dashes; tags.5: 1 to 32 lowercase letters, digits and dashes",
			wantDetail: []appusecase.FieldError{
				{Field: "tags", Code: appusecase.CodeInvalidRequest, Reason: "more than 5 tags"},
				{Field: "tags.1", Code: appusecase.CodeInvalidRequest, Reason: "1 to 32 lowercase letters, digits and dashes"},
				{Field: "tags.2", Code: appusecase.CodeInvalidRequest, Reason: "appears more than once"},
				{Field: "tags.4", Code: appusecase.CodeInvalidRequest, Reason: "1 to 32 lowercase letters, digits and dashes"},
				{Field: "tags.5", Code: appusecase.CodeInvalidRequest, Reason: "1 to 32 lowercase letters, digits and dashes"},
			},
		},
		{
			name: "a description of 280 characters",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Description = strings.Repeat("é", 280)
				return req
			},
			setup:       schedules(started, nil),
			neverCalled: []string{"Conflicts"},
			want:        &created,
		},
		{
			name: "a description over 280 characters",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Description = strings.Repeat("é", 281)
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: description: more than 280 characters",
			wantDetail:  []appusecase.FieldError{{Field: "description", Code: appusecase.CodeInvalidRequest, Reason: "more than 280 characters"}},
		},
		{
			name: "parameters the collection uses, missing or empty",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"env": "", "unused": "x"}
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			used:        []ProjectParameter{{Name: "env", NumberOfScenarios: 2, Schema: text}, {Name: "version", NumberOfScenarios: 1, Schema: text}},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.env: needs a value; parameters.version: needs a value",
			wantDetail: []appusecase.FieldError{
				{Field: "parameters.env", Code: appusecase.CodeInvalidRequest, Reason: "needs a value"},
				{Field: "parameters.version", Code: appusecase.CodeInvalidRequest, Reason: "needs a value"},
			},
		},
		{
			name: "a parameter of whitespace only",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"env": " \t\n", "version": " 1.0 "}
				return req
			},
			setup:       noConflict(validOneFeature, nil),
			used:        []ProjectParameter{{Name: "env", NumberOfScenarios: 2, Schema: text}, {Name: "version", NumberOfScenarios: 1, Schema: text}},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.env: needs a value",
			wantDetail:  []appusecase.FieldError{{Field: "parameters.env", Code: appusecase.CodeInvalidRequest, Reason: "needs a value"}},
		},
		{
			name: "defaults fill the parameters given no value",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"stage": " ", "replicas": "4"}
				return req
			},
			setup: func(_ *testing.T, workDirectory string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, validOneFeature, nil)
				executions.On("Schedule", mock.Anything, mock.MatchedBy(func(spec service.ExecutionSpec) bool {
					return assert.ObjectsAreEqual(map[string]string{"stage": "dev", "replicas": "4", "version": "1.0"}, spec.Parameters)
				})).Return(started, nil).Once()
			},
			used: []ProjectParameter{
				{Name: "replicas", NumberOfScenarios: 1, Schema: replicas, Default: new("1")},
				{Name: "stage", NumberOfScenarios: 1, Schema: stages, Default: new("dev")},
				{Name: "version", NumberOfScenarios: 1, Schema: text, Default: new("1.0")},
			},
			neverCalled: []string{"Conflicts"},
			want:        &created,
		},
		{
			name: "values their schema refuses, every one at once",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"stage": "qa", "replicas": "6", "version": "1.0"}
				return req
			},
			setup: noConflict(validOneFeature, nil),
			used: []ProjectParameter{
				{Name: "replicas", NumberOfScenarios: 1, Schema: replicas},
				{Name: "stage", NumberOfScenarios: 1, Schema: stages, Default: new("dev")},
				{Name: "version", NumberOfScenarios: 1, Schema: text},
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.replicas: greater than 5; parameters.stage: not one of dev, staging, prod",
			wantDetail: []appusecase.FieldError{
				{Field: "parameters.replicas", Code: appusecase.CodeInvalidRequest, Reason: "greater than 5"},
				{Field: "parameters.stage", Code: appusecase.CodeInvalidRequest, Reason: "not one of dev, staging, prod"},
			},
		},
		{
			name:        "a collection that cannot be read",
			req:         valid,
			setup:       noConflict(nil, &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Code: appusecase.CodePathNotFound, Reason: "the path cannot be read", Message: "boom"}),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: boom",
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: "boom"}},
		},
		{
			name:        "invalid collection",
			req:         valid,
			setup:       noConflict(twoBadFiles, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: project: 2 files have problems",
			wantDetail:     []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidProject, Reason: "2 files have problems"}},
			wantValidation: twoBadFiles,
		},
		{
			name:        "a taken name alone",
			req:         valid,
			setup:       schedules(model.ExecutionSnapshot{}, &model.ConflictError{Conflicts: []error{service.ErrNameTaken}}),
			neverCalled: []string{"Conflicts"},
			wantKind:    appusecase.ErrorKindConflict, wantCode: appusecase.CodeExecutionNameTaken, wantReason: createRefused,
			wantMessage: "the execution cannot be created: name: used by a live execution",
			wantDetail:  []appusecase.FieldError{nameTaken},
		},
		{
			name: "taken name, invalid collection and concurrency above the limit",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = limit + 1
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, invalidCollection, nil)
				executions.On("Conflicts", mock.Anything, req.Name).Return([]error{service.ErrNameTaken}, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: maximumConcurrency: more than this machine's limit of " + strconv.Itoa(limit) + "; project: 1 file has problems; name: used by a live execution",
			wantDetail:     []appusecase.FieldError{aboveLimit, {Field: "project", Code: appusecase.CodeInvalidProject, Reason: "1 file has problems"}, nameTaken},
			wantValidation: invalidCollection,
		},
		{
			name:        "shutting down, a valid request",
			req:         valid,
			setup:       schedules(model.ExecutionSnapshot{}, service.ErrShuttingDown),
			neverCalled: []string{"Conflicts"},
			wantKind:    appusecase.ErrorKindUnavailable, wantCode: appusecase.CodeShuttingDown, wantReason: "the server is shutting down",
			wantMessage: "the server is shutting down",
		},
		{
			name: "shutting down, an invalid request",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = -1
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, validOneFeature, nil)
				executions.On("Conflicts", mock.Anything, req.Name).Return(nil, service.ErrShuttingDown).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindUnavailable, wantCode: appusecase.CodeShuttingDown, wantReason: "the server is shutting down",
			wantMessage: "the server is shutting down",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			validate := &validateMock{}
			workDirectory := newWorkDirectory(t)
			req := tt.req(t)
			tt.setup(t, workDirectory, req, executions, validate)
			parameters := &parametersMock{}
			parameters.On("Execute", mock.Anything, ListProjectParametersRequest{Project: req.Project, unmasked: true}).
				Return(&ListProjectParametersResult{Items: tt.used}, nil).Maybe()
			uc := newCreateExecutionUseCase(executions, validate, parameters, config.Configuration{Web: config.Web{WorkDirectory: workDirectory}})

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			executions.AssertExpectations(t)
			validate.AssertExpectations(t)
			for _, method := range tt.neverCalled {
				executions.AssertNumberOfCalls(t, method, 0)
			}
			assert.Equal(t, tt.want, got)
			if tt.wantKind != 0 {
				var e *appusecase.Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				assert.Equal(t, tt.wantCode, e.Code)
				assert.Equal(t, tt.wantReason, e.Reason)
				assert.Equal(t, tt.wantMessage, e.Error())
				assert.Equal(t, tt.wantDetail, e.Detail)
				assert.Equal(t, tt.wantValidation, e.Validation)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCreateExecutionUseCaseReturnsAnyOtherErrorAsItIs(t *testing.T) {
	refusal := appusecase.Invalid(appusecase.CodeInvalidRequest, "bad", nil)
	tests := []struct {
		name  string
		setup func(executions *servicemock.MockBasedExecutionService, validate *validateMock)
		want  error
	}{
		{
			name: "the validation is cancelled",
			setup: func(_ *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, nil, context.Canceled)
			},
			want: context.Canceled,
		},
		{
			name: "the validation fails",
			setup: func(_ *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, nil, errBoom)
			},
			want: errBoom,
		},
		{
			name: "the validation refuses with another code",
			setup: func(_ *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, nil, refusal)
			},
			want: refusal,
		},
		{
			name: "the schedule fails",
			setup: func(executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				validates(validate, validOneFeature, nil)
				executions.On("Schedule", mock.Anything, mock.Anything).Return(model.ExecutionSnapshot{}, errBoom).Once()
			},
			want: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			validate := &validateMock{}
			tt.setup(executions, validate)
			parameters := &parametersMock{}
			parameters.On("Execute", mock.Anything, mock.Anything).Return(&ListProjectParametersResult{}, nil).Maybe()
			uc := newCreateExecutionUseCase(executions, validate, parameters, config.Configuration{Web: config.Web{WorkDirectory: newWorkDirectory(t)}})

			// Act
			got, err := uc.Execute(t.Context(), validCreate("Release check"))

			// Assert
			assert.Nil(t, got)
			assert.Same(t, tt.want, err)
			executions.AssertExpectations(t)
			validate.AssertExpectations(t)
			executions.AssertNotCalled(t, "Conflicts", mock.Anything, mock.Anything)
		})
	}
}
