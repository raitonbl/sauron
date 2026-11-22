package usecase

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// ErrVocabularyNoEngine is returned when the configuration selects no engine: which sentences are
// usable depends on it.
var ErrVocabularyNoEngine = errors.New("vocabulary: the vocabulary depends on the engine; set --engine")

// vocabularyUseCase describes what scenarios may be written with the configured
// repository, engine and plugins: the sentences, every placeholder type and the dynamic
// values, as one versioned document.
type vocabularyUseCase struct {
	build   config.BuildInfo
	cfg     config.Configuration
	catalog integration.Catalog
	types   runtime.Types
}

// NewVocabularyUseCase returns the vocabulary use case: the document of cfg's repository and
// engine, the catalog's sentences the engine carries out and every placeholder type of
// types. It calls no service.
func NewVocabularyUseCase(build config.BuildInfo, cfg config.Configuration, catalog integration.Catalog, types runtime.Types) UseCase[VocabularyRequest, *VocabularyResult] {
	return &vocabularyUseCase{build: build, cfg: cfg, catalog: catalog, types: types}
}

func (u *vocabularyUseCase) Execute(context.Context, VocabularyRequest) (*VocabularyResult, error) {
	if _, ok := u.cfg.Engine(); !ok {
		return nil, ErrVocabularyNoEngine
	}
	return &Vocabulary{
		APIVersion: vocabularyAPIVersion,
		Kind:       vocabularyKind,
		Metadata: VocabularyMetadata{
			CLI:        VocabularyCLI{Version: u.build.Version, Hash: u.build.Hash},
			Repository: u.cfg.Repository.Kind,
			Engine:     u.cfg.EngineName,
		},
		Spec: VocabularySpec{
			Types:         vocabularyTypesOf(u.types),
			DynamicValues: vocabularyDynamicValues(),
			Sentences:     u.sentences(),
		},
	}, nil
}

func vocabularyDynamicValues() []VocabularyDynamicValue {
	values := runtime.DynamicValues()
	out := make([]VocabularyDynamicValue, len(values))
	for i, v := range values {
		out[i] = VocabularyDynamicValue{Path: v.Path, Description: v.Description}
	}
	return out
}

// sentences are the catalog's, those the engine cannot carry out left out.
func (u *vocabularyUseCase) sentences() []VocabularySentence {
	var out []VocabularySentence
	for _, d := range u.catalog.Definitions() {
		if d.Unsupported != nil {
			continue
		}
		e := d.Declaration.Expression
		out = append(out, VocabularySentence{
			Keyword: d.Keyword, Text: d.Text, Description: d.Description, Example: d.Example,
			Source: d.Source, Parameters: vocabularyParameters(e), Block: vocabularyBlockOf(e.Block, d.Columns),
		})
	}
	slices.SortFunc(out, func(a, b VocabularySentence) int {
		return cmp.Or(cmp.Compare(vocabularyKeywordOrder[a.Keyword], vocabularyKeywordOrder[b.Keyword]), strings.Compare(a.Text, b.Text), strings.Compare(a.Source, b.Source))
	})
	return out
}

var vocabularyKeywordOrder = map[string]int{"Given": 0, "When": 1, "Then": 2}

func vocabularyParameters(e expression.Expression) []VocabularyParameter {
	out := make([]VocabularyParameter, len(e.Parameters))
	for i, p := range e.Parameters {
		out[i] = VocabularyParameter{Name: p.Name, Type: p.Name}
	}
	return out
}

func vocabularyBlockOf(b expression.Block, columns []integration.Column) *VocabularyBlock {
	switch b {
	case expression.TableBlock:
		out := &VocabularyBlock{Kind: vocabularyBlockTable}
		for _, c := range columns {
			out.Columns = append(out.Columns, VocabularyColumn{Name: c.Name, Required: c.Required, Type: c.Type})
		}
		return out
	case expression.DocStringBlock:
		return &VocabularyBlock{Kind: vocabularyBlockDocString}
	default:
		return nil
	}
}

// vocabularyTypesOf is the document's types: every one of ts, in its order (by name).
func vocabularyTypesOf(ts runtime.Types) []VocabularyType {
	all := ts.All()
	out := make([]VocabularyType, len(all))
	for i, t := range all {
		out[i] = VocabularyType{Name: t.Name, Description: t.Description, Schema: t.Schema, Builtin: t.Builtin}
	}
	return out
}
