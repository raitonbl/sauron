package usecase

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strings"

	messages "github.com/cucumber/messages/go/v34"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// A parameter the parameters file does not declare is a string, with no default.
type ProjectParameter struct {
	Name              string          `json:"name"`
	NumberOfScenarios int             `json:"numberOfScenarios"`
	Schema            ParameterSchema `json:"schema"`
	// The value a run takes when it is given none, as text.
	Default *string `json:"default,omitempty"`
	// The values file's value, the New execution form's prefill. shortcut: nil until the values file is read.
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

// Collection is the API's; Path, the command line's, is a collection's folder.
// shortcut: Path and the work directory go once Source and the ProjectResolver replace them.
type ListProjectParametersRequest struct {
	Project, Commit string
	Path            string
	Source          *service.ProjectSource
	// Only the parameters the selected scenarios use.
	Scenario []string
	appusecase.PageRequest
	// Set by the checks of a run's values only: a value of the parameters file is a secret's text when unmasked.
	unmasked bool
}

type ListProjectParametersResult = appusecase.Page[ProjectParameter]

type listProjectParametersUseCase struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	mask      *config.SecretMask
	cfg       config.Configuration
}

func newListProjectParametersUseCase(parser service.FeatureParser, discovery service.DiscoveryService, mask *config.SecretMask, cfg config.Configuration) appusecase.UseCase[ListProjectParametersRequest, *ListProjectParametersResult] {
	return &listProjectParametersUseCase{parser: parser, discovery: discovery, mask: mask, cfg: cfg}
}

// The parameters the collection's scenarios refer to, by name, after their outlines are expanded, each as its
// parameters file declares it. A feature file, a template or a parameters file that cannot be read is skipped:
// validation reports it.
func (u *listProjectParametersUseCase) Execute(ctx context.Context, req ListProjectParametersRequest) (*ListProjectParametersResult, error) {
	var root *os.Root
	path := req.Path
	if req.Project != "" {
		var err error
		if root, path, err = openCollection(u.cfg.Web.WorkDirectory, req.Project); err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }()
	}
	var declared map[string]config.Parameter
	if dir, err := openCollectionDir(root, req.Project, path); err == nil {
		params, _ := readParameters(dir, u.cfg.Types)
		declared = params.ByName
		_ = dir.Close()
	}
	sources, _ := u.discovery.Discover(ctx, root, path)
	scenarios := map[string]int{}
	for _, src := range sources {
		feature, _ := u.parser.Parse(ctx, src)
		for _, p := range feature.Pickles {
			for name := range u.namesOf(p) {
				scenarios[name]++
			}
		}
	}
	all := make([]ProjectParameter, 0, len(scenarios))
	for name, n := range scenarios {
		p := u.parameterOf(name, n, declared)
		if !req.unmasked {
			p = u.masked(p)
		}
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b ProjectParameter) int { return cmp.Compare(a.Name, b.Name) })
	return appusecase.NewPage(all, req.PageRequest, ""), nil
}

func (u *listProjectParametersUseCase) parameterOf(name string, scenarios int, declared map[string]config.Parameter) ProjectParameter {
	p := ProjectParameter{Name: name, NumberOfScenarios: scenarios, Schema: ParameterSchema{Type: config.TypeString}}
	d, ok := declared[name]
	if !ok {
		return p
	}
	t := d.Type
	p.Schema = ParameterSchema{
		Type: t.Type, Enum: t.Enum, Pattern: t.Pattern, MinLength: t.MinLength, MaxLength: t.MaxLength,
		Minimum: t.Minimum, Maximum: t.Maximum, ExclusiveMinimum: t.ExclusiveMinimum, ExclusiveMaximum: t.ExclusiveMaximum,
		Format: t.Format,
	}
	p.Description = t.Description
	for _, e := range t.Examples {
		p.Examples = append(p.Examples, config.ValueText(e))
	}
	if d.Default != nil {
		p.Default = new(config.ValueText(d.Default))
	}
	return p
}

// Masked as the file endpoint masks the parameters file's text.
func (u *listProjectParametersUseCase) masked(p ProjectParameter) ProjectParameter {
	if p.Default != nil {
		p.Default = new(u.mask.Mask(*p.Default))
	}
	p.Description = u.mask.Mask(p.Description)
	p.Schema.Pattern = u.mask.Mask(p.Schema.Pattern)
	p.Examples = slices.Clone(p.Examples)
	for i, e := range p.Examples {
		p.Examples[i] = u.mask.Mask(e)
	}
	p.Schema.Enum = slices.Clone(p.Schema.Enum)
	for i, e := range p.Schema.Enum {
		if s, ok := e.(string); ok {
			p.Schema.Enum[i] = u.mask.Mask(s)
		}
	}
	return p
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

func (s ParameterSchema) configType() config.Type {
	return config.Type{
		Type: s.Type, Enum: s.Enum, Pattern: s.Pattern, MinLength: s.MinLength, MaxLength: s.MaxLength,
		Minimum: s.Minimum, Maximum: s.Maximum, ExclusiveMinimum: s.ExclusiveMinimum, ExclusiveMaximum: s.ExclusiveMaximum,
		Format: s.Format,
	}
}

// The value of each parameter the collection uses: the one given, else its default. Every one with neither, or with a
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
