package usecase

import (
	"cmp"
	"context"
	"path/filepath"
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

// A parameter the index does not declare is a string, with no default.
type ProjectParameter struct {
	Name              string          `json:"name"`
	NumberOfScenarios int             `json:"numberOfScenarios"`
	Schema            ParameterSchema `json:"schema"`
	// The value a run takes when it is given none, as text.
	Default *string `json:"default,omitempty"`
	// The values file's value, the New execution form's prefill.
	Value       *string  `json:"value,omitempty"`
	Description string   `json:"description,omitempty"`
	Examples    []string `json:"examples,omitempty"`
}

// The keywords of config.Type a value is checked against.
type ParameterSchema struct {
	Type             string   `json:"type"`
	Enum             []any    `json:"enum,omitempty"`
	Pattern          string   `json:"pattern,omitempty"`
	MinLength        *int     `json:"minLength,omitempty"`
	MaxLength        *int     `json:"maxLength,omitempty"`
	Minimum          *float64 `json:"minimum,omitempty"`
	Maximum          *float64 `json:"maximum,omitempty"`
	ExclusiveMinimum *float64 `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum *float64 `json:"exclusiveMaximum,omitempty"`
	Format           string   `json:"format,omitempty"`
}

// Project and Commit are the API's, opened with the ProjectResolver and closed by the use case.
type ListProjectParametersRequest struct {
	Project, Commit string
	// Only the parameters the selected scenarios use; as model.ParseSelection takes them.
	Scenario []string
	appusecase.PageRequest
}

type ListProjectParametersResult = appusecase.Page[ProjectParameter]

type listProjectParametersUseCase struct {
	reader   projectReader
	mask     *config.SecretMask
	resolver service.ProjectResolver
}

// Reads the parameters a project's selected scenarios use. A value of the index or the values file is a secret's text
// when unmasked.
type projectReader struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
}

type listProjectParametersUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Mask      *config.SecretMask
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

func newListProjectParametersUseCase(in listProjectParametersUseCaseParams) appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult] {
	return &listProjectParametersUseCase{reader: projectReader{parser: in.Parser, discovery: in.Discovery}, mask: in.Mask, resolver: in.Resolver}
}

const listParametersRefused = "the parameters cannot be listed"

// The parameters the selected scenarios refer to, masked; see projectReader.usedParameters.
func (u *listProjectParametersUseCase) Execute(ctx context.Context, req ListProjectParametersRequest) (*ListProjectParametersResult, error) {
	opened, err := openNamedProject(ctx, u.resolver, req.Project, req.Commit)
	if err != nil {
		return nil, err
	}
	if opened.refusal != nil {
		return nil, appusecase.NotFound("project", req.Project)
	}
	defer func() { _ = opened.source.Close() }()
	selection, err := model.ParseSelection(req.Scenario)
	if err != nil {
		return nil, invalidRequest(listParametersRefused, scenarioDetails(err), nil)
	}
	used := u.reader.usedParameters(ctx, opened.source, selection)
	for i := range used {
		used[i] = u.masked(used[i])
	}
	return appusecase.NewPage(used, req.PageRequest, ""), nil
}

// The parameters the selected scenarios refer to, by name, after their outlines are expanded, each as the index
// declares it, with the values file's value; unmasked. A feature file or a template that cannot be read is skipped:
// validation reports it.
func (r projectReader) usedParameters(ctx context.Context, src *service.ProjectSource, selection model.Selection) []ProjectParameter {
	scenarios := r.scenarioCounts(ctx, src, selection)
	all := make([]ProjectParameter, 0, len(scenarios))
	for name, n := range scenarios {
		all = append(all, r.parameterOf(name, n, src.Project))
	}
	slices.SortFunc(all, func(a, b ProjectParameter) int { return cmp.Compare(a.Name, b.Name) })
	return all
}

// By parameter name, how many selected scenarios use it.
func (r projectReader) scenarioCounts(ctx context.Context, src *service.ProjectSource, selection model.Selection) map[string]int {
	sources, _ := r.discovery.Discover(ctx, src)
	scenarios := map[string]int{}
	for _, fs := range sources {
		file := filepath.Base(fs.Path)
		if !selection.SelectsFile(file) {
			continue
		}
		feature, _ := r.parser.Parse(ctx, fs)
		for _, p := range feature.Pickles {
			if !selection.Selects(file, p.Name) {
				continue
			}
			for name := range r.namesOf(p) {
				scenarios[name]++
			}
		}
	}
	return scenarios
}

func (r projectReader) parameterOf(name string, scenarios int, project model.Project) ProjectParameter {
	p := ProjectParameter{Name: name, NumberOfScenarios: scenarios, Schema: ParameterSchema{Type: config.TypeString}}
	if v, ok := project.Values[name]; ok {
		p.Value = &v
	}
	d, ok := project.Parameters[name]
	if !ok {
		return p
	}
	t := typeOf(name, d.Type)
	p.Schema, p.Description, p.Examples = t.Schema, t.Description, t.Examples
	if d.Default != nil {
		p.Default = new(config.ValueText(d.Default))
	}
	return p
}

// Masked as the file endpoint masks the index's and the values file's text.
func (u *listProjectParametersUseCase) masked(p ProjectParameter) ProjectParameter {
	if p.Default != nil {
		p.Default = new(u.mask.Mask(*p.Default))
	}
	if p.Value != nil {
		p.Value = new(u.mask.Mask(*p.Value))
	}
	p.Description = u.mask.Mask(p.Description)
	p.Schema = maskedSchema(u.mask, p.Schema)
	p.Examples = maskedTexts(u.mask, p.Examples)
	return p
}

func maskedSchema(mask *config.SecretMask, s ParameterSchema) ParameterSchema {
	s.Pattern = mask.Mask(s.Pattern)
	s.Enum = slices.Clone(s.Enum)
	for i, e := range s.Enum {
		if text, ok := e.(string); ok {
			s.Enum[i] = mask.Mask(text)
		}
	}
	return s
}

func maskedTexts(mask *config.SecretMask, texts []string) []string {
	out := slices.Clone(texts)
	for i, e := range out {
		out[i] = mask.Mask(e)
	}
	return out
}

func (r projectReader) namesOf(p *messages.Pickle) map[string]bool {
	names := map[string]bool{}
	for _, s := range p.Steps {
		for _, text := range r.textsOf(s) {
			found, _ := runtime.ParameterNames(text)
			for _, name := range found {
				names[name] = true
			}
		}
	}
	return names
}

func (r projectReader) textsOf(s *messages.PickleStep) []string {
	texts := []string{s.Text}
	if s.Argument == nil {
		return texts
	}
	if d := s.Argument.DocString; d != nil {
		texts = append(texts, d.Content)
	}
	if t := s.Argument.DataTable; t != nil {
		for _, row := range t.Rows {
			for _, cell := range row.Cells {
				texts = append(texts, cell.Value)
			}
		}
	}
	return texts
}

func schemaOf(t config.Type) ParameterSchema {
	return ParameterSchema{
		Type: t.Type, Enum: t.Enum, Pattern: t.Pattern, MinLength: t.MinLength, MaxLength: t.MaxLength,
		Minimum: t.Minimum, Maximum: t.Maximum, ExclusiveMinimum: t.ExclusiveMinimum, ExclusiveMaximum: t.ExclusiveMaximum,
		Format: t.Format,
	}
}

func (s ParameterSchema) configType() config.Type {
	return config.Type{
		Type: s.Type, Enum: s.Enum, Pattern: s.Pattern, MinLength: s.MinLength, MaxLength: s.MaxLength,
		Minimum: s.Minimum, Maximum: s.Maximum, ExclusiveMinimum: s.ExclusiveMinimum, ExclusiveMaximum: s.ExclusiveMaximum,
		Format: s.Format,
	}
}

// The value of each parameter the project uses: the one given, else its default. Every one with neither, or with a
// value its schema refuses, is a field error.
func parameterValues(used []ProjectParameter, given map[string]string) (map[string]string, []appusecase.FieldError) {
	values := map[string]string{}
	var details []appusecase.FieldError
	for _, p := range used {
		value, ok := given[p.Name]
		if (!ok || strings.TrimSpace(value) == "") && p.Default != nil {
			value = *p.Default
		}
		reason := "needs a value"
		if strings.TrimSpace(value) != "" {
			err := runtime.CheckValue(p.Schema.configType(), value)
			if err == nil {
				values[p.Name] = value
				continue
			}
			reason = err.Error()
		}
		details = append(details, appusecase.InvalidField("parameters."+p.Name, reason))
	}
	return values, details
}
