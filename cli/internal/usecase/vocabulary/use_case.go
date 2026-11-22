// Package vocabulary is the use case that describes what scenarios may be written with
// the configured repository, engine and plugins: the sentences, every placeholder type
// and the dynamic values, as one versioned document.
package vocabulary

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/usecase"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// ErrNoEngine is returned when the configuration selects no engine: which sentences are
// usable depends on it.
var ErrNoEngine = errors.New("vocabulary: the vocabulary depends on the engine; set --engine")

type useCase struct {
	build   config.BuildInfo
	cfg     config.Configuration
	plugins plugin.Registry
}

// NewUseCase returns the vocabulary use case: the document of cfg's repository and
// engine, the sentences of the started plugins, and cfg's custom types. It calls no
// service.
func NewUseCase(build config.BuildInfo, cfg config.Configuration, plugins plugin.Registry) usecase.UseCase[Request, *Result] {
	return &useCase{build: build, cfg: cfg, plugins: plugins}
}

func (u *useCase) Execute(context.Context, Request) (*Result, error) {
	engine, ok := u.cfg.Engine()
	if !ok {
		return nil, ErrNoEngine
	}
	return &Vocabulary{
		APIVersion: apiVersion,
		Kind:       kind,
		Metadata: Metadata{
			CLI:        CLI{Version: u.build.Version, Hash: u.build.Hash},
			Repository: u.cfg.Repository.Kind,
			Engine:     u.cfg.EngineName,
		},
		Spec: Spec{
			Types:         u.types(),
			DynamicValues: dynamicValues(),
			Sentences:     u.sentences(engine.IsRepository()),
		},
	}, nil
}

// types are every built-in type and the configuration's, by name.
func (u *useCase) types() []Type {
	all := builtins()
	out := make([]Type, 0, len(all)+len(u.cfg.Types))
	for name, b := range all {
		out = append(out, Type{Name: name, Description: b.description, Schema: b.schema, Builtin: true})
	}
	for name, t := range u.cfg.Types {
		out = append(out, Type{Name: name, Description: t.Description, Schema: customSchema(t)})
	}
	slices.SortFunc(out, func(a, b Type) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func dynamicValues() []DynamicValue {
	values := runtime.DynamicValues()
	out := make([]DynamicValue, len(values))
	for i, v := range values {
		out[i] = DynamicValue{Path: v.Path, Description: v.Description}
	}
	return out
}

// sentences are Hecate's, without the Git-only ones unless gitEngine, and the plugins',
// which are expectations, so Then.
func (u *useCase) sentences(gitEngine bool) []Sentence {
	var out []Sentence
	for _, s := range integration.Sentences(gitEngine) {
		out = append(out, Sentence{
			Keyword: s.Keyword, Text: s.Text, Description: s.Description, Example: s.Example,
			Source: sourceCore, Parameters: parameters(s.Expression), Block: blockOf(s.Expression.Block, s.Columns),
		})
	}
	for _, s := range u.plugins.Sentences() {
		e := s.Expression
		out = append(out, Sentence{
			Keyword: "Then", Text: e.Text, Description: s.Description, Example: s.Example,
			Source: s.Plugin, Parameters: parameters(e), Block: blockOf(e.Block, nil),
		})
	}
	slices.SortFunc(out, func(a, b Sentence) int {
		return cmp.Or(cmp.Compare(keywordOrder[a.Keyword], keywordOrder[b.Keyword]), strings.Compare(a.Text, b.Text), strings.Compare(a.Source, b.Source))
	})
	return out
}

var keywordOrder = map[string]int{"Given": 0, "When": 1, "Then": 2}

func parameters(e expression.Expression) []Parameter {
	out := make([]Parameter, len(e.Parameters))
	for i, p := range e.Parameters {
		out[i] = Parameter{Name: p.Name, Type: p.Name}
	}
	return out
}

func blockOf(b expression.Block, columns []integration.Column) *Block {
	switch b {
	case expression.TableBlock:
		out := &Block{Kind: blockTable}
		for _, c := range columns {
			out.Columns = append(out.Columns, Column{Name: c.Name, Required: c.Required, Type: c.Type})
		}
		return out
	case expression.DocStringBlock:
		return &Block{Kind: blockDocString}
	default:
		return nil
	}
}
