package usecase

import (
	"cmp"
	"context"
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

const (
	valueSourceValues  = "values"
	valueSourceWeb     = "web"
	valueSourceDefault = "default"
)

// A parameter the index does not declare is a string, with no default.
type ProjectParameter struct {
	Name              string          `json:"name"`
	NumberOfScenarios int             `json:"numberOfScenarios"`
	Schema            ParameterSchema `json:"schema"`
	// Whether it has neither a shared value nor a default.
	Required bool `json:"required"`
	// Where the value a run reads when given none comes from; "" when Required.
	ValueSource string `json:"valueSource,omitempty"`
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

// The parameters the selected scenarios refer to and the ones the index declares, masked; see
// projectReader.usedParameters.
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
	scenarios := map[string]int{}
	for name := range opened.source.Parameters {
		scenarios[name] = 0
	}
	for _, counts := range u.reader.scenarioCounts(ctx, opened.source, selection) {
		for name, n := range counts {
			scenarios[name] += n
		}
	}
	used := u.reader.parametersOf(scenarios, opened.source.Project)
	for i := range used {
		used[i] = u.masked(used[i])
	}
	return appusecase.NewPage(used, req.PageRequest, ""), nil
}

// The parameters the selected scenarios refer to, by name, after their outlines are expanded, each as the index
// declares it, with the values file's value; unmasked. A feature file or a template that cannot be read is skipped:
// validation reports it.
func (r projectReader) usedParameters(ctx context.Context, src *service.ProjectSource, selection model.Selection) []ProjectParameter {
	scenarios := map[string]int{}
	for _, counts := range r.scenarioCounts(ctx, src, selection) {
		for name, n := range counts {
			scenarios[name] += n
		}
	}
	return r.parametersOf(scenarios, src.Project)
}

// As usedParameters, by the preset of the scenarios that use them, "" for the scenarios with none.
func (r projectReader) usedParametersByPreset(ctx context.Context, src *service.ProjectSource, selection model.Selection) map[string][]ProjectParameter {
	out := map[string][]ProjectParameter{}
	for preset, counts := range r.scenarioCounts(ctx, src, selection) {
		out[preset] = r.parametersOf(counts, src.Project)
	}
	return out
}

func (r projectReader) parametersOf(scenarios map[string]int, project model.Project) []ProjectParameter {
	all := make([]ProjectParameter, 0, len(scenarios))
	for name, n := range scenarios {
		all = append(all, r.parameterOf(name, n, project))
	}
	slices.SortFunc(all, func(a, b ProjectParameter) int { return cmp.Compare(a.Name, b.Name) })
	return all
}

// By the preset of the selected scenarios ("" for none, or for a tag that names no preset of src), then by parameter
// name, how many of them use it. Every preset of a selected scenario has an entry, even when its scenarios use no
// parameter.
func (r projectReader) scenarioCounts(ctx context.Context, src *service.ProjectSource, selection model.Selection) map[string]map[string]int {
	scenarios := map[string]map[string]int{}
	r.eachSelected(ctx, src, selection, func(_ string, p *messages.Pickle) {
		preset := service.PresetAmong(p, src.Presets)
		if scenarios[preset] == nil {
			scenarios[preset] = map[string]int{}
		}
		for name := range r.namesOf(p) {
			scenarios[preset][name]++
		}
	})
	return scenarios
}

// How many feature files the selection runs a scenario of, and every scenario of those files, selected or not, after
// the outlines are expanded; a feature file that cannot be read counts none.
// shortcut: reads the selected files once more than scenarioCounts does; count in its pass when creating gets slow.
func (r projectReader) selectedFeatureCounts(ctx context.Context, src *service.ProjectSource, selection model.Selection) (features, scenarios int) {
	sources, _ := r.discovery.Discover(ctx, src)
	for _, fs := range sources {
		file := fs.Name()
		if !selection.SelectsFile(file) {
			continue
		}
		feature, _ := r.parser.Parse(ctx, fs)
		if slices.ContainsFunc(feature.Pickles, func(p *messages.Pickle) bool { return selection.Selects(file, p.Name) }) {
			features++
			scenarios += len(feature.Pickles)
		}
	}
	return features, scenarios
}

// Yields each selected scenario with its file's name, after its outline is expanded, by file then line; a feature
// file that cannot be read yields none.
func (r projectReader) eachSelected(ctx context.Context, src *service.ProjectSource, selection model.Selection, yield func(file string, p *messages.Pickle)) {
	sources, _ := r.discovery.Discover(ctx, src)
	for _, fs := range sources {
		file := fs.Name()
		if !selection.SelectsFile(file) {
			continue
		}
		feature, _ := r.parser.Parse(ctx, fs)
		for _, p := range feature.Pickles {
			if selection.Selects(file, p.Name) {
				yield(file, p)
			}
		}
	}
}

func (r projectReader) parameterOf(name string, scenarios int, project model.Project) ProjectParameter {
	p := ProjectParameter{Name: name, NumberOfScenarios: scenarios, Schema: ParameterSchema{Type: config.TypeString}}
	v, shared := project.Values[name]
	if shared {
		p.Value = &v
	}
	d, declared := project.Parameters[name]
	if declared {
		t := typeOf(name, d.Type)
		p.Schema, p.Description, p.Examples = t.Schema, t.Description, t.Examples
	}
	if d.Default != nil {
		p.Default = new(config.ValueText(d.Default))
	}
	// A blank shared value is none, as model.Project.ParameterValues reads it.
	switch {
	case strings.TrimSpace(v) != "" && slices.Contains(project.WebValues, name):
		p.ValueSource = valueSourceWeb
	case strings.TrimSpace(v) != "":
		p.ValueSource = valueSourceValues
	case d.Default != nil:
		p.ValueSource = valueSourceDefault
	}
	p.Required = p.ValueSource == ""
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

// What the scenarios of an execution read: Parameters for those with no preset, PresetParameters by preset name.
type scenarioParameters struct {
	Parameters       map[string]string
	PresetParameters map[string]map[string]string
}

// As parameterValues, for the scenarios of each preset of used ("" for those with none), given valuesOf(preset). A
// refused value of a preset's scenarios names the preset, after those of the scenarios with none.
func presetParameterValues(used map[string][]ProjectParameter, valuesOf func(preset string) map[string]string) (scenarioParameters, []appusecase.FieldError) {
	values, details := parameterValues(used[""], valuesOf(""))
	out := scenarioParameters{Parameters: values}
	for _, preset := range slices.Sorted(maps.Keys(used)) {
		if preset == "" {
			continue
		}
		values, refused := parameterValues(used[preset], valuesOf(preset))
		for _, d := range refused {
			d.Reason = fmt.Sprintf("preset %q: %s", preset, d.Reason)
			details = append(details, d)
		}
		if out.PresetParameters == nil {
			out.PresetParameters = map[string]map[string]string{}
		}
		out.PresetParameters[preset] = values
	}
	return out, details
}
