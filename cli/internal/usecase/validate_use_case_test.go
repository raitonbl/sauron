package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	integrationmock "github.com/raitonbl/sauron/cli/internal/integration/mock"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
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
func parsedFeature(src service.FeatureSource, name string, scenarios ...testScenario) service.FeatureFile {
	f := service.FeatureFile{Name: name, Source: src, LineByStepID: map[string]int64{}}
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

func parserOf(sources []service.FeatureSource, features map[string]service.FeatureFile, errs map[string]error) *servicemock.MockBasedFeatureParser {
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
	return catalog
}

func TestValidateUseCaseExecute(t *testing.T) {
	errRefused := errors.New(`{environment} "Prod": does not match ^[a-z]+$`)
	errSecret := errors.New(`{token} "glpat-x": refused`)
	errDiscoverSecret := errors.New("discovery: read collection /work/glpat-x: no such file")
	errGroup := fmt.Errorf("%w: scenario is in two groups: a.feature:6: @sauron_group_a and @sauron_group_b", service.ErrGroupTag)
	approvals := service.FeatureSource{Path: "/work/approvals.feature"}
	deploy := service.FeatureSource{Path: "/work/smoke/deploy.feature", Collection: "smoke"}
	secret := service.FeatureSource{Path: "/work/glpat-x/login.feature", Collection: "glpat-x"}
	fourScenarios := func(moon testStep) service.FeatureFile {
		return parsedFeature(approvals, "Manual approvals",
			testScenario{line: 3, steps: []testStep{{text: "a pipeline", line: 4}}},
			testScenario{line: 6, steps: []testStep{{text: "a pipeline", line: 7}}},
			testScenario{line: 9, steps: []testStep{{text: "a pipeline", line: 10}}},
			testScenario{line: 12, steps: []testStep{{text: "a pipeline", line: 13}, moon}},
		)
	}
	tests := []struct {
		name     string
		sources  []service.FeatureSource
		features map[string]service.FeatureFile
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
			sources: []service.FeatureSource{approvals, deploy},
			features: map[string]service.FeatureFile{
				approvals.Path: fourScenarios(testStep{text: "the moon is full", line: 14}),
				deploy.Path:    parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "a pipeline", line: 3}}}),
			},
			want: &ValidateResult{State: validationOK, Feature: []ValidateFeature{
				{Path: "approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4},
				{Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1},
			}},
		},
		{
			name:     "an undefined step",
			sources:  []service.FeatureSource{approvals},
			features: map[string]service.FeatureFile{approvals.Path: fourScenarios(testStep{text: "the moon is full", line: 14})},
			checks:   map[string]error{"the moon is full": integration.ErrUndefinedStep},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "approvals.feature", Name: "Manual approvals", NumberOfScenarios: 4,
				Problem: []ValidateProblem{{Type: problemUndefinedStep, Line: 14, Reason: `no sentence matches "the moon is full"`}},
			}}},
			wantJSON: `{"state":"INVALID","feature":[{"path":"approvals.feature","name":"Manual approvals","numberOfScenarios":4,"problem":[{"type":"UNDEFINED-STEP","line":14,"reason":"no sentence matches \"the moon is full\""}]}]}`,
		},
		{
			name:     "an unsupported step",
			sources:  []service.FeatureSource{deploy},
			features: map[string]service.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "a workflow should be triggered", line: 3}}})},
			checks:   map[string]error{"a workflow should be triggered": integration.ErrNotGitEngine},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemUnsupportedStep, Line: 3, Reason: integration.ErrNotGitEngine.Error()}},
			}}},
		},
		{
			name:     "a start on a merge request the engine cannot carry out is unsupported",
			sources:  []service.FeatureSource{deploy},
			features: map[string]service.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: "the workflow is started on the merge request", line: 3}}})},
			checks:   map[string]error{"the workflow is started on the merge request": integration.ErrNoMergeRequestStart},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemUnsupportedStep, Line: 3, Reason: integration.ErrNoMergeRequestStart.Error()}},
			}}},
		},
		{
			name:     "a refused value",
			sources:  []service.FeatureSource{deploy},
			features: map[string]service.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy", testScenario{line: 2, steps: []testStep{{text: `deploy to "Prod"`, line: 3}}})},
			checks:   map[string]error{`deploy to "Prod"`: errRefused},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", Name: "Deploy", NumberOfScenarios: 1,
				Problem: []ValidateProblem{{Type: problemInvalidValue, Line: 3, Reason: `{environment} "Prod": does not match ^[a-z]+$`}},
			}}},
		},
		{
			name:     "a syntax error",
			sources:  []service.FeatureSource{deploy},
			parseErr: map[string]error{deploy.Path: errors.Join(&service.LineError{Line: 3, Err: errors.New("parser: (3:5): expected a step")})},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path: "smoke/deploy.feature", NumberOfScenarios: 0,
				Problem: []ValidateProblem{{Type: problemSyntax, Line: 3, Reason: "parser: (3:5): expected a step"}},
			}}},
		},
		{
			name:     "a parse error that names no line",
			sources:  []service.FeatureSource{deploy},
			parseErr: map[string]error{deploy.Path: errors.New("parser: no such file")},
			want: &ValidateResult{State: validationInvalid, Feature: []ValidateFeature{{
				Path:    "smoke/deploy.feature",
				Problem: []ValidateProblem{{Type: problemSyntax, Reason: "parser: no such file"}},
			}}},
		},
		{
			name:    "a group conflict keeps the step problems",
			sources: []service.FeatureSource{deploy},
			features: map[string]service.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy",
				testScenario{line: 3, steps: []testStep{{text: "an unknown step", line: 4}}},
				testScenario{line: 6, steps: []testStep{{text: "a pipeline", line: 7}}},
			)},
			parseErr: map[string]error{deploy.Path: errors.Join(&service.LineError{Line: 6, Err: errGroup})},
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
			sources: []service.FeatureSource{deploy},
			features: map[string]service.FeatureFile{deploy.Path: parsedFeature(deploy, "Deploy",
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
			sources:  []service.FeatureSource{secret},
			features: map[string]service.FeatureFile{secret.Path: parsedFeature(secret, "Login", testScenario{line: 2, steps: []testStep{{text: `the token "glpat-x"`, line: 3}}})},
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
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, (*os.Root)(nil), "collection").Return(tt.sources, tt.discover).Once()
			parser := parserOf(tt.sources, tt.features, tt.parseErr)
			catalog := catalogOf(tt.checks)
			mask := tt.mask
			if mask == nil {
				mask = new(config.SecretMask)
			}

			// Act
			got, err := newValidateUseCase(parser, discovery, catalog, mask, config.Configuration{}).Execute(t.Context(), ValidateRequest{Path: "collection"})

			// Assert
			discovery.AssertExpectations(t)
			parser.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.Nil(t, got)
				assert.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, ErrorKindInvalid, e.Kind)
				assert.Equal(t, CodePathNotFound, e.Code)
				assert.NotContains(t, e.Message, "glpat-x")
				assert.NotContains(t, e.Reason, "glpat-x")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			if tt.wantJSON != "" {
				b, err := json.Marshal(got)
				require.NoError(t, err)
				assert.Equal(t, tt.wantJSON, string(b))
			}
		})
	}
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
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, (*os.Root)(nil), "collection").Return(nil, fmt.Errorf("discovery: %w", tt.cause)).Once()
			uc := newValidateUseCase(parserOf(nil, nil, nil), discovery, catalogOf(nil), new(config.SecretMask), config.Configuration{})

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Path: "collection"})

			// Assert
			assert.Nil(t, got)
			assert.ErrorIs(t, err, tt.cause)
			var e *Error
			assert.False(t, errors.As(err, &e))
		})
	}
}

func TestValidateUseCaseResolvesTheCollection(t *testing.T) {
	tests := []struct {
		name       string
		collection string
		wantPath   string
		wantDetail []FieldError
	}{
		{name: "a collection of the work directory", collection: "features", wantPath: "features"},
		{name: "a name that leaves the work directory", collection: "..", wantDetail: []FieldError{{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}}},
		{name: "a collection the work directory does not hold", collection: "smoke", wantDetail: []FieldError{{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionNotFound}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			workDirectory := newWorkDirectory(t)
			discovery := &servicemock.MockBasedDiscoveryService{}
			if tt.wantPath != "" {
				discovery.On("Discover", mock.Anything, mock.MatchedBy(func(root *os.Root) bool { return root != nil && root.Name() == workDirectory }), filepath.Join(workDirectory, tt.wantPath)).Return(nil, nil).Once()
			}
			uc := newValidateUseCase(parserOf(nil, nil, nil), discovery, catalogOf(nil), new(config.SecretMask), config.Configuration{Web: config.Web{WorkDirectory: workDirectory}})

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Collection: tt.collection})

			// Assert
			discovery.AssertExpectations(t)
			if tt.wantDetail == nil {
				require.NoError(t, err)
				assert.True(t, got.Valid())
				return
			}
			assert.Nil(t, got)
			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, ErrorKindInvalid, e.Kind)
			assert.Equal(t, CodeInvalidRequest, e.Code)
			assert.Equal(t, validateRefused, e.Reason)
			assert.Equal(t, tt.wantDetail, e.Detail)
		})
	}
}

func TestValidateUseCaseGivesThePathTheFileEndpointReads(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"s3cr3t-suite/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n"})
	mask := &config.SecretMask{}
	mask.Add("s3cr3t")
	cfg := config.Configuration{Web: config.Web{WorkDirectory: dir}}
	discovery, parser := featureServices(t)
	validate := newValidateUseCase(parser, discovery, catalogOf(nil), mask, cfg)
	read := newReadCollectionFileUseCase(mask, cfg)

	// Act
	result, err := validate.Execute(t.Context(), ValidateRequest{Collection: "s3cr3t-suite"})
	require.NoError(t, err)
	require.Len(t, result.Feature, 1)
	got, err := read.Execute(t.Context(), ReadCollectionFileRequest{Collection: "s3cr3t-suite", Path: result.Feature[0].Path})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "deploy.feature", result.Feature[0].Path)
	assert.Equal(t, "Feature: Deploy\n  Scenario: S\n    Given a\n", got.Text)
}

func TestValidateUseCaseReportsTheParametersFile(t *testing.T) {
	const header = "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\n"
	invalid := func(reasons ...string) []ValidateProblem {
		problems := make([]ValidateProblem, 0, len(reasons))
		for _, r := range reasons {
			problems = append(problems, ValidateProblem{Type: problemInvalidParams, Reason: r})
		}
		return problems
	}
	tests := []struct {
		name        string
		files       map[string]string
		wantPath    string
		wantProblem []ValidateProblem
	}{
		{
			name:     "a YAML file with no problem",
			files:    map[string]string{"parameters.yaml": header + "spec:\n  env: {type: string, enum: [dev, prod], default: dev}\n  replicas: {$ref: replicas, default: 2, description: Pods.}\n"},
			wantPath: "parameters.yaml",
		},
		{
			name:     "a JSON file with no problem",
			files:    map[string]string{"parameters.json": `{"apiVersion": "sauron.raitonbl.github.io/v1alpha1", "kind": "Parameters", "spec": {"replicas": {"type": "integer", "maximum": 5, "default": 3}}}`},
			wantPath: "parameters.json",
		},
		{
			name:        "both files",
			files:       map[string]string{"parameters.yaml": header, "parameters.json": "{}"},
			wantPath:    "parameters.yaml",
			wantProblem: invalid("parameters.yaml and parameters.json both exist: keep one"),
		},
		{
			name:        "not YAML",
			files:       map[string]string{"parameters.yaml": header + "spec: [\n"},
			wantPath:    "parameters.yaml",
			wantProblem: []ValidateProblem{{Type: problemSyntax, Reason: "yaml: line 3: did not find expected node content"}},
		},
		{
			name:        "not JSON",
			files:       map[string]string{"parameters.json": `{"kind": `},
			wantPath:    "parameters.json",
			wantProblem: []ValidateProblem{{Type: problemSyntax, Reason: "unexpected EOF"}},
		},
		{
			name:        "another kind",
			files:       map[string]string{"parameters.yaml": "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Configuration\n"},
			wantPath:    "parameters.yaml",
			wantProblem: invalid("kind \"Configuration\" is not Parameters"),
		},
		{
			name: "every declaration's problem, each once",
			files: map[string]string{"parameters.yaml": header + `spec:
  colour: {type: string, color: red}
  replicas: {type: integer, maxLength: 3}
  region: {$ref: regions}
  stage: {$ref: replicas, enum: [a]}
  size: {type: integer, maximum: 5, default: 9}
  flag: {type: boolean, default: "yes"}
  bad-name: {type: string}
`},
			wantPath: "parameters.yaml",
			wantProblem: invalid(
				`parameter "bad-name": a name holds letters, digits and underscores only, not starting with a digit`,
				`parameter "colour": unknown keywords color`,
				`parameter "flag": default: yes: not a boolean`,
				`parameter "region": $ref "regions" names no type of the configuration's types`,
				`parameter "replicas": maxLength applies only to a string`,
				`parameter "size": default: 9: greater than 5`,
				`parameter "stage": $ref takes only default and description beside it, not enum`,
			),
		},
		{
			name:        "a keyword written in another case",
			files:       map[string]string{"parameters.yaml": header + "spec:\n  name: {type: string, maxlength: 3}\n"},
			wantPath:    "parameters.yaml",
			wantProblem: invalid(`parameter "name": unknown keywords maxlength`),
		},
		{
			name:        "a value of another type than its keyword's",
			files:       map[string]string{"parameters.yaml": header + "spec:\n  name: {type: string, maxLength: \"3\"}\n"},
			wantPath:    "parameters.yaml",
			wantProblem: invalid("parameter \"name\": decode: decoding failed due to the following error(s):\n\n'maxLength' expected type 'int', got unconvertible type 'string'"),
		},
		{
			name:        "a declaration with no value",
			files:       map[string]string{"parameters.yaml": header + "spec:\n  name:\n"},
			wantPath:    "parameters.yaml",
			wantProblem: invalid("name has no value"),
		},
		{
			name:        "over 1 MiB",
			files:       map[string]string{"parameters.yaml": header + "# " + strings.Repeat("a", 1<<20)},
			wantPath:    "parameters.yaml",
			wantProblem: invalid("the file is larger than 1 MiB"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			files := map[string]string{"suite/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n"}
			for name, content := range tt.files {
				files["suite/"+name] = content
			}
			writeFiles(t, dir, files)
			cfg := config.Configuration{Web: config.Web{WorkDirectory: dir}, Types: map[string]config.Type{"replicas": {Type: config.TypeInteger, Minimum: new(1.0)}}}
			discovery, parser := featureServices(t)

			// Act
			got, err := newValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), cfg).Execute(t.Context(), ValidateRequest{Collection: "suite"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 2)
			assert.Equal(t, ValidateFeature{Path: tt.wantPath, Problem: tt.wantProblem}, got.Feature[1])
			assert.Equal(t, len(tt.wantProblem) == 0, got.Valid())
		})
	}
}

func TestValidateUseCaseReportsAParametersFileOutOfTheCollection(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"suite/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n",
		"other.yaml":           "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\n",
	})
	require.NoError(t, os.Symlink(filepath.Join(dir, "other.yaml"), filepath.Join(dir, "suite", "parameters.yaml")))
	discovery, parser := featureServices(t)

	// Act
	got, err := newValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), config.Configuration{}).Execute(t.Context(), ValidateRequest{Path: filepath.Join(dir, "suite")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Feature, 2)
	assert.Equal(t, ValidateFeature{Path: "suite/parameters.yaml", Problem: []ValidateProblem{{Type: problemInvalidParams, Reason: "cannot be opened inside the collection"}}}, got.Feature[1])
}

func TestValidateUseCaseReadsNoParametersFileForAFeatureFile(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n", "parameters.yaml": "not: a parameters file\n"})
	discovery, parser := featureServices(t)

	// Act
	got, err := newValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), config.Configuration{}).Execute(t.Context(), ValidateRequest{Path: filepath.Join(dir, "deploy.feature")})

	// Assert
	require.NoError(t, err)
	assert.True(t, got.Valid())
	assert.Len(t, got.Feature, 1)
}
