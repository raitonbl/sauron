package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	messages "github.com/cucumber/messages/go/v34"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Values maps a parameter's name to the preset's value as text.
type CreateProjectPresetRequest struct {
	Project, Name string
	Values        map[string]string
}

type CreateProjectPresetResult = ProjectPreset

// Name, when set, renames the preset; Values, when set, become its values, every other one removed.
type UpdateProjectPresetRequest struct {
	Project, Preset string
	Name            *string
	Values          map[string]string
}

type UpdateProjectPresetResult = ProjectPreset

type RemoveProjectPresetRequest struct {
	Project, Preset string
}

type RemoveProjectPresetResult struct{}

type saveProjectPresetUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Mask      *config.SecretMask
	Cfg       config.Configuration
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

// Writes a project's preset files: a Git project's in its clone, never committed. A preset that scenarios use may be
// renamed or removed: validation then reports their tags.
type presetWriter struct {
	reader   projectReader
	mask     *config.SecretMask
	resolver service.ProjectResolver
	cfg      config.Configuration
}

func newPresetWriter(in saveProjectPresetUseCaseParams) presetWriter {
	return presetWriter{reader: projectReader{parser: in.Parser, discovery: in.Discovery}, mask: in.Mask, resolver: in.Resolver, cfg: in.Cfg}
}

const (
	createPresetRefused = "the preset cannot be created"
	updatePresetRefused = "the preset cannot be changed"
	reasonPresetName    = "lowercase letters, digits, underscores and dashes only, not starting with a dash"
	reasonPresetTaken   = "a preset of this name exists"
)

func newCreateProjectPresetUseCase(in saveProjectPresetUseCaseParams) appusecase.UseCase[CreateProjectPresetRequest, *CreateProjectPresetResult] {
	w := newPresetWriter(in)
	return appusecase.NewUseCase(func(ctx context.Context, req CreateProjectPresetRequest) (*CreateProjectPresetResult, error) {
		src, err := w.open(ctx, req.Project)
		if err != nil {
			return nil, err
		}
		project, scenarios := src.Project, w.scenarios(ctx, src)
		_ = src.Close()
		fill := runtime.NewPresetResolver(w.cfg)
		details := w.nameProblems(project, req.Name)
		changes, refused := w.changes(ctx, fill, project, nil, req.Values)
		if details = append(details, refused...); len(details) > 0 {
			return nil, invalidRequest(createPresetRefused, details, nil)
		}
		if err := w.resolver.SavePreset(ctx, req.Project, req.Name, changes); err != nil {
			return nil, w.errorOf(req.Project, req.Name, err)
		}
		// changes accepted every value with this fill.
		preset, _ := model.Preset{File: req.Name + ".preset.yaml", Values: req.Values}.Filled(ctx, fill)
		return new(presetOf(req.Name, preset, scenarios[req.Name], w.mask)), nil
	})
}

func newUpdateProjectPresetUseCase(in saveProjectPresetUseCaseParams) appusecase.UseCase[UpdateProjectPresetRequest, *UpdateProjectPresetResult] {
	w := newPresetWriter(in)
	return appusecase.NewUseCase(func(ctx context.Context, req UpdateProjectPresetRequest) (*UpdateProjectPresetResult, error) {
		src, err := w.open(ctx, req.Project)
		if err != nil {
			return nil, err
		}
		project, scenarios := src.Project, w.scenarios(ctx, src)
		_ = src.Close()
		preset, ok := project.Presets[req.Preset]
		if !ok {
			return nil, w.missing(project, req.Preset)
		}
		fill := runtime.NewPresetResolver(w.cfg)
		u, details := w.update(ctx, fill, project, preset, req)
		if len(details) > 0 {
			return nil, invalidRequest(updatePresetRefused, details, nil)
		}
		if err := w.write(ctx, req.Project, req.Preset, u); err != nil {
			return nil, err
		}
		name := u.name
		if req.Values != nil {
			preset.Values = req.Values
		}
		preset.File = name + strings.TrimPrefix(preset.File, req.Preset)
		// changes accepted every new value with this fill; a kept value it refuses leaves the preset unfilled.
		preset, _ = preset.Filled(ctx, fill)
		return new(presetOf(name, preset, scenarios[name], w.mask)), nil
	})
}

// What an update writes: the values' changes, then the rename when name is not the preset's.
type presetUpdate struct {
	name    string
	changes []service.ValueChange
}

// The update req asks for, or the problems that refuse it.
func (w presetWriter) update(ctx context.Context, fill runtime.Resolver, project model.Project, preset model.Preset, req UpdateProjectPresetRequest) (presetUpdate, []appusecase.FieldError) {
	u := presetUpdate{name: req.Preset}
	var details []appusecase.FieldError
	if req.Name != nil && *req.Name != req.Preset {
		u.name = *req.Name
		details = w.nameProblems(project, u.name)
	}
	if req.Name == nil && req.Values == nil {
		details = append(details, appusecase.InvalidField("name", "set name, values or both"))
	}
	if req.Values != nil {
		var refused []appusecase.FieldError
		u.changes, refused = w.changes(ctx, fill, project, preset.Values, req.Values)
		details = append(details, refused...)
	}
	return u, details
}

func newRemoveProjectPresetUseCase(in saveProjectPresetUseCaseParams) appusecase.UseCase[RemoveProjectPresetRequest, *RemoveProjectPresetResult] {
	w := newPresetWriter(in)
	return appusecase.NewUseCase(func(ctx context.Context, req RemoveProjectPresetRequest) (*RemoveProjectPresetResult, error) {
		if !service.ValidPresetName(req.Preset) {
			return nil, appusecase.NotFound("preset", req.Preset)
		}
		src, err := w.open(ctx, req.Project)
		if err != nil {
			return nil, err
		}
		_ = src.Close()
		if err := w.resolver.RemovePreset(ctx, req.Project, req.Preset); err != nil {
			return nil, w.errorOf(req.Project, req.Preset, err)
		}
		return &RemoveProjectPresetResult{}, nil
	})
}

// The project at its current state; the caller closes it.
func (w presetWriter) open(ctx context.Context, project string) (*service.ProjectSource, error) {
	opened, err := openNamedProject(ctx, w.resolver, project, "")
	if err != nil {
		return nil, err
	}
	if opened.refusal != nil {
		return nil, appusecase.NotFound("project", project)
	}
	return opened.source, nil
}

// By preset name, how many scenarios name it.
func (w presetWriter) scenarios(ctx context.Context, src *service.ProjectSource) map[string]int {
	scenarios := map[string]int{}
	w.reader.eachSelected(ctx, src, nil, func(_ string, p *messages.Pickle) { scenarios[service.PresetOf(p)]++ })
	return scenarios
}

// A name that is not one, or that a preset file of the project has, problems included.
func (w presetWriter) nameProblems(project model.Project, name string) []appusecase.FieldError {
	if !service.ValidPresetName(name) {
		return []appusecase.FieldError{appusecase.InvalidField("name", reasonPresetName)}
	}
	if w.exists(project, name) {
		return []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}}
	}
	return nil
}

func (w presetWriter) exists(project model.Project, name string) bool {
	_, ok := project.Presets[name]
	return ok || project.Problems[name+".preset.yaml"] != nil || project.Problems[name+".preset.json"] != nil
}

// A preset that does not read is the request's problem, which validation details; one with no file is not found.
func (w presetWriter) missing(project model.Project, name string) error {
	if service.ValidPresetName(name) && w.exists(project, name) {
		return invalidRequest(updatePresetRefused, []appusecase.FieldError{appusecase.InvalidField("preset", "the preset's file has problems: validation lists them")}, nil)
	}
	return appusecase.NotFound("preset", name)
}

// The changes that make current into values, each filled by fill and checked against its parameter's type, or the
// problems that refuse them. A parameter the index does not declare is a string.
func (w presetWriter) changes(ctx context.Context, fill runtime.Resolver, project model.Project, current, values map[string]string) ([]service.ValueChange, []appusecase.FieldError) {
	var (
		changes []service.ValueChange
		details []appusecase.FieldError
	)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		field, value := "values."+name, values[name]
		schema := w.reader.parameterOf(name, 0, project).Schema
		switch {
		case !config.ValidParameterName(name):
			details = append(details, appusecase.FieldError{Field: field, Code: appusecase.CodeInvalidParameterName, Reason: "letters, digits and underscores only"})
		case strings.TrimSpace(value) == "":
			details = append(details, appusecase.InvalidField(field, "is blank: leave the parameter out to take the shared value"))
		default:
			filled, err := fill(ctx, value)
			if err == nil {
				err = runtime.CheckValue(schema.configType(), filled)
			}
			if err != nil {
				details = append(details, appusecase.InvalidField(field, err.Error()))
				continue
			}
			changes = append(changes, service.ValueChange{Name: name, Type: schema.Type, Value: new(value)})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(current)) {
		if _, kept := values[name]; !kept {
			changes = append(changes, service.ValueChange{Name: name, Type: config.TypeString})
		}
	}
	return changes, details
}

func (w presetWriter) write(ctx context.Context, project, preset string, u presetUpdate) error {
	if u.changes != nil {
		if err := w.resolver.SavePreset(ctx, project, preset, u.changes); err != nil {
			return w.errorOf(project, preset, err)
		}
	}
	if u.name == preset {
		return nil
	}
	if err := w.resolver.RenamePreset(ctx, project, preset, u.name); err != nil {
		return w.errorOf(project, preset, err)
	}
	return nil
}

func (w presetWriter) errorOf(project, preset string, err error) error {
	switch {
	case errors.Is(err, service.ErrProjectNotFound):
		return appusecase.NotFound("project", project)
	case errors.Is(err, service.ErrPresetNotFound):
		return appusecase.NotFound("preset", preset)
	case errors.Is(err, service.ErrPresetExists):
		return invalidRequest(updatePresetRefused, []appusecase.FieldError{{Field: "name", Code: appusecase.CodePresetNameTaken, Reason: reasonPresetTaken}}, nil)
	}
	return fmt.Errorf("save preset %s of %s: %w", preset, project, err)
}
