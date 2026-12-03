package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Values maps a parameter's name to its shared value as text, or to nil to remove it.
type SaveProjectValuesRequest struct {
	Project string
	Values  map[string]*string
}

type SaveProjectValuesResult struct{}

type saveProjectValuesUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

const saveValuesRefused = "the values cannot be saved"

// Sets the project's shared values, all or none: each name is a parameter the project's scenarios use, as its
// parameter list gives them, and each value one its schema takes.
func newSaveProjectValuesUseCase(in saveProjectValuesUseCaseParams) appusecase.UseCase[SaveProjectValuesRequest, *SaveProjectValuesResult] {
	reader := projectReader{parser: in.Parser, discovery: in.Discovery}
	return appusecase.NewUseCase(func(ctx context.Context, req SaveProjectValuesRequest) (*SaveProjectValuesResult, error) {
		opened, err := openNamedProject(ctx, in.Resolver, req.Project, "")
		if err != nil {
			return nil, err
		}
		if opened.refusal != nil {
			return nil, appusecase.NotFound("project", req.Project)
		}
		changes, details := valueChanges(reader.usedParameters(ctx, opened.source, nil), opened.source.Project, req.Values)
		_ = opened.source.Close()
		if len(details) > 0 {
			return nil, invalidRequest(saveValuesRefused, details, nil)
		}
		err = in.Resolver.SaveValues(ctx, req.Project, changes)
		switch {
		case errors.Is(err, service.ErrProjectNotFound):
			return nil, appusecase.NotFound("project", req.Project)
		case err != nil:
			return nil, fmt.Errorf("save values of %s: %w", req.Project, err)
		}
		return &SaveProjectValuesResult{}, nil
	})
}

// The changes, by name, or every field error that refuses them.
func valueChanges(used []ProjectParameter, project model.Project, values map[string]*string) ([]service.ValueChange, []appusecase.FieldError) {
	if len(values) == 0 {
		return nil, []appusecase.FieldError{appusecase.InvalidField("values", "names no parameter")}
	}
	// A local project's file is edited in place, which a file that does not read cannot be.
	if project.Kind != model.ProjectKindGit && project.Problems[project.ValuesFile] != nil {
		return nil, []appusecase.FieldError{appusecase.InvalidField("values", project.ValuesFile+" has problems: validation lists them")}
	}
	var (
		changes []service.ValueChange
		details []appusecase.FieldError
	)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		i := slices.IndexFunc(used, func(p ProjectParameter) bool { return p.Name == name })
		if i < 0 {
			details = append(details, appusecase.InvalidField("values."+name, "not a parameter the project's scenarios use"))
			continue
		}
		schema, value := used[i].Schema, values[name]
		if value != nil {
			reason := ""
			if strings.TrimSpace(*value) == "" {
				reason = "is blank: send null to remove the value"
			} else if err := runtime.CheckValue(schema.configType(), *value); err != nil {
				reason = err.Error()
			}
			if reason != "" {
				details = append(details, appusecase.InvalidField("values."+name, reason))
				continue
			}
		}
		changes = append(changes, service.ValueChange{Name: name, Type: schema.Type, Value: value})
	}
	return changes, details
}
