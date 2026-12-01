package usecase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

var validOneFeature = &ValidateResult{State: validationOK, Feature: []ValidateFeature{{Path: "deploy.feature", Name: "Deploy", NumberOfScenarios: 1}}}

func validCreate(t *testing.T, name string) CreateExecutionRequest {
	t.Helper()
	return CreateExecutionRequest{Name: name, Collection: "features", ReportDirectory: filepath.Join(t.TempDir(), "report")}
}

// A work directory that holds one collection, features.
func newWorkDirectory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "features"), 0o750))
	return dir
}

type validateMock = usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]

func validates(validate *validateMock, result *ValidateResult, err error) {
	validate.On("Execute", mock.Anything, mock.Anything).Return(result, err).Once()
}

func TestCreateExecutionUseCase(t *testing.T) {
	limit := config.MachineConcurrencyLimit()
	aboveLimit := FieldError{Field: "maximumConcurrency", Code: CodeConcurrencyAboveLimit, Reason: "more than this machine's limit of " + strconv.Itoa(limit)}
	invalidCollection := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{
		{Path: "a.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "x"}}},
		{Path: "b.feature"},
	}}
	twoBadFiles := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{
		{Path: "a.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "x"}}},
		{Path: "b.feature"},
		{Path: "c.feature", Problem: []ValidateProblem{{Type: problemUndefinedStep, Reason: "y"}}},
	}}
	nameTaken := FieldError{Field: "name", Code: CodeExecutionNameTaken, Reason: "used by a live execution"}
	dirNotEmpty := FieldError{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not empty"}
	started := service.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
		Parameters: map[string]string{"version": "0.1.0"}, MaximumConcurrency: 1,
		State: service.ExecutionStateStarting, CreationDate: testNow, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
	}
	created := executionOf(started)
	schedules := func(snapshot service.ExecutionSnapshot, err error) func(*testing.T, string, CreateExecutionRequest, *servicemock.MockBasedExecutionService, *validateMock) {
		return func(_ *testing.T, _ string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
			validates(validate, validOneFeature, nil)
			executions.On("Schedule", mock.Anything, mock.Anything).Return(snapshot, err).Once()
		}
	}
	noConflict := func(result *ValidateResult, err error) func(*testing.T, string, CreateExecutionRequest, *servicemock.MockBasedExecutionService, *validateMock) {
		return func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
			validates(validate, result, err)
			executions.On("Conflicts", req.Name, req.ReportDirectory).Return(nil, nil).Once()
		}
	}
	valid := func(t *testing.T) CreateExecutionRequest { return validCreate(t, "Release check") }
	tests := []struct {
		name           string
		req            func(t *testing.T) CreateExecutionRequest
		setup          func(t *testing.T, workDirectory string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock)
		neverCalled    []string
		want           *Execution
		wantKind       ErrorKind
		wantCode       string
		wantReason     string
		wantMessage    string
		wantDetail     []FieldError
		wantValidation *ValidateResult
	}{
		{
			name: "created",
			req: func(t *testing.T) CreateExecutionRequest {
				t.Chdir(t.TempDir())
				return CreateExecutionRequest{Name: "  Release check ", Collection: "features", ReportDirectory: "reports/../reports/release", Parameters: map[string]string{"version": "0.1.0"}}
			},
			setup: func(t *testing.T, workDirectory string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, validate *validateMock) {
				wd, err := os.Getwd()
				require.NoError(t, err)
				validate.On("Execute", mock.Anything, ValidateRequest{Collection: "features"}).Return(validOneFeature, nil).Once()
				executions.On("Schedule", mock.Anything, service.ExecutionSpec{
					Name:               "Release check",
					Path:               filepath.Join(workDirectory, "features"),
					WorkDirectory:      workDirectory,
					ReportDirectory:    filepath.Join(wd, "reports", "release"),
					Parameters:         map[string]string{"version": "0.1.0"},
					MaximumConcurrency: 1,
				}).Return(started, nil).Once()
			},
			neverCalled: []string{"Conflicts"},
			want:        &created,
		},
		{
			name: "everything empty",
			req:  func(*testing.T) CreateExecutionRequest { return CreateExecutionRequest{} },
			setup: func(_ *testing.T, _ string, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", "", "").Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: name: is required; reportDirectory: is required; collection: is required",
			wantDetail: []FieldError{
				{Field: "name", Code: CodeInvalidRequest, Reason: "is required"},
				{Field: "reportDirectory", Code: CodeInvalidRequest, Reason: "is required"},
				{Field: "collection", Code: CodeInvalidRequest, Reason: "is required"},
			},
		},
		{
			name: "a collection outside the work directory",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Collection = ".."
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", req.Name, req.ReportDirectory).Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: collection: " + reasonCollectionNotAName,
			wantDetail:  []FieldError{{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		},
		{
			name: "a collection the work directory does not hold",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Collection = "smoke"
				return req
			},
			setup: func(_ *testing.T, _ string, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService, _ *validateMock) {
				executions.On("Conflicts", req.Name, req.ReportDirectory).Return(nil, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: collection: " + reasonCollectionNotFound,
			wantDetail:  []FieldError{{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionNotFound}},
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
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: maximumConcurrency: must be at least 1",
			wantDetail:  []FieldError{{Field: "maximumConcurrency", Code: CodeInvalidRequest, Reason: "must be at least 1"}},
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
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: maximumConcurrency: " + aboveLimit.Reason,
			wantDetail:  []FieldError{aboveLimit},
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
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.9x: letters, digits and underscores only; parameters.a-b: letters, digits and underscores only",
			wantDetail: []FieldError{
				{Field: "parameters.9x", Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
				{Field: "parameters.a-b", Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
			},
		},
		{
			name:        "a collection that cannot be read",
			req:         valid,
			setup:       noConflict(nil, &Error{Kind: ErrorKindInvalid, Code: CodePathNotFound, Reason: "the path cannot be read", Message: "boom"}),
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: collection: boom",
			wantDetail:  []FieldError{{Field: "collection", Code: CodePathNotFound, Reason: "boom"}},
		},
		{
			name:        "invalid collection",
			req:         valid,
			setup:       noConflict(twoBadFiles, nil),
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: collection: 2 files have problems",
			wantDetail:     []FieldError{{Field: "collection", Code: CodeInvalidCollection, Reason: "2 files have problems"}},
			wantValidation: twoBadFiles,
		},
		{
			name:        "a taken name alone",
			req:         valid,
			setup:       schedules(service.ExecutionSnapshot{}, &service.ConflictError{Conflicts: []error{service.ErrNameTaken}}),
			neverCalled: []string{"Conflicts"},
			wantKind:    ErrorKindConflict, wantCode: CodeExecutionNameTaken, wantReason: createRefused,
			wantMessage: "the execution cannot be created: name: used by a live execution",
			wantDetail:  []FieldError{nameTaken},
		},
		{
			name:        "a taken name and a directory that is not empty",
			req:         valid,
			setup:       schedules(service.ExecutionSnapshot{}, &service.ConflictError{Conflicts: []error{service.ErrNameTaken, fs.ErrDirNotEmpty}}),
			neverCalled: []string{"Conflicts"},
			wantKind:    ErrorKindConflict, wantCode: CodeExecutionNameTaken, wantReason: createRefused,
			wantMessage: "the execution cannot be created: name: used by a live execution; reportDirectory: not empty",
			wantDetail:  []FieldError{nameTaken, dirNotEmpty},
		},
		{
			name:        "a directory that cannot be read",
			req:         valid,
			setup:       schedules(service.ExecutionSnapshot{}, &service.ConflictError{Conflicts: []error{errors.New("open /r: permission denied")}}),
			neverCalled: []string{"Conflicts"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: reportDirectory: open /r: permission denied",
			wantDetail:  []FieldError{{Field: "reportDirectory", Code: CodeInvalidRequest, Reason: "open /r: permission denied"}},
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
				executions.On("Conflicts", req.Name, req.ReportDirectory).Return([]error{service.ErrNameTaken}, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindInvalid, wantCode: CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: maximumConcurrency: more than this machine's limit of " + strconv.Itoa(limit) + "; collection: 1 file has problems; name: used by a live execution",
			wantDetail:     []FieldError{aboveLimit, {Field: "collection", Code: CodeInvalidCollection, Reason: "1 file has problems"}, nameTaken},
			wantValidation: invalidCollection,
		},
		{
			name:        "shutting down, a valid request",
			req:         valid,
			setup:       schedules(service.ExecutionSnapshot{}, service.ErrShuttingDown),
			neverCalled: []string{"Conflicts"},
			wantKind:    ErrorKindUnavailable, wantCode: CodeShuttingDown, wantReason: "the server is shutting down",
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
				executions.On("Conflicts", req.Name, req.ReportDirectory).Return(nil, service.ErrShuttingDown).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    ErrorKindUnavailable, wantCode: CodeShuttingDown, wantReason: "the server is shutting down",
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
			uc := newCreateExecutionUseCase(executions, validate, config.Configuration{Web: config.Web{WorkDirectory: workDirectory}})

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			executions.AssertExpectations(t)
			validate.AssertExpectations(t)
			for _, method := range tt.neverCalled {
				executions.AssertNotCalled(t, method, mock.Anything, mock.Anything)
			}
			assert.Equal(t, tt.want, got)
			if tt.wantKind != 0 {
				var e *Error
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
	refusal := invalid(CodeInvalidRequest, "bad", nil)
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
				executions.On("Schedule", mock.Anything, mock.Anything).Return(service.ExecutionSnapshot{}, errBoom).Once()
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
			uc := newCreateExecutionUseCase(executions, validate, config.Configuration{Web: config.Web{WorkDirectory: newWorkDirectory(t)}})

			// Act
			got, err := uc.Execute(t.Context(), validCreate(t, "Release check"))

			// Assert
			assert.Nil(t, got)
			assert.Same(t, tt.want, err)
			executions.AssertExpectations(t)
			validate.AssertExpectations(t)
			executions.AssertNotCalled(t, "Conflicts", mock.Anything, mock.Anything)
		})
	}
}
