package usecase

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

type GetVocabularyRequest struct{}

type GetVocabularyResult = Vocabulary

var ErrVocabularyNoEngine = errors.New("vocabulary: the vocabulary depends on the engine; set --engine")

type getVocabularyUseCase struct {
	build   config.BuildInfo
	cfg     config.Configuration
	catalog integration.SentenceCatalog
	types   runtime.ParameterTypes
}

func newGetVocabularyUseCase(build config.BuildInfo, cfg config.Configuration, catalog integration.SentenceCatalog, types runtime.ParameterTypes) appusecase.UseCase[GetVocabularyRequest, *GetVocabularyResult] {
	return &getVocabularyUseCase{build: build, cfg: cfg, catalog: catalog, types: types}
}

func (u *getVocabularyUseCase) Execute(context.Context, GetVocabularyRequest) (*GetVocabularyResult, error) {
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
			Types:         u.vocabularyTypesOf(u.types),
			DynamicValues: u.vocabularyDynamicValues(),
			Sentences:     u.supportedSentences(),
		},
	}, nil
}

func (u *getVocabularyUseCase) vocabularyDynamicValues() []VocabularyDynamicValue {
	values := runtime.DynamicValueFields()
	out := make([]VocabularyDynamicValue, len(values))
	for i, v := range values {
		out[i] = VocabularyDynamicValue{Path: v.Path, Description: v.Description}
	}
	return out
}

func (u *getVocabularyUseCase) supportedSentences() []VocabularySentence {
	var out []VocabularySentence
	for _, d := range u.catalog.Definitions() {
		if d.Unsupported != nil {
			continue
		}
		e := d.Declaration.Expression
		out = append(out, VocabularySentence{
			Keyword: d.Keyword, Text: d.Text, Description: d.Description, Example: d.Example,
			Source: d.Source, Parameters: u.vocabularyParameters(e), Block: u.vocabularyBlockOf(e.Block, d.Columns),
		})
	}
	slices.SortFunc(out, func(a, b VocabularySentence) int {
		return cmp.Or(cmp.Compare(vocabularyKeywordOrder[a.Keyword], vocabularyKeywordOrder[b.Keyword]), strings.Compare(a.Text, b.Text), strings.Compare(a.Source, b.Source))
	})
	return out
}

var vocabularyKeywordOrder = map[string]int{"Given": 0, "When": 1, "Then": 2}

func (u *getVocabularyUseCase) vocabularyParameters(e expression.Expression) []VocabularyParameter {
	out := make([]VocabularyParameter, len(e.Parameters))
	for i, p := range e.Parameters {
		out[i] = VocabularyParameter{Name: p.Name, Type: p.Name}
	}
	return out
}

func (u *getVocabularyUseCase) vocabularyBlockOf(b expression.Block, columns []integration.Column) *VocabularyBlock {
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

func (u *getVocabularyUseCase) vocabularyTypesOf(ts runtime.ParameterTypes) []VocabularyType {
	all := ts.All()
	out := make([]VocabularyType, len(all))
	for i, t := range all {
		out[i] = VocabularyType{Name: t.Name, Description: t.Description, Schema: t.Schema, Examples: t.Examples, Builtin: t.Builtin}
	}
	return out
}
