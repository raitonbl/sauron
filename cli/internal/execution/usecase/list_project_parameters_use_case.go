package usecase

import (
	"cmp"
	"context"
	"maps"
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

// Source is the command line's, already open; Project and Commit are the API's, opened with the ProjectResolver and
// closed by the use case.
type ListProjectParametersRequest struct {
	Project, Commit string
	Source          *service.ProjectSource
	// Only the parameters the selected scenarios use; as model.ParseSelection takes them.
	Scenario []string
	appusecase.PageRequest
	// Set by the checks of a run's values only: a value of the index or the values file is a secret's text when
	// unmasked.
	unmasked bool
}

// The parameters page, plus every custom type of the project's index: the Parameters tab's custom types.
type ListProjectParametersResult struct {
	appusecase.Page[ProjectParameter]
	// By name; not paged, and nil when the index defines none.
	Types []ProjectType
}

// A custom type of the project's index, which wins over the configuration's type of that name.
type ProjectType struct {
	Name        string          `json:"name"`
	Schema      ParameterSchema `json:"schema"`
	Description string          `json:"description,omitempty"`
	Examples    []string        `json:"examples,omitempty"`
}

type listProjectParametersUseCase struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	mask      *config.SecretMask
	resolver  service.ProjectResolver
}

type listProjectParametersUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Mask      *config.SecretMask
	// The server's: the command line lists the parameters of the Source it opened.
	Resolver service.ProjectResolver `optional:"true"`
}

func newListProjectParametersUseCase(in listProjectParametersUseCaseParams) appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult] {
	return &listProjectParametersUseCase{parser: in.Parser, discovery: in.Discovery, mask: in.Mask, resolver: in.Resolver}
}

const listParametersRefused = "the parameters cannot be listed"

// The parameters the selected scenarios refer to, by name, after their outlines are expanded, each as the index
// declares it, with the values file's value, and every custom type of the index. A feature file or a template that
// cannot be read is skipped: validation reports it.
func (u *listProjectParametersUseCase) Execute(ctx context.Context, req ListProjectParametersRequest) (*ListProjectParametersResult, error) {
	src := req.Source
	if src == nil {
		var refusal *appusecase.FieldError
		var err error
		if src, refusal, err = openNamedProject(ctx, u.resolver, req.Project, req.Commit); err != nil {
			return nil, err
		}
		if refusal != nil {
			return nil, appusecase.NotFound("project", req.Project)
		}
		defer func() { _ = src.Close() }()
	}
	selection, err := model.ParseSelection(req.Scenario)
	if err != nil {
		return nil, invalidRequest(listParametersRefused, scenarioDetails(err), nil)
	}
	scenarios := u.scenarioCounts(ctx, src, selection)
	all := make([]ProjectParameter, 0, len(scenarios))
	for name, n := range scenarios {
		p := u.parameterOf(name, n, src.Project)
		if !req.unmasked {
			p = u.masked(p)
		}
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b ProjectParameter) int { return cmp.Compare(a.Name, b.Name) })
	var types []ProjectType
	for _, name := range slices.Sorted(maps.Keys(src.Types)) {
		pt := u.typeOf(name, src.Types[name])
		if !req.unmasked {
			pt.Schema, pt.Description, pt.Examples = u.maskedSchema(pt.Schema), u.mask.Mask(pt.Description), u.maskedTexts(pt.Examples)
		}
		types = append(types, pt)
	}
	return &ListProjectParametersResult{Page: *appusecase.NewPage(all, req.PageRequest, ""), Types: types}, nil
}

func (u *listProjectParametersUseCase) typeOf(name string, t config.Type) ProjectType {
	pt := ProjectType{Name: name, Schema: schemaOf(t), Description: t.Description}
	for _, e := range t.Examples {
		pt.Examples = append(pt.Examples, config.ValueText(e))
	}
	return pt
}

// By parameter name, how many selected scenarios use it.
func (u *listProjectParametersUseCase) scenarioCounts(ctx context.Context, src *service.ProjectSource, selection model.Selection) map[string]int {
	sources, _ := u.discovery.Discover(ctx, src)
	scenarios := map[string]int{}
	for _, fs := range sources {
		file := filepath.Base(fs.Path)
		if !selection.SelectsFile(file) {
			continue
		}
		feature, _ := u.parser.Parse(ctx, fs)
		for _, p := range feature.Pickles {
			if !selection.Selects(file, p.Name) {
				continue
			}
			for name := range u.namesOf(p) {
				scenarios[name]++
			}
		}
	}
	return scenarios
}

func (u *listProjectParametersUseCase) parameterOf(name string, scenarios int, project model.Project) ProjectParameter {
	p := ProjectParameter{Name: name, NumberOfScenarios: scenarios, Schema: ParameterSchema{Type: config.TypeString}}
	if v, ok := project.Values[name]; ok {
		p.Value = &v
	}
	d, ok := project.Parameters[name]
	if !ok {
		return p
	}
	t := u.typeOf(name, d.Type)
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
	p.Schema = u.maskedSchema(p.Schema)
	p.Examples = u.maskedTexts(p.Examples)
	return p
}

func (u *listProjectParametersUseCase) maskedSchema(s ParameterSchema) ParameterSchema {
	s.Pattern = u.mask.Mask(s.Pattern)
	s.Enum = slices.Clone(s.Enum)
	for i, e := range s.Enum {
		if text, ok := e.(string); ok {
			s.Enum[i] = u.mask.Mask(text)
		}
	}
	return s
}

func (u *listProjectParametersUseCase) maskedTexts(texts []string) []string {
	out := slices.Clone(texts)
	for i, e := range out {
		out[i] = u.mask.Mask(e)
	}
	return out
}

func (u *listProjectParametersUseCase) namesOf(p *messages.Pickle) map[string]bool {
	names := map[string]bool{}
	for _, s := range p.Steps {
		for _, text := range u.textsOf(s) {
			found, _ := runtime.ParameterNames(text)
			for _, name := range found {
				names[name] = true
			}
		}
	}
	return names
}

func (u *listProjectParametersUseCase) textsOf(s *messages.PickleStep) []string {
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
		details = append(details, appusecase.FieldError{Field: "parameters." + p.Name, Code: appusecase.CodeInvalidRequest, Reason: reason})
	}
	return values, details
}
