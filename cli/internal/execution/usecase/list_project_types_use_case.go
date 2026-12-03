package usecase

import (
	"context"
	"maps"
	"slices"

	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// A custom type of the project's index, which applies to the project's parameters only and wins there over the
// configuration's type of that name.
type ProjectType struct {
	Name        string          `json:"name"`
	Schema      ParameterSchema `json:"schema"`
	Description string          `json:"description,omitempty"`
	Examples    []string        `json:"examples,omitempty"`
}

// Project and Commit are the API's, opened with the ProjectResolver and closed by the use case.
type ListProjectTypesRequest struct {
	Project, Commit string
	appusecase.PageRequest
}

type ListProjectTypesResult = appusecase.Page[ProjectType]

type listProjectTypesUseCaseParams struct {
	fx.In
	Mask *config.SecretMask
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

func newListProjectTypesUseCase(in listProjectTypesUseCaseParams) appusecase.UseCase[ListProjectTypesRequest, *ListProjectTypesResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req ListProjectTypesRequest) (*ListProjectTypesResult, error) {
		opened, err := openNamedProject(ctx, in.Resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		if opened.refusal != nil {
			return nil, appusecase.NotFound("project", req.Project)
		}
		src := opened.source
		defer func() { _ = src.Close() }()
		all := make([]ProjectType, 0, len(src.Types))
		for _, name := range slices.Sorted(maps.Keys(src.Types)) {
			t := typeOf(name, src.Types[name])
			t.Schema, t.Description, t.Examples = maskedSchema(in.Mask, t.Schema), in.Mask.Mask(t.Description), maskedTexts(in.Mask, t.Examples)
			all = append(all, t)
		}
		return appusecase.NewPage(all, req.PageRequest, ""), nil
	})
}

func typeOf(name string, t config.Type) ProjectType {
	pt := ProjectType{Name: name, Schema: schemaOf(t), Description: t.Description}
	for _, e := range t.Examples {
		pt.Examples = append(pt.Examples, config.ValueText(e))
	}
	return pt
}
