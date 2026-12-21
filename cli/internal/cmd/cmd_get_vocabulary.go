package cmd

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var errVocabularyTable = errors.New("vocabulary has no table form: use -o yaml or -o json, or list one part: sentences, types")

// The flags of the vocabulary reads: the configuration that decides the vocabulary, and the output flags.
type vocabularyFlags struct {
	config configFlags
	output outputFlags
}

func (f *vocabularyFlags) bind(c *cobra.Command, build config.BuildInfo, formats ...components.Format) {
	f.config.bindSource(c.Flags(), build)
	f.config.bindHome(c.Flags(), build)
	f.config.bindRepositoryKind(c.Flags())
	f.config.bindEngine(c.Flags())
	f.output.bind(c.Flags(), formats...)
}

// The vocabulary document, read in this process: the sentences, the types and the dynamic values the configuration
// and its plugins give.
type vocabularyDocument struct {
	Raw  []byte
	Spec struct {
		Types         []jsontext.Value `json:"types"`
		DynamicValues []jsontext.Value `json:"dynamicValues"`
		Sentences     []jsontext.Value `json:"sentences"`
	} `json:"spec"`
}

type sentence struct {
	Keyword     string `json:"keyword"`
	Text        string `json:"text"`
	Description string `json:"description"`
	Example     string `json:"example"`
	Source      string `json:"source"`
}

type placeholderType struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Builtin     bool   `json:"builtin"`
}

// Loads the configuration and reads the vocabulary in process, then calls fn with it.
func (f *vocabularyFlags) run(c *cobra.Command, build config.BuildInfo, formats []components.Format, fn func(io.Writer, components.Format, vocabularyDocument) error) error {
	format, err := f.output.format(formats...)
	if err != nil {
		return err
	}
	cfg, err := f.config.load(build)
	if err != nil {
		return err
	}
	out := f.output.writer(c.OutOrStdout())
	return executeVocabulary(c.Context(), build, cfg, func(ctx context.Context, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) error {
		raw, err := encodeVocabulary(ctx, uc, string(components.FormatJSON))
		if err != nil {
			return err
		}
		doc := vocabularyDocument{Raw: raw}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("vocabulary: %w", err)
		}
		return fn(out, format, doc)
	})
}

func newGetVocabularyCmd(build config.BuildInfo) *cobra.Command {
	var flags vocabularyFlags
	formats := []components.Format{components.FormatTable, components.FormatJSON, components.FormatYAML}
	c := &cobra.Command{
		Use:     "vocabulary",
		Aliases: []string{"voc"},
		Short:   "Print the whole vocabulary document: the sentences, placeholder types and dynamic values scenarios may use",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if format, err := flags.output.format(formats...); err == nil && format == components.FormatTable {
				return errVocabularyTable
			}
			return flags.run(c, build, formats, func(out io.Writer, format components.Format, doc vocabularyDocument) error {
				return asErrored(components.WriteDocument(out, format, doc.Raw))
			})
		},
	}
	flags.bind(c, build, formats...)
	return c
}

func newGetSentencesCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags            vocabularyFlags
		selected, search string
	)
	c := &cobra.Command{
		Use:     "sentences",
		Aliases: []string{"sentence", "sen"},
		Short:   "List the sentences a step may use",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sel, err := parseSelector(selected, "kind", "source")
			if err != nil {
				return err
			}
			return flags.run(c, build, listFormats, func(out io.Writer, format components.Format, doc vocabularyDocument) error {
				table := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "kind"}, {Header: "source"}, {Header: "example", Wide: true}}}
				var keep []jsontext.Value
				var texts []string
				for _, raw := range doc.Spec.Sentences {
					var s sentence
					if err := json.Unmarshal(raw, &s); err != nil {
						return fmt.Errorf("vocabulary: %w", err)
					}
					if !sel.matches("kind", s.Keyword) || !sel.matches("source", s.Source) || !contains(search, s.Text, s.Description) {
						continue
					}
					keep = append(keep, raw)
					texts = append(texts, s.Text)
					table.Rows = append(table.Rows, []string{s.Text, s.Keyword, s.Source, strings.ReplaceAll(s.Example, "\n", " ")})
				}
				return writeVocabularyPart(out, format, "sentence", table, texts, keep)
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindSelector(c, &selected, "kind=, source=")
	c.Flags().StringVar(&search, "search", "", "only the rows whose text or description holds this, letter case aside")
	return c
}

func newGetTypesCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags  vocabularyFlags
		search string
	)
	c := &cobra.Command{
		Use:     "types",
		Aliases: []string{"type", "ty"},
		Short:   "List the placeholder types a sentence's values take",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return flags.run(c, build, listFormats, func(out io.Writer, format components.Format, doc vocabularyDocument) error {
				table := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "values"}, {Header: "builtin", Wide: true}}}
				var keep []jsontext.Value
				var typeNames []string
				for _, raw := range doc.Spec.Types {
					var ty placeholderType
					if err := json.Unmarshal(raw, &ty); err != nil {
						return fmt.Errorf("vocabulary: %w", err)
					}
					if !contains(search, ty.Name, ty.Description) {
						continue
					}
					keep = append(keep, raw)
					typeNames = append(typeNames, ty.Name)
					table.Rows = append(table.Rows, []string{ty.Name, ty.Description, fmt.Sprint(ty.Builtin)})
				}
				return writeVocabularyPart(out, format, "type", table, typeNames, keep)
			})
		},
	}
	flags.bind(c, build, listFormats...)
	c.Flags().StringVar(&search, "search", "", "only the rows whose name or description holds this, letter case aside")
	return c
}

func writeVocabularyPart(out io.Writer, format components.Format, kind string, table components.Table, names []string, raws []jsontext.Value) error {
	var err error
	switch format {
	case components.FormatName:
		err = components.WriteNames(out, kind, names)
	case components.FormatJSON, components.FormatYAML:
		err = components.WriteList(out, format, raws)
	default:
		err = table.Write(out, format == components.FormatWide)
	}
	return asErrored(err)
}

// True when search is empty or one of texts holds it, letter case aside.
func contains(search string, texts ...string) bool {
	if search == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), strings.ToLower(search)) {
			return true
		}
	}
	return false
}

// Reads the vocabulary in this process, its plugins launched with no settings checked, and calls fn with its use case.
func executeVocabulary(ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]) error, opts ...fx.Option) error {
	return asErrored(execute(ctx, build, cfg, fn, fx.Options(newFxOption(withPlugins(plugin.WithoutSettings())), fx.Options(opts...))))
}

func encodeVocabulary(ctx context.Context, uc appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult], format string) ([]byte, error) {
	doc, err := uc.Execute(ctx, executionusecase.GetVocabularyRequest{})
	if err != nil {
		return nil, err
	}
	return doc.Encode(format)
}
