package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func validCreate(name string) CreateExecutionRequest {
	return CreateExecutionRequest{Name: name, Project: "features"}
}

const testCommit = "c0ffee"

// A resolver of one project, features: a Git project at testCommit over an empty folder, whose index declares
// parameters and whose values file gives region. Any other name is not found.
func newTestResolver(t *testing.T, parameters map[string]config.Parameter) (*servicemock.MockBasedProjectResolver, *service.ProjectSource) {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	src := service.NewProjectSource(model.Project{
		Name: "features", Kind: model.ProjectKindGit, URI: "https://example.com/features.git", Ref: "main", Commit: testCommit,
		Parameters: parameters, Values: map[string]string{"region": "eu"},
	}, root, nil)
	t.Cleanup(func() { _ = src.Close() })
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Maybe()
	resolver.On("Open", mock.Anything, mock.Anything, mock.Anything).Return(nil, service.ErrProjectNotFound).Maybe()
	return resolver, src
}

// Whether src was closed.
func closedSource(src *service.ProjectSource) bool {
	_, err := src.Root.Stat(".")
	return err != nil
}

// A feature file of the project features: one scenario at line 2, its steps from line 3.
type testFeature struct {
	file  string
	steps []string
}

var oneStep = []testFeature{{file: "deploy.feature", steps: []string{"a step"}}}

// A discovery of features, failing with discoverErr when set, and a parser of each.
func featureMocks(features []testFeature, discoverErr error) (*servicemock.MockBasedDiscoveryService, *servicemock.MockBasedFeatureParser) {
	discovery, parser := &servicemock.MockBasedDiscoveryService{}, &servicemock.MockBasedFeatureParser{}
	sources := make([]model.FeatureSource, 0, len(features))
	for _, f := range features {
		src := model.FeatureSource{Path: "/work/features/" + f.file, Project: "features"}
		sc := testScenario{line: 2}
		for i, text := range f.steps {
			sc.steps = append(sc.steps, testStep{text: text, line: int64(3 + i)})
		}
		parser.On("Parse", mock.Anything, src).Return(parsedFeature(src, f.file, sc), nil).Maybe()
		sources = append(sources, src)
	}
	discovery.On("Discover", mock.Anything, mock.Anything).Return(sources, discoverErr).Maybe()
	return discovery, parser
}

// A selected feature file of featureMocks, with its problems.
func checkedFeature(file string, problem ...ValidateProblem) ValidateFeature {
	return ValidateFeature{Path: file, Name: file, NumberOfScenarios: 1, Problem: problem, Selected: true, Scenario: []ValidateScenario{{Name: "S0", Line: 2}}}
}

func undefinedStep(text string) ValidateProblem {
	return ValidateProblem{Type: problemUndefinedStep, Line: 3, Reason: fmt.Sprintf("no sentence matches %q", text)}
}

func newTestCreateExecutionUseCase(executions service.ExecutionService, resolver service.ProjectResolver, features []testFeature, discoverErr error, catalog integration.SentenceCatalog) appusecase.UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	discovery, parser := featureMocks(features, discoverErr)
	return newCreateExecutionUseCase(createExecutionUseCaseParams{
		Executions: executions, Resolver: resolver, Parser: parser, Discovery: discovery, Catalog: catalog, Mask: new(config.SecretMask),
	})
}

func TestCreateExecutionUseCase(t *testing.T) {
	limit := config.MachineConcurrencyLimit()
	aboveLimit := appusecase.FieldError{Field: "maximumConcurrency", Code: appusecase.CodeConcurrencyAboveLimit, Reason: "more than this machine's limit of " + strconv.Itoa(limit)}
	undefined := map[string]error{"undefined a": integration.ErrUndefinedStep, "undefined c": integration.ErrUndefinedStep, "undefined d": integration.ErrUndefinedStep}
	twoFiles := []testFeature{{file: "a.feature", steps: []string{"undefined a"}}, {file: "b.feature", steps: []string{"a step"}}}
	invalidProject := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{checkedFeature("a.feature", undefinedStep("undefined a")), checkedFeature("b.feature")}}
	// A deselected file's problem is a notice: it is not counted.
	fourFiles := append(slices.Clone(twoFiles), testFeature{file: "c.feature", steps: []string{"undefined c"}}, testFeature{file: "d.feature", steps: []string{"undefined d"}})
	deselected := checkedFeature("d.feature", undefinedStep("undefined d"))
	deselected.Selected = false
	twoBadFiles := &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{
		checkedFeature("a.feature", undefinedStep("undefined a")), checkedFeature("b.feature"), checkedFeature("c.feature", undefinedStep("undefined c")), deselected,
	}}
	nameTaken := appusecase.FieldError{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"}
	started := model.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
		Parameters: map[string]string{"version": "0.1.0"}, MaximumConcurrency: 1,
		State: model.ExecutionStateStarting, CreationDate: testNow, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
	}
	created := NewExecution(started)
	schedules := func(snapshot model.ExecutionSnapshot, err error) func(*testing.T, *service.ProjectSource, CreateExecutionRequest, *servicemock.MockBasedExecutionService) {
		return func(_ *testing.T, _ *service.ProjectSource, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
			executions.On("Schedule", mock.Anything, mock.Anything).Return(snapshot, err).Once()
		}
	}
	noConflict := func(_ *testing.T, _ *service.ProjectSource, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
		executions.On("Conflicts", mock.Anything, req.Name).Return(nil, nil).Once()
	}
	valid := func(*testing.T) CreateExecutionRequest { return validCreate("Release check") }
	text := config.Type{Type: config.TypeString}
	stages := config.Type{Type: config.TypeString, Enum: []any{"dev", "staging", "prod"}}
	replicas := config.Type{Type: config.TypeInteger, Maximum: new(5.0)}
	usesAll := []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.region }} {{ .Parameters.replicas }} {{ .Parameters.stage }} {{ .Parameters.version }}"}}}
	usesEnvAndVersion := []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.env }} {{ .Parameters.version }}"}}}
	tests := []struct {
		name           string
		req            func(t *testing.T) CreateExecutionRequest
		features       []testFeature
		discoverErr    error
		index          map[string]config.Parameter
		setup          func(t *testing.T, src *service.ProjectSource, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService)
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
					Name: "  Release check ", Project: "features", Scenario: []string{"deploy.feature"}, Parameters: map[string]string{"version": "0.1.0", "unused": "x"},
					Tags: []string{" Release ", "smoke-1"}, Description: " Before the tag ",
				}
			},
			features: []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.version }}"}}},
			setup: func(_ *testing.T, src *service.ProjectSource, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
				executions.On("Schedule", mock.Anything, mock.MatchedBy(func(spec service.ExecutionSpec) bool {
					open, date := spec.Open, spec.Date
					spec.Open, spec.Date = nil, time.Time{}
					return open != nil && !date.IsZero() && closedSource(src) && assert.ObjectsAreEqual(service.ExecutionSpec{
						Name:                      "Release check",
						Path:                      "https://example.com/features.git",
						Project:                   "features",
						Commit:                    testCommit,
						Ref:                       "main",
						Scenarios:                 []string{"deploy.feature"},
						NumberOfFeatures:          1,
						NumberOfSelectedScenarios: 1,
						Parameters:                map[string]string{"version": "0.1.0"},
						MaximumConcurrency:        1,
						Tags:                      []string{"release", "smoke-1"},
						Description:               "Before the tag",
					}, spec)
				})).Return(started, nil).Once()
			},
			neverCalled: []string{"Conflicts"},
			want:        &created,
		},
		{
			name: "everything empty",
			req:  func(*testing.T) CreateExecutionRequest { return CreateExecutionRequest{} },
			setup: func(_ *testing.T, _ *service.ProjectSource, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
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
			name: "a project name that is a path",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Project = ".."
				return req
			},
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: " + reasonProjectNotAName,
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonProjectNotAName}},
		},
		{
			name: "a project home does not hold",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Project = "smoke"
				return req
			},
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: " + reasonProjectNotFound,
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonProjectNotFound}},
		},
		{
			name: "concurrency below one",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = -1
				return req
			},
			setup:       noConflict,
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
			setup:       noConflict,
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
			setup:       noConflict,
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
			setup:       noConflict,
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
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: description: more than 280 characters",
			wantDetail:  []appusecase.FieldError{{Field: "description", Code: appusecase.CodeInvalidRequest, Reason: "more than 280 characters"}},
		},
		{
			name: "parameters the project uses, missing or empty",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"env": "", "unused": "x"}
				return req
			},
			features:    usesEnvAndVersion,
			setup:       noConflict,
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
			features:    usesEnvAndVersion,
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.env: needs a value",
			wantDetail:  []appusecase.FieldError{{Field: "parameters.env", Code: appusecase.CodeInvalidRequest, Reason: "needs a value"}},
		},
		{
			name: "the values file, then defaults, fill the parameters given no value",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Parameters = map[string]string{"stage": " ", "replicas": "4"}
				return req
			},
			features: usesAll,
			index: map[string]config.Parameter{
				"replicas": {Type: replicas, Default: 1.0},
				"stage":    {Type: stages, Default: "dev"},
				"version":  {Type: text, Default: "1.0"},
			},
			setup: func(_ *testing.T, _ *service.ProjectSource, _ CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
				executions.On("Schedule", mock.Anything, mock.MatchedBy(func(spec service.ExecutionSpec) bool {
					return assert.ObjectsAreEqual(map[string]string{"stage": "dev", "replicas": "4", "version": "1.0", "region": "eu"}, spec.Parameters)
				})).Return(started, nil).Once()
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
			features: []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.replicas }} {{ .Parameters.stage }} {{ .Parameters.version }}"}}},
			index: map[string]config.Parameter{
				"replicas": {Type: replicas},
				"stage":    {Type: stages, Default: "dev"},
				"version":  {Type: text},
			},
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: parameters.replicas: greater than 5; parameters.stage: not one of dev, staging, prod",
			wantDetail: []appusecase.FieldError{
				{Field: "parameters.replicas", Code: appusecase.CodeInvalidRequest, Reason: "greater than 5"},
				{Field: "parameters.stage", Code: appusecase.CodeInvalidRequest, Reason: "not one of dev, staging, prod"},
			},
		},
		{
			name:        "a project that cannot be read",
			req:         valid,
			discoverErr: errBoom,
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: validate: boom",
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: "validate: boom"}},
		},
		{
			name: "a refused selection",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Scenario = []string{"deploy.feature:Upgrade"}
				return req
			},
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: `the execution cannot be created: scenario: "deploy.feature:Upgrade": no scenario named "Upgrade" in deploy.feature`,
			wantDetail:  []appusecase.FieldError{{Field: "scenario", Code: appusecase.CodeInvalidRequest, Reason: `"deploy.feature:Upgrade": no scenario named "Upgrade" in deploy.feature`}},
		},
		{
			name: "invalid project",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.Scenario = []string{"a.feature", "b.feature", "c.feature"}
				return req
			},
			features:    fourFiles,
			setup:       noConflict,
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: project: 2 files have problems",
			wantDetail:     []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidProject, Reason: "2 files have problems"}},
			wantValidation: twoBadFiles,
		},
		{
			name:        "the project removed before its checkout",
			req:         valid,
			setup:       schedules(model.ExecutionSnapshot{}, fmt.Errorf("scheduler: open the project: %w", service.ErrProjectNotFound)),
			neverCalled: []string{"Conflicts"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage: "the execution cannot be created: project: " + reasonProjectNotFound,
			wantDetail:  []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonProjectNotFound}},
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
			name: "taken name, invalid project and concurrency above the limit",
			req: func(t *testing.T) CreateExecutionRequest {
				req := valid(t)
				req.MaximumConcurrency = limit + 1
				return req
			},
			features: twoFiles,
			setup: func(_ *testing.T, _ *service.ProjectSource, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
				executions.On("Conflicts", mock.Anything, req.Name).Return([]error{service.ErrNameTaken}, nil).Once()
			},
			neverCalled: []string{"Schedule"},
			wantKind:    appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantReason: createRefused,
			wantMessage:    "the execution cannot be created: maximumConcurrency: more than this machine's limit of " + strconv.Itoa(limit) + "; project: 1 file has problems; name: used by a live execution",
			wantDetail:     []appusecase.FieldError{aboveLimit, {Field: "project", Code: appusecase.CodeInvalidProject, Reason: "1 file has problems"}, nameTaken},
			wantValidation: invalidProject,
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
			setup: func(_ *testing.T, _ *service.ProjectSource, req CreateExecutionRequest, executions *servicemock.MockBasedExecutionService) {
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
			resolver, src := newTestResolver(t, tt.index)
			req := tt.req(t)
			tt.setup(t, src, req, executions)
			features := tt.features
			if features == nil {
				features = oneStep
			}
			uc := newTestCreateExecutionUseCase(executions, resolver, features, tt.discoverErr, catalogOf(undefined))

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			executions.AssertExpectations(t)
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
	tests := []struct {
		name        string
		discoverErr error
		setup       func(executions *servicemock.MockBasedExecutionService)
		want        error
	}{
		{
			name:        "the validation is cancelled",
			discoverErr: context.Canceled,
			setup:       func(*servicemock.MockBasedExecutionService) {},
			want:        context.Canceled,
		},
		{
			name: "the schedule fails",
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Schedule", mock.Anything, mock.Anything).Return(model.ExecutionSnapshot{}, errBoom).Once()
			},
			want: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			resolver, _ := newTestResolver(t, nil)
			uc := newTestCreateExecutionUseCase(executions, resolver, oneStep, tt.discoverErr, catalogOf(nil))

			// Act
			got, err := uc.Execute(t.Context(), validCreate("Release check"))

			// Assert
			assert.Nil(t, got)
			require.ErrorIs(t, err, tt.want)
			executions.AssertExpectations(t)
			executions.AssertNotCalled(t, "Conflicts", mock.Anything, mock.Anything)
		})
	}
}

func TestCreateExecutionUseCaseRunsACheckoutAtTheValidatedCommit(t *testing.T) {
	// Arrange
	executions := &servicemock.MockBasedExecutionService{}
	resolver, _ := newTestResolver(t, nil)
	checkout := &service.ProjectSource{}
	resolver.On("Checkout", mock.Anything, "features", testCommit, "/home/x/executions/features/01").Return(checkout, nil).Once()
	var spec service.ExecutionSpec
	executions.On("Schedule", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		spec = args.Get(1).(service.ExecutionSpec)
	}).Return(model.ExecutionSnapshot{}, nil).Once()
	_, err := newTestCreateExecutionUseCase(executions, resolver, oneStep, nil, catalogOf(nil)).Execute(t.Context(), validCreate("Release check"))
	require.NoError(t, err)

	// Act
	got, err := spec.Open(t.Context(), "/home/x/executions/features/01")

	// Assert
	require.NoError(t, err)
	assert.Same(t, checkout, got)
	resolver.AssertExpectations(t)
}

func TestCreateExecutionUseCaseRefusesAMovedClone(t *testing.T) {
	// Arrange
	executions := &servicemock.MockBasedExecutionService{}
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "features", "old").Return(nil, fmt.Errorf("git: %w", service.ErrCommitChanged)).Once()
	req := validCreate("Release check")
	req.Commit = "old"

	// Act
	got, err := newTestCreateExecutionUseCase(executions, resolver, oneStep, nil, catalogOf(nil)).Execute(t.Context(), req)

	// Assert
	assert.Nil(t, got)
	e := requireRefusal(t, err, appusecase.ErrorKindConflict)
	assert.Equal(t, appusecase.CodeCommitChanged, e.Code)
	executions.AssertNotCalled(t, "Schedule", mock.Anything, mock.Anything)
}

// The date is pinned at creation: the presets are filled with it and the execution carries it, so a queued execution
// that starts after midnight keeps it.
func TestCreateExecutionUseCasePinsTheExecutionDate(t *testing.T) {
	// Arrange
	const feature = "Feature: Deploy\n  @sauron_preset_prod\n  Scenario: Prod\n    Given {{ .Parameters.stage }}\n"
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"features/deploy.feature": feature})
	root, err := os.OpenRoot(filepath.Join(dir, "features"))
	require.NoError(t, err)
	src := service.NewProjectSource(model.Project{
		Name: "features", Path: dir,
		Presets: map[string]model.Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"stage": "{{ .Date.Year }}-{{ .Date.Month }}-{{ .Date.Day }}"}}},
	}, root, nil)
	t.Cleanup(func() { _ = src.Close() })
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Once()
	executions := &servicemock.MockBasedExecutionService{}
	var spec service.ExecutionSpec
	executions.On("Schedule", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
		Return(model.ExecutionSnapshot{ID: testExecutionID}, nil).Once()
	discovery, parser := featureServices(t)
	created := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	uc := newClockedCreateExecutionUseCase(createExecutionUseCaseParams{
		Executions: executions, Resolver: resolver, Parser: parser, Discovery: discovery, Catalog: catalogOf(nil), Mask: new(config.SecretMask),
	}, func() time.Time { return created })

	// Act
	_, err = uc.Execute(t.Context(), validCreate("Release check"))

	// Assert
	require.NoError(t, err)
	assert.Equal(t, created, spec.Date)
	assert.Equal(t, map[string]map[string]string{"prod": {"stage": "2026-12-31"}}, spec.PresetParameters)
}

func TestCreateExecutionUseCaseGivesEachPresetItsValues(t *testing.T) {
	// Arrange
	const feature = "Feature: Deploy\n  Scenario: Local\n    Given {{ .Parameters.stage }}\n\n  @sauron_preset_prod\n  Scenario: Prod\n    Given {{ .Parameters.stage }} {{ .Parameters.region }}\n"
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"features/deploy.feature": feature})
	root, err := os.OpenRoot(filepath.Join(dir, "features"))
	require.NoError(t, err)
	src := service.NewProjectSource(model.Project{
		Name: "features", Path: dir, Values: map[string]string{"stage": "dev", "region": "eu"},
		Presets: map[string]model.Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"stage": "{{ .HTTP.Servers.nexus.URL }}/prod"}}},
	}, root, nil)
	t.Cleanup(func() { _ = src.Close() })
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Once()
	executions := &servicemock.MockBasedExecutionService{}
	var spec service.ExecutionSpec
	executions.On("Schedule", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
		Return(model.ExecutionSnapshot{ID: testExecutionID}, nil).Once()
	discovery, parser := featureServices(t)
	uc := newCreateExecutionUseCase(createExecutionUseCaseParams{
		Executions: executions, Resolver: resolver, Parser: parser, Discovery: discovery, Catalog: catalogOf(nil), Mask: new(config.SecretMask), Cfg: presetConfig,
	})
	req := validCreate("Release check")
	req.Parameters = map[string]string{"region": "us"}

	// Act
	_, err = uc.Execute(t.Context(), req)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"stage": "dev"}, spec.Parameters)
	// The history keeps the preset's value as it was filled.
	assert.Equal(t, map[string]map[string]string{"prod": {"stage": "https://nexus.local/prod", "region": "us"}}, spec.PresetParameters)
}

// A run-wide preset fills the scenarios that name none; a scenario's own preset tag wins for that scenario.
func TestCreateExecutionUseCaseRunWidePreset(t *testing.T) {
	const feature = "Feature: Deploy\n  Scenario: Local\n    Given {{ .Parameters.stage }}\n\n  @sauron_preset_prod\n  Scenario: Prod\n    Given {{ .Parameters.stage }}\n"
	tests := []struct {
		name           string
		preset         string
		wantParameters map[string]string
		wantDetail     string
	}{
		{name: "fills the scenarios with no preset", preset: "qa", wantParameters: map[string]string{"stage": "qa"}},
		{name: "none leaves the values file's", wantParameters: map[string]string{"stage": "dev"}},
		{name: "a preset no file holds is refused", preset: "staging", wantDetail: "no preset file of the project holds it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"features/deploy.feature": feature})
			root, err := os.OpenRoot(filepath.Join(dir, "features"))
			require.NoError(t, err)
			src := service.NewProjectSource(model.Project{
				Name: "features", Path: dir, Values: map[string]string{"stage": "dev"},
				Presets: map[string]model.Preset{
					"prod": {File: "prod.preset.yaml", Values: map[string]string{"stage": "prod"}},
					"qa":   {File: "qa.preset.yaml", Values: map[string]string{"stage": "qa"}},
				},
			}, root, nil)
			t.Cleanup(func() { _ = src.Close() })
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Once()
			executions := &servicemock.MockBasedExecutionService{}
			var spec service.ExecutionSpec
			executions.On("Schedule", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
				Return(model.ExecutionSnapshot{ID: testExecutionID}, nil).Maybe()
			executions.On("Conflicts", mock.Anything, mock.Anything).Return(nil, nil).Maybe()
			discovery, parser := featureServices(t)
			uc := newCreateExecutionUseCase(createExecutionUseCaseParams{
				Executions: executions, Resolver: resolver, Parser: parser, Discovery: discovery, Catalog: catalogOf(nil), Mask: new(config.SecretMask), Cfg: presetConfig,
			})
			req := validCreate("Release check")
			req.Preset = tt.preset

			// Act
			_, err = uc.Execute(t.Context(), req)

			// Assert
			if tt.wantDetail != "" {
				assert.ErrorContains(t, err, createRefused)
				var refused *appusecase.Error
				require.ErrorAs(t, err, &refused)
				assert.Contains(t, fmt.Sprint(refused.Detail), tt.wantDetail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantParameters, spec.Parameters)
			assert.Equal(t, map[string]string{"stage": "prod"}, spec.PresetParameters["prod"])
		})
	}
}
