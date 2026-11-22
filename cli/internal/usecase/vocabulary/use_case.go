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
	catalog integration.Catalog
	types   runtime.Types
}

// NewUseCase returns the vocabulary use case: the document of cfg's repository and
// engine, the catalog's sentences the engine carries out and every placeholder type of
// types. It calls no service.
func NewUseCase(build config.BuildInfo, cfg config.Configuration, catalog integration.Catalog, types runtime.Types) usecase.UseCase[Request, *Result] {
	return &useCase{build: build, cfg: cfg, catalog: catalog, types: types}
}

func (u *useCase) Execute(context.Context, Request) (*Result, error) {
	if _, ok := u.cfg.Engine(); !ok {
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
			Types:         typesOf(u.types),
			DynamicValues: dynamicValues(),
			Sentences:     u.sentences(),
		},
	}, nil
}

func dynamicValues() []DynamicValue {
	values := runtime.DynamicValues()
	out := make([]DynamicValue, len(values))
	for i, v := range values {
		out[i] = DynamicValue{Path: v.Path, Description: v.Description}
	}
	return out
}

// sentences are the catalog's, those the engine cannot carry out left out.
func (u *useCase) sentences() []Sentence {
	var out []Sentence
	for _, d := range u.catalog.Definitions() {
		if d.Unsupported != nil {
			continue
		}
		e := d.Declaration.Expression
		out = append(out, Sentence{
			Keyword: d.Keyword, Text: d.Text, Description: d.Description, Example: d.Example,
			Source: d.Source, Parameters: parameters(e), Block: blockOf(e.Block, d.Columns),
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
