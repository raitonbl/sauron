package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

var presetParams = map[string]config.Parameter{
	"env":     {Type: config.Type{Type: config.TypeString, Enum: []any{"dev", "staging"}}},
	"retries": {Type: config.Type{Type: config.TypeInteger, Minimum: new(0.0)}},
}

// A project with the presets staging, read, and broken, whose file has a problem; its feature names staging twice.
func presetProject(t *testing.T) (*service.ProjectSource, *servicemock.MockBasedProjectResolver, saveProjectPresetUseCaseParams) {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"features/a.feature": presetsFeature})
	discovery, parser := featureServices(t)
	src := featuresSource(t, dir, model.Project{
		Name: "features", Parameters: presetParams,
		Presets:  map[string]model.Preset{"staging": {File: "staging.preset.json", Values: map[string]string{"env": "staging", "old": "x"}}},
		Problems: map[string]error{"broken.preset.yaml": errors.New("bad")},
	})
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Once()
	return src, resolver, saveProjectPresetUseCaseParams{Parser: parser, Discovery: discovery, Mask: new(config.SecretMask), Resolver: resolver, Cfg: presetConfig}
}

func assertRefused(t *testing.T, err error, kind appusecase.ErrorKind, detail []appusecase.FieldError) {
	t.Helper()
	refused, ok := errors.AsType[*appusecase.Error](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, kind, refused.Kind)
	assert.Equal(t, detail, refused.Detail)
}

func TestCreateProjectPresetUseCase(t *testing.T) {
	tests := []struct {
		name       string
		req        CreateProjectPresetRequest
		setup      func(r *servicemock.MockBasedProjectResolver)
		want       *ProjectPreset
		wantKind   appusecase.ErrorKind
		wantDetail []appusecase.FieldError
	}{
		{
			name: "the file is written, each value typed as its parameter; an undeclared one is a string",
			req:  CreateProjectPresetRequest{Name: "prod", Values: map[string]string{"retries": "3", "url": "{{ .HTTP.Servers.nexus.URL }}/repo"}},
			setup: func(r *servicemock.MockBasedProjectResolver) {
				r.On("SavePreset", mock.Anything, "features", "prod", []service.ValueChange{
					{Name: "retries", Type: config.TypeInteger, Value: new("3")}, {Name: "url", Type: config.TypeString, Value: new("{{ .HTTP.Servers.nexus.URL }}/repo")},
				}).Return(nil).Once()
			},
			want: &ProjectPreset{Name: "prod", File: "prod.preset.yaml", Tag: "@sauron_preset_prod", NumberOfScenarios: 1, Parameters: []PresetParameter{
				{Name: "retries", Value: "3", ResolvedValue: "3"}, {Name: "url", Value: "{{ .HTTP.Servers.nexus.URL }}/repo", ResolvedValue: "https://nexus.local/repo"},
			}},
		},
		{
			name: "every problem at once, a filled value checked by its type and a run-time field included, nothing written",
			req: CreateProjectPresetRequest{Name: "Prod", Values: map[string]string{
				"env": "qa", "retries": " ", "a-b": "x", "branch": "{{ .Git.Branch }}", "env2": "{{ .HTTP.Servers.npm.URL }}",
			}},
			wantKind: appusecase.ErrorKindInvalid,
			wantDetail: []appusecase.FieldError{
				appusecase.InvalidField("name", reasonPresetName),
				{Field: "values.a-b", Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
				appusecase.InvalidField("values.branch", `runtime: dynamic value "{{ .Git.Branch }}": .Git.Branch is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date`),
				appusecase.InvalidField("values.env", "not one of dev, staging"),
				appusecase.InvalidField("values.env2", `runtime: dynamic value "{{ .HTTP.Servers.npm.URL }}": .HTTP.Servers.npm.URL: map has no entry for key "npm"`),
				appusecase.InvalidField("values.retries", "is blank: leave the parameter out to take the shared value"),
			},
		},
		{
			name: "a name a preset has", req: CreateProjectPresetRequest{Name: "staging"},
			wantKind: appusecase.ErrorKindConflict, wantDetail: []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}},
		},
		{
			name: "a name a preset file with problems has", req: CreateProjectPresetRequest{Name: "broken"},
			wantKind: appusecase.ErrorKindConflict, wantDetail: []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src, resolver, params := presetProject(t)
			if tt.setup != nil {
				tt.setup(resolver)
			}
			uc := newCreateProjectPresetUseCase(params)
			tt.req.Project = "features"

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantKind != 0 {
				assertRefused(t, err, tt.wantKind, tt.wantDetail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestUpdateProjectPresetUseCase(t *testing.T) {
	tests := []struct {
		name       string
		req        UpdateProjectPresetRequest
		setup      func(r *servicemock.MockBasedProjectResolver)
		want       *ProjectPreset
		wantKind   appusecase.ErrorKind
		wantDetail []appusecase.FieldError
	}{
		{
			name: "the values replace the preset's, filled: one left out is removed",
			req:  UpdateProjectPresetRequest{Preset: "staging", Values: map[string]string{"retries": "2", "url": "{{ .HTTP.Servers.nexus.URL }}"}},
			setup: func(r *servicemock.MockBasedProjectResolver) {
				r.On("SavePreset", mock.Anything, "features", "staging", []service.ValueChange{
					{Name: "retries", Type: config.TypeInteger, Value: new("2")}, {Name: "url", Type: config.TypeString, Value: new("{{ .HTTP.Servers.nexus.URL }}")},
					{Name: "env", Type: config.TypeString}, {Name: "old", Type: config.TypeString},
				}).Return(nil).Once()
			},
			want: &ProjectPreset{Name: "staging", File: "staging.preset.json", Tag: "@sauron_preset_staging", NumberOfScenarios: 2, Parameters: []PresetParameter{
				{Name: "retries", Value: "2", ResolvedValue: "2"}, {Name: "url", Value: "{{ .HTTP.Servers.nexus.URL }}", ResolvedValue: "https://nexus.local"},
			}},
		},
		{
			name: "a rename alone keeps the values and the extension; the scenarios of the old tag are left without a preset",
			req:  UpdateProjectPresetRequest{Preset: "staging", Name: new("stage")},
			setup: func(r *servicemock.MockBasedProjectResolver) {
				r.On("RenamePreset", mock.Anything, "features", "staging", "stage").Return(nil).Once()
			},
			want: &ProjectPreset{Name: "stage", File: "stage.preset.json", Tag: "@sauron_preset_stage", Parameters: []PresetParameter{
				{Name: "env", Value: "staging", ResolvedValue: "staging"}, {Name: "old", Value: "x", ResolvedValue: "x"},
			}},
		},
		{
			name: "values then a rename",
			req:  UpdateProjectPresetRequest{Preset: "staging", Name: new("stage"), Values: map[string]string{"env": "dev", "old": "x"}},
			setup: func(r *servicemock.MockBasedProjectResolver) {
				r.On("SavePreset", mock.Anything, "features", "staging", []service.ValueChange{
					{Name: "env", Type: config.TypeString, Value: new("dev")}, {Name: "old", Type: config.TypeString, Value: new("x")},
				}).Return(nil).Once()
				r.On("RenamePreset", mock.Anything, "features", "staging", "stage").Return(nil).Once()
			},
			want: &ProjectPreset{Name: "stage", File: "stage.preset.json", Tag: "@sauron_preset_stage", Parameters: []PresetParameter{
				{Name: "env", Value: "dev", ResolvedValue: "dev"}, {Name: "old", Value: "x", ResolvedValue: "x"},
			}},
		},
		{
			name: "a name another preset file has", req: UpdateProjectPresetRequest{Preset: "staging", Name: new("broken")},
			wantKind: appusecase.ErrorKindConflict, wantDetail: []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}},
		},
		{
			name: "a name taken since the project was read", req: UpdateProjectPresetRequest{Preset: "staging", Name: new("stage")},
			setup: func(r *servicemock.MockBasedProjectResolver) {
				r.On("RenamePreset", mock.Anything, "features", "staging", "stage").Return(service.ErrPresetExists).Once()
			},
			wantKind: appusecase.ErrorKindConflict, wantDetail: []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}},
		},
		{
			name: "nothing to change", req: UpdateProjectPresetRequest{Preset: "staging"},
			wantKind: appusecase.ErrorKindInvalid, wantDetail: []appusecase.FieldError{appusecase.InvalidField("name", "set name, values or both")},
		},
		{
			name: "a preset whose file has problems", req: UpdateProjectPresetRequest{Preset: "broken", Name: new("fixed")},
			wantKind: appusecase.ErrorKindInvalid, wantDetail: []appusecase.FieldError{appusecase.InvalidField("preset", "the preset's file has problems: validation lists them")},
		},
		{name: "no such preset", req: UpdateProjectPresetRequest{Preset: "nope", Name: new("x")}, wantKind: appusecase.ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src, resolver, params := presetProject(t)
			if tt.setup != nil {
				tt.setup(resolver)
			}
			uc := newUpdateProjectPresetUseCase(params)
			tt.req.Project = "features"

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantKind != 0 {
				assertRefused(t, err, tt.wantKind, tt.wantDetail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRemoveProjectPresetUseCase(t *testing.T) {
	tests := []struct {
		name     string
		preset   string
		setup    func(r *servicemock.MockBasedProjectResolver)
		wantKind appusecase.ErrorKind
	}{
		{name: "the file is removed", preset: "staging", setup: func(r *servicemock.MockBasedProjectResolver) {
			r.On("RemovePreset", mock.Anything, "features", "staging").Return(nil).Once()
		}},
		{name: "no file of the preset", preset: "nope", setup: func(r *servicemock.MockBasedProjectResolver) {
			r.On("RemovePreset", mock.Anything, "features", "nope").Return(service.ErrPresetNotFound).Once()
		}, wantKind: appusecase.ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src, resolver, params := presetProject(t)
			tt.setup(resolver)
			uc := newRemoveProjectPresetUseCase(params)

			// Act
			_, err := uc.Execute(t.Context(), RemoveProjectPresetRequest{Project: "features", Preset: tt.preset})

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantKind != 0 {
				assertRefused(t, err, tt.wantKind, nil)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRemoveProjectPresetUseCaseRefusesWhatIsNoPresetName(t *testing.T) {
	// Arrange
	resolver := &servicemock.MockBasedProjectResolver{}
	uc := newRemoveProjectPresetUseCase(saveProjectPresetUseCaseParams{Mask: new(config.SecretMask), Resolver: resolver})

	// Act
	_, err := uc.Execute(t.Context(), RemoveProjectPresetRequest{Project: "features", Preset: "../index"})

	// Assert
	assertRefused(t, err, appusecase.ErrorKindNotFound, nil)
	resolver.AssertNotCalled(t, "RemovePreset", mock.Anything, mock.Anything, mock.Anything)
}
