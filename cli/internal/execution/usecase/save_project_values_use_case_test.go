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

const valuesFeature = "Feature: A\n  Scenario: S\n    Given {{ .Parameters.env }} {{ .Parameters.retries }} {{ .Parameters.debug }}\n"

func TestSaveProjectValuesUseCase(t *testing.T) {
	params := map[string]config.Parameter{
		"env":     {Type: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}}},
		"retries": {Type: config.Type{Type: config.TypeInteger, Minimum: new(0.0)}},
		"debug":   {Type: config.Type{Type: config.TypeBoolean}},
	}
	tests := []struct {
		name       string
		project    model.Project
		values     map[string]*string
		saveErr    error
		want       []service.ValueChange
		wantKind   appusecase.ErrorKind
		wantDetail []appusecase.FieldError
	}{
		{
			name:   "each value set or removed, typed as its parameter, by name",
			values: map[string]*string{"retries": new("3"), "env": new("prod"), "debug": nil},
			want: []service.ValueChange{
				{Name: "debug", Type: config.TypeBoolean}, {Name: "env", Type: config.TypeString, Value: new("prod")}, {Name: "retries", Type: config.TypeInteger, Value: new("3")},
			},
		},
		{
			name:     "every refused value at once, and nothing saved",
			values:   map[string]*string{"env": new("qa"), "retries": new("-1"), "debug": new(" "), "other": new("x")},
			wantKind: appusecase.ErrorKindInvalid,
			wantDetail: []appusecase.FieldError{
				appusecase.InvalidField("values.debug", "is blank: send null to remove the value"),
				appusecase.InvalidField("values.env", "not one of dev, prod"),
				appusecase.InvalidField("values.other", "not a parameter the project's scenarios use"),
				appusecase.InvalidField("values.retries", "less than 0"),
			},
		},
		{
			name: "no value", values: map[string]*string{},
			wantKind: appusecase.ErrorKindInvalid, wantDetail: []appusecase.FieldError{appusecase.InvalidField("values", "names no parameter")},
		},
		{
			name:     "a local project whose values file does not read",
			project:  model.Project{ValuesFile: "values.yaml", Problems: map[string]error{"values.yaml": errors.New("bad")}},
			values:   map[string]*string{"env": new("dev")},
			wantKind: appusecase.ErrorKindInvalid, wantDetail: []appusecase.FieldError{appusecase.InvalidField("values", "values.yaml has problems: validation lists them")},
		},
		{
			name:    "a Git project's values file does not matter: its values go to the marker",
			project: model.Project{Kind: model.ProjectKindGit, ValuesFile: "values.yaml", Problems: map[string]error{"values.yaml": errors.New("bad")}},
			values:  map[string]*string{"env": new("dev")},
			want:    []service.ValueChange{{Name: "env", Type: config.TypeString, Value: new("dev")}},
		},
		{
			name: "the project vanished before the save", values: map[string]*string{"env": new("dev")},
			saveErr: service.ErrProjectNotFound, want: []service.ValueChange{{Name: "env", Type: config.TypeString, Value: new("dev")}},
			wantKind: appusecase.ErrorKindNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"features/a.feature": valuesFeature})
			discovery, parser := featureServices(t)
			tt.project.Name, tt.project.Parameters = "features", params
			src := featuresSource(t, dir, tt.project)
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", "").Return(src, nil).Once()
			if tt.want != nil {
				resolver.On("SaveValues", mock.Anything, "features", tt.want).Return(tt.saveErr).Once()
			}
			uc := newSaveProjectValuesUseCase(saveProjectValuesUseCaseParams{Parser: parser, Discovery: discovery, Resolver: resolver})

			// Act
			_, err := uc.Execute(t.Context(), SaveProjectValuesRequest{Project: "features", Values: tt.values})

			// Assert
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
			if tt.wantKind == 0 {
				require.NoError(t, err)
				return
			}
			refused, ok := errors.AsType[*appusecase.Error](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, tt.wantKind, refused.Kind)
			assert.Equal(t, tt.wantDetail, refused.Detail)
		})
	}
}

func TestSaveProjectValuesUseCaseOfNoSuchProject(t *testing.T) {
	// Arrange
	resolver := &servicemock.MockBasedProjectResolver{}
	resolver.On("Open", mock.Anything, "nope", "").Return(nil, service.ErrProjectNotFound).Once()
	discovery, parser := featureServices(t)
	uc := newSaveProjectValuesUseCase(saveProjectValuesUseCaseParams{Parser: parser, Discovery: discovery, Resolver: resolver})

	// Act
	_, err := uc.Execute(t.Context(), SaveProjectValuesRequest{Project: "nope", Values: map[string]*string{"env": new("dev")}})

	// Assert
	refused, ok := errors.AsType[*appusecase.Error](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, appusecase.ErrorKindNotFound, refused.Kind)
	resolver.AssertNotCalled(t, "SaveValues", mock.Anything, mock.Anything, mock.Anything)
}
