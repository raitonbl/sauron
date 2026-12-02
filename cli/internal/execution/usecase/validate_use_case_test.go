package usecase

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	integrationmock "github.com/raitonbl/sauron/cli/internal/execution/integration/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

type testStep struct {
	text string
	line int64
}

type testScenario struct {
	line  int64
	steps []testStep
}

// One pickle per scenario, each step at its line.
func parsedFeature(src model.FeatureSource, name string, scenarios ...testScenario) model.FeatureFile {
	f := model.FeatureFile{Name: name, Source: src, LineByStepID: map[string]int64{}}
	for i, sc := range scenarios {
		p := &messages.Pickle{Id: "p" + strconv.Itoa(i), Location: &messages.Location{Line: sc.line}}
		for j, s := range sc.steps {
			id := fmt.Sprintf("p%d-s%d", i, j)
			p.Steps = append(p.Steps, &messages.PickleStep{Id: id, Text: s.text})
			f.LineByStepID[id] = s.line
		}
		f.Pickles = append(f.Pickles, p)
	}
	return f
}

func parserOf(sources []model.FeatureSource, features map[string]model.FeatureFile, errs map[string]error) *servicemock.MockBasedFeatureParser {
	parser := &servicemock.MockBasedFeatureParser{}
	for _, src := range sources {
		parser.On("Parse", mock.Anything, src).Return(features[src.Path], errs[src.Path]).Once()
	}
	return parser
}

func catalogOf(checks map[string]error) *integrationmock.MockBasedSentenceCatalog {
	catalog := &integrationmock.MockBasedSentenceCatalog{}
	for text, err := range checks {
		catalog.On("Check", text).Return(err)
	}
	catalog.On("Check", mock.Anything).Return(nil).Maybe()
	catalog.On("UndefinedTypes", mock.Anything).Return(nil).Maybe()
	return catalog
}

func TestValidateUseCaseExecute(t *testing.T) {
	errRefused := errors.New(`{environment} "Prod": does not match ^[a-z]+$`)
	errSecret := errors.New(`{token} "glpat-x": refused`)
	errDiscoverSecret := errors.New("discovery: read collection /work/glpat-x: no such file")
	errGroup := fmt.Errorf("%w: scenario is in two groups: a.feature:6: @sauron_group_a and @sauron_group_b", service.ErrGroupTag)
	approvals := model.FeatureSource{Path: "/work/smoke/approvals.feature", Project: "smoke"}
	deploy := model.FeatureSource{Path: "/work/smoke/deploy.feature", Project: "smoke"}
	secret := model.FeatureSource{Path: "/work/glpat-x/login.feature", Project: "glpat-x"}
	fourScenarios := func(moon testStep) model.FeatureFile {
		return parsedFeature(approvals, "Manual approvals",
			testScenario{line: 3, steps: []testStep{{text: "a pipeline", line: 4}}},
			testScenario{line: 6, steps: []testStep{{text: "a pipeline", line: 7}}},
			testScenario{line: 9, steps: []testStep{{text: "a pipeline", line: 10}}},
			testScenario{line: 12, steps: []testStep{{text: "a pipeline", line: 13}, moon}},
		)
	}
	tests := []struct {
		name     string
		project  string
		sources  []model.FeatureSource
		features map[string]model.FeatureFile
		parseErr map[string]error
		checks   map[string]error
		mask     *config.SecretMask
		discover error
		want     *ValidateResult
		wantJSON string
		wantErr  error
		wantMsg  string
	}{
		{
			name:    "a valid collection",
			sources: []model.FeatureSource{approvals, deploy},
			features: map[string]model.FeatureFile{
				approvals.Path: fourScenarios(testStep{text: "the moon is full", line: 14}),
				deploy.Path:    parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "a pipeline", line: 3}}}),
			},
			want: &ValidateResult{State: validationOK, Feature: []ValidateFeature{
				{Path: "smoke/approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4},
				{Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1},
			}},
		},
		{
			name:     "an undefined step",
			sources:  []model.FeatureSource{approvals},
			features: map[string]model.FeatureFile{approvals.Path: fourScenarios(testStep{text: "the moon is full", line: 14})},
			checks:   map[string]error{"the moon is full": integration.ErrUndefinedStep},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4,
				Problem: []ValidateProblem{{Type: problemUndefinedStep, Line: 14, Reason: `no sentence matches "the moon is full"`}},
			}}},
			wantJSON: `{"state":"INVALID","feature":[{"path":"smoke/approvals.feature","name":"Manual approvals","numberOfScenarios":4,"problem":[{"type":"UNDEFINED-STEP","line":14,"reason":"no sentence matches \"the moon is full\""}],"selected":true}]}`,
		},
		{
			name:     "an unsupported step",
			sources:  []model.FeatureSource{deploy},
			features: map[string]model.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "a workflow should be triggered", line: 3}}})},
			checks:   map[string]error{"a workflow should be triggered": integration.ErrNotGitEngine},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemUnsupportedStep, Line: 3, Reason: integration.ErrNotGitEngine.Error()}},
			}}},
		},
		{
			name:     "a start on a merge request the engine cannot carry out is unsupported",
			sources:  []model.FeatureSource{deploy},
			features: map[string]model.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "the workflow is started on the merge request", line: 3}}})},
			checks:   map[string]error{"the workflow is started on the merge request": integration.ErrNoMergeRequestStart},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemUnsupportedStep, Line: 3, Reason: integration.ErrNoMergeRequestStart.Error()}},
			}}},
		},
		{
			name:     "a refused value",
			sources:  []model.FeatureSource{deploy},
			features: map[string]model.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: `deploy to "Prod"`, line: 3}}})},
			checks:   map[string]error{`deploy to "Prod"`: errRefused},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemInvalidValue, Line: 3, Reason: `{environment} "Prod": does not match ^[a-z]+$`}},
			}}},
		},
		{
			name:     "a syntax error",
			sources:  []model.FeatureSource{deploy},
			parseErr: map[string]error{deploy.Path: errors.Join(&model.LineError{Line: 3, Err: errors.New("parser: (3:5): expected a step")})},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", NumberOfScenarios: 0,
				Problem: []ValidateProblem{{Type: problemSyntax, Line: 3, Reason: "parser: (3:5): expected a step"}},
			}}},
		},
		{
			name:     "a parse error that names no line",
			sources:  []model.FeatureSource{deploy},
			parseErr: map[string]error{deploy.Path: errors.New("parser: no such file")},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path:    "smoke/deploy.feature",
				Problem: []ValidateProblem{{Type: problemSyntax, Reason: "parser: no such file"}},
			}}},
		},
		{
			name:    "a group conflict keeps the step problems",
			sources: []model.FeatureSource{deploy},
			features: map[string]model.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy",
				testScenario{line: 3, steps: []testStep{{text: "an unknown step", line: 4}}},
				testScenario{line: 6, steps: []testStep{{text: "a pipeline", line: 7}}},
			)},
			parseErr: map[string]error{deploy.Path: errors.Join(&model.LineError{Line: 6, Err: errGroup})},
			checks:   map[string]error{"an unknown step": integration.ErrUndefinedStep},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 2,
				Problem: []ValidateProblem{
					{Type: problemUndefinedStep, Line: 4, Reason: `no sentence matches "an unknown step"`},
					{Type: problemGroup, Line: 6, Reason: errGroup.Error()},
				},
			}}},
		},
		{
			name:    "an outline's rows report a step once",
			sources: []model.FeatureSource{deploy},
			features: map[string]model.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy",
				testScenario{line: 7, steps: []testStep{{text: "the moon is full", line: 3}}},
				testScenario{line: 8, steps: []testStep{{text: "the moon is full", line: 3}}},
			)},
			checks: map[string]error{"the moon is full": integration.ErrUndefinedStep},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 2,
				Problem: []ValidateProblem{{Type: problemUndefinedStep, Line: 3, Reason: `no sentence matches "the moon is full"`}},
			}}},
		},
		{
			name:     "path and reasons are masked",
			project:  "glpat-x",
			sources:  []model.FeatureSource{secret},
			features: map[string]model.FeatureFile{secret.Path: parsedFeature(secret, "Login", testScenario{line: 2, steps: []testStep{{text: `the token "glpat-x"`, line: 3}}})},
			checks:   map[string]error{`the token "glpat-x"`: errSecret},
			mask:     config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "glpat-x"}}),
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "***/login.feature", Name: "Login", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemInvalidValue, Line: 3, Reason: `{token} "***": refused`}},
			}}},
		},
		{name: "an unknown path is an error", discover: errBoom, wantErr: errBoom, wantMsg: "validate: boom"}, {
			name:     "an unknown path's error is masked",
			discover: errDiscoverSecret,
			mask:     config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "glpat-x"}}),
			wantErr:  errDiscoverSecret,
			wantMsg:  "validate: discovery: read collection /work/***: no such file",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := folderSource(t, model.Project{Name: cmp.Or(tt.project, "smoke")})
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, src).Return(tt.sources, tt.discover).Once()
			parser := parserOf(tt.sources, tt.features, tt.parseErr)
			catalog := catalogOf(tt.checks)
			mask := tt.mask
			if mask == nil {
				mask = new(config.SecretMask)
			}

			// Act
			got, err := newTestValidateUseCase(parser, discovery, catalog, mask, nil).Execute(t.Context(), ValidateRequest{Source: src})

			// Assert
			discovery.AssertExpectations(t)
			parser.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.Nil(t, got)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				var e *appusecase.Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, appusecase.ErrorKindInvalid, e.Kind)
				assert.Equal(t, appusecase.CodePathNotFound, e.Code)
				assert.NotContains(t, e.Message, "glpat-x")
				assert.NotContains(t, e.Reason, "glpat-x")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, allSelected(tt.want), withoutScenarios(got))
			if tt.wantJSON != "" {
				b, err := json.Marshal(got)
				require.NoError(t, err)
				assert.Equal(t, tt.wantJSON, string(b))
			}
		})
	}
}

// A source over a fresh folder read as project.
func folderSource(t *testing.T, project model.Project) *service.ProjectSource {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	src := service.NewProjectSource(project, root, nil)
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func newTestValidateUseCase(parser service.FeatureParser, discovery service.DiscoveryService, catalog integration.SentenceCatalog, mask *config.SecretMask, resolver service.ProjectResolver) appusecase.UseCase[ValidateRequest, *ValidateResult] {
	return newValidateUseCase(validateUseCaseParams{Parser: parser, Discovery: discovery, Catalog: catalog, Mask: mask, Resolver: resolver})
}

func TestValidateResultValid(t *testing.T) {
	tests := []struct {
		name   string
		result *ValidateResult
		want   bool
	}{
		{name: "OK", result: &ValidateResult{State: validationOK}, want: true},
		{name: "INVALID", result: &ValidateResult{State: validationInvalid}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Valid()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidateUseCaseEndedContextIsNoPathError(t *testing.T) {
	tests := []struct {
		name  string
		cause error
	}{
		{name: "cancelled", cause: context.Canceled},
		{name: "deadline exceeded", cause: context.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := folderSource(t, model.Project{Name: "smoke"})
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, src).Return(nil, fmt.Errorf("discovery: %w", tt.cause)).Once()
			uc := newTestValidateUseCase(parserOf(nil, nil, nil), discovery, catalogOf(nil), new(config.SecretMask), nil)

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Source: src})

			// Assert
			assert.Nil(t, got)
			assert.ErrorIs(t, err, tt.cause)
			var e *appusecase.Error
			assert.False(t, errors.As(err, &e))
		})
	}
}

func TestValidateUseCaseOpensTheAPIsProject(t *testing.T) {
	tests := []struct {
		name       string
		project    string
		open       error
		wantKind   appusecase.ErrorKind
		wantCode   string
		wantDetail []appusecase.FieldError
	}{
		{name: "opened at the commit, its paths file names, then closed", project: "smoke"},
		{name: "no name", project: "", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: "is required"}}},
		{name: "a name that is a path", project: "..", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonProjectNotAName}}},
		{name: "a project home does not hold", project: "smoke", open: service.ErrProjectNotFound, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonProjectNotFound}}},
		{name: "a moved clone", project: "smoke", open: service.ErrCommitChanged, wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeCommitChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"smoke/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n"})
			root, err := os.OpenRoot(filepath.Join(dir, "smoke"))
			require.NoError(t, err)
			src := service.NewProjectSource(model.Project{Name: "smoke"}, root, nil)
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "smoke", testCommit).Return(src, tt.open).Maybe()
			if tt.open != nil {
				resolver.ExpectedCalls[0].ReturnArguments = mock.Arguments{nil, tt.open}
			}
			discovery, parser := featureServices(t)

			// Act
			got, err := newTestValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), resolver).Execute(t.Context(), ValidateRequest{Project: tt.project, Commit: testCommit})

			// Assert
			if tt.wantCode != "" {
				assert.Nil(t, got)
				e := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, e.Code)
				assert.Equal(t, tt.wantDetail, e.Detail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, &ValidateResult{State: validationOK, Feature: []ValidateFeature{{
				Path: "deploy.feature", Name: "Deploy", NumberOfScenarios: 1, Selected: true, Scenario: []ValidateScenario{{Name: "S", Line: 2}},
			}}}, got)
			assert.True(t, closedSource(src))
		})
	}
}

func TestValidateUseCaseChecksTheSelectedFilesOnly(t *testing.T) {
	files := map[string]string{
		"smoke/a.feature": "Feature: A\n  Scenario: Deploy\n    Given a\n  Scenario: Rollback\n    Given a\n  Scenario: Deploy\n    Given a\n",
		"smoke/b.feature": "Feature: B\n  Scenario: Other\n    Given the moon is full\n",
		"smoke/c.feature": "Feature: C\n  Scenario: S\n    Given a\n    this line is not a step\n",
	}
	undefined := []ValidateProblem{{Type: problemUndefinedStep, Line: 3, Reason: `no sentence matches "the moon is full"`}}
	tests := []struct {
		name         string
		scenario     []string
		wantState    string
		wantSelected []bool
		wantDetail   []appusecase.FieldError
	}{
		{name: "none: every file, every problem", wantState: validationInvalid, wantSelected: []bool{true, true, true}},
		{name: "a scenario by name: the others' problems are notices", scenario: []string{"a.feature:Deploy"}, wantState: validationOK, wantSelected: []bool{true, false, false}},
		{name: "a whole file with a problem", scenario: []string{"b.feature"}, wantState: validationInvalid, wantSelected: []bool{false, true, false}},
		{name: "a file that does not parse, selected", scenario: []string{"c.feature"}, wantState: validationInvalid, wantSelected: []bool{false, false, true}},
		{
			name: "entries naming no file or no scenario are refused", scenario: []string{"a.feature:Upgrade", "d.feature"},
			wantDetail: []appusecase.FieldError{
				{Field: "scenario", Code: appusecase.CodeInvalidRequest, Reason: `"a.feature:Upgrade": no scenario named "Upgrade" in a.feature`},
				{Field: "scenario", Code: appusecase.CodeInvalidRequest, Reason: `"d.feature": no feature file d.feature in the project`},
			},
		},
		{
			name: "a malformed entry is refused", scenario: []string{"a.txt"},
			wantDetail: []appusecase.FieldError{{Field: "scenario", Code: appusecase.CodeInvalidRequest, Reason: `"a.txt": neither <file>.feature nor <file>.feature:<scenario name>`}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, files)
			root, err := os.OpenRoot(filepath.Join(dir, "smoke"))
			require.NoError(t, err)
			src := service.NewProjectSource(model.Project{Name: "smoke"}, root, nil)
			t.Cleanup(func() { _ = src.Close() })
			discovery, parser := featureServices(t)
			catalog := catalogOf(map[string]error{"the moon is full": integration.ErrUndefinedStep})

			// Act
			got, err := newTestValidateUseCase(parser, discovery, catalog, new(config.SecretMask), nil).Execute(t.Context(), ValidateRequest{Source: src, Scenario: tt.scenario})

			// Assert
			if tt.wantDetail != nil {
				assert.Nil(t, got)
				e := requireRefusal(t, err, appusecase.ErrorKindInvalid)
				assert.Equal(t, tt.wantDetail, e.Detail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantState, got.State)
			require.Len(t, got.Feature, 3)
			var selected []bool
			for _, f := range got.Feature {
				selected = append(selected, f.Selected)
			}
			assert.Equal(t, tt.wantSelected, selected)
			assert.Equal(t, "smoke/a.feature", got.Feature[0].Path)
			assert.Equal(t, []ValidateScenario{{Name: "Deploy", Line: 2}, {Name: "Rollback", Line: 4}}, got.Feature[0].Scenario)
			assert.Equal(t, undefined, got.Feature[1].Problem)
			assert.NotEmpty(t, got.Feature[2].Problem)
		})
	}
}

func TestValidateUseCaseReportsTheIndexAndTheValues(t *testing.T) {
	replicas := map[string]config.Parameter{"replicas": {Type: config.Type{Type: config.TypeInteger, Maximum: new(5.0)}}}
	tests := []struct {
		name    string
		project model.Project
		want    []ValidateFeature
	}{
		{name: "no index: a feature file's run", project: model.Project{}, want: []ValidateFeature{}},
		{
			name:    "an index and a values file with no problem",
			project: model.Project{Name: "smoke", IndexFile: "index.yaml", ValuesFile: "values.json", Parameters: replicas, Values: map[string]string{"replicas": "3"}},
			want:    []ValidateFeature{{Path: "smoke/index.yaml", Selected: true}, {Path: "smoke/values.json", Selected: true}},
		},
		{
			name: "an index's problems, a syntax error apart",
			project: model.Project{Name: "smoke", IndexFile: "index.yaml", Problems: map[string]error{
				"index.yaml": errors.Join(errors.New(`parameter "a": unknown keywords color`), errors.New(`parameter "b": default: x: not an integer`)),
			}},
			want: []ValidateFeature{{Path: "smoke/index.yaml", Selected: true, Problem: []ValidateProblem{
				{Type: problemInvalidIndex, Reason: `parameter "a": unknown keywords color`},
				{Type: problemInvalidIndex, Reason: `parameter "b": default: x: not an integer`},
			}}},
		},
		{
			name:    "an index that is not YAML",
			project: model.Project{Name: "smoke", IndexFile: "index.yaml", Problems: map[string]error{"index.yaml": &config.SyntaxError{Err: errors.New("yaml: line 3")}}},
			want:    []ValidateFeature{{Path: "smoke/index.yaml", Selected: true, Problem: []ValidateProblem{{Type: problemSyntax, Reason: (&config.SyntaxError{Err: errors.New("yaml: line 3")}).Error()}}}},
		},
		{
			name:    "a value its parameter's schema refuses",
			project: model.Project{Name: "smoke", ValuesFile: "values.yaml", Parameters: replicas, Values: map[string]string{"replicas": "9", "other": "x"}},
			want: []ValidateFeature{{Path: "smoke/values.yaml", Selected: true, Problem: []ValidateProblem{
				{Type: problemInvalidValues, Reason: `parameter "replicas": greater than 5`},
			}}},
		},
		{
			name:    "a values file's problem",
			project: model.Project{Name: "smoke", ValuesFile: "values.yaml", Problems: map[string]error{"values.yaml": errors.New("spec: not a map")}},
			want:    []ValidateFeature{{Path: "smoke/values.yaml", Selected: true, Problem: []ValidateProblem{{Type: problemInvalidValues, Reason: "spec: not a map"}}}},
		},
		{
			name:    "both index files",
			project: model.Project{Name: "smoke", IndexFile: "index.json", Problems: map[string]error{"index.yaml": errors.New("index.json and index.yaml both exist: keep one")}},
			want: []ValidateFeature{
				{Path: "smoke/index.json", Selected: true},
				{Path: "smoke/index.yaml", Selected: true, Problem: []ValidateProblem{{Type: problemInvalidIndex, Reason: "index.json and index.yaml both exist: keep one"}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"smoke/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n"})
			root, err := os.OpenRoot(filepath.Join(dir, "smoke"))
			require.NoError(t, err)
			src := service.NewProjectSource(tt.project, root, nil)
			t.Cleanup(func() { _ = src.Close() })
			discovery, parser := featureServices(t)

			// Act
			got, err := newTestValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), nil).Execute(t.Context(), ValidateRequest{Source: src})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1+len(tt.want))
			assert.Equal(t, tt.want, got.Feature[1:])
			valid := !slices.ContainsFunc(tt.want, func(f ValidateFeature) bool { return len(f.Problem) > 0 })
			assert.Equal(t, valid, got.Valid())
		})
	}
}

// Every scenario deselected but a.feature's, which holds no problem: an undefined type still fails the project.
func TestValidateUseCaseFailsAProjectWithAnUndefinedType(t *testing.T) {
	types := map[string]config.Type{"stage": {Type: config.TypeString}}
	tagged := []integration.UndefinedType{{Sentence: "a release {version}", Type: "version"}, {Sentence: "a deploy to {region}", Type: "region"}}
	// In the catalog's order.
	reasons := []ValidateProblem{
		{Type: problemInvalidIndex, Reason: `sentence "a release {version}" names {version}, a type neither the project nor the configuration defines`},
		{Type: problemInvalidIndex, Reason: `sentence "a deploy to {region}" names {region}, a type neither the project nor the configuration defines`},
	}
	tests := []struct {
		name      string
		project   model.Project
		undefined []integration.UndefinedType
		want      []ValidateFeature
	}{
		{name: "every type defined", project: model.Project{Name: "smoke", IndexFile: "index.yaml", Types: types}, want: []ValidateFeature{{Path: "smoke/index.yaml", Selected: true}}},
		{
			name: "on the project's index", project: model.Project{Name: "smoke", IndexFile: "index.json", Types: types}, undefined: tagged,
			want: []ValidateFeature{{Path: "smoke/index.json", Selected: true, Problem: reasons}},
		},
		{
			name: "on index.yaml when the project has no index", project: model.Project{Name: "smoke"}, undefined: tagged[:1],
			want: []ValidateFeature{{Path: "smoke/index.yaml", Selected: true, Problem: reasons[:1]}},
		},
		{
			name: "beside the index's own problems", undefined: tagged[:1],
			project: model.Project{Name: "smoke", IndexFile: "index.yaml", Problems: map[string]error{"index.yaml": errors.New(`parameter "a": unknown keywords color`)}},
			want: []ValidateFeature{{Path: "smoke/index.yaml", Selected: true, Problem: []ValidateProblem{
				{Type: problemInvalidIndex, Reason: `parameter "a": unknown keywords color`}, reasons[0],
			}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"smoke/a.feature": "Feature: A\n  Scenario: S\n    Given a\n",
				"smoke/b.feature": "Feature: B\n  Scenario: S\n    Given the moon is full\n",
			})
			root, err := os.OpenRoot(filepath.Join(dir, "smoke"))
			require.NoError(t, err)
			src := service.NewProjectSource(tt.project, root, nil)
			t.Cleanup(func() { _ = src.Close() })
			discovery, parser := featureServices(t)
			catalog := &integrationmock.MockBasedSentenceCatalog{}
			catalog.On("UndefinedTypes", tt.project.Types).Return(tt.undefined).Once()
			catalog.On("Check", "the moon is full").Return(integration.ErrUndefinedStep)
			catalog.On("Check", mock.Anything).Return(nil)

			// Act
			got, err := newTestValidateUseCase(parser, discovery, catalog, new(config.SecretMask), nil).Execute(t.Context(), ValidateRequest{Source: src, Scenario: []string{"a.feature"}})

			// Assert
			require.NoError(t, err)
			catalog.AssertExpectations(t)
			require.Len(t, got.Feature, 2+len(tt.want))
			assert.Equal(t, tt.want, got.Feature[2:])
			assert.Equal(t, len(tt.undefined) == 0, got.Valid())
		})
	}
}

// The scope tree is left to the tests of the selection.
func withoutScenarios(got *ValidateResult) *ValidateResult {
	for i := range got.Feature {
		got.Feature[i].Scenario = nil
	}
	return got
}

// Marks every feature of want selected, as a validation without a selection reports it.
func allSelected(want *ValidateResult) *ValidateResult {
	if want == nil {
		return nil
	}
	for i := range want.Feature {
		want.Feature[i].Selected = true
	}
	return want
}
