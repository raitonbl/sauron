package integration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/fx"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

const coreSourceName = "core"

type SentenceCatalog interface {
	// Sauron's sentences first, then each plugin's in plugin-name order, each in declaration order.
	// Those the configured engine cannot carry out are kept, marked Unsupported.
	Definitions() []SentenceDefinition
	// ErrUndefinedStep when no sentence matches; a value holding a dynamic value is not checked.
	Check(text string) error
	// Each sentence naming a type neither types, a project's, nor the configuration define, once per sentence and
	// type, in Definitions order. A project with any fails as a whole, even where no step uses the sentence.
	UndefinedTypes(types map[string]config.Type) []UndefinedType
	// A sentence s's engine cannot carry out is bound all the same, and fails with the reason.
	Bind(sc StepRegistry, b *runtime.Binder, s ScenarioScope) error
}

type sentenceCatalog struct {
	definitions []SentenceDefinition
	cfg         config.Configuration
	types       runtime.ParameterTypes
	sources     []sentenceSource
}

type sentenceCatalogParams struct {
	fx.In
	Config  config.Configuration
	Types   runtime.ParameterTypes
	Sources []sentenceSource `group:"sources"`
}

func newSentenceCatalog(in sentenceCatalogParams) *sentenceCatalog {
	return &sentenceCatalog{cfg: in.Config, types: in.Types, sources: in.Sources}
}

func (c *sentenceCatalog) start(ctx context.Context) error {
	return c.load(ctx, c.cfg, c.types, c.sources)
}

func (c *sentenceCatalog) load(ctx context.Context, cfg config.Configuration, types runtime.ParameterTypes, sources []sentenceSource) error {
	var all []SentenceDefinition
	for _, s := range sources {
		ds, err := s.Definitions(ctx, types)
		if err != nil {
			return err
		}
		all = append(all, ds...)
	}
	slices.SortStableFunc(all, func(a, b SentenceDefinition) int {
		return cmp.Or(cmp.Compare(c.rank(a.Source), c.rank(b.Source)), strings.Compare(a.Source, b.Source))
	})
	claimed := map[string]string{}
	for i := range all {
		d := &all[i]
		if other, ok := claimed[d.Text]; ok {
			return fmt.Errorf("integration: sentence %q is declared by both %q and %q", d.Text, other, d.Source)
		}
		claimed[d.Text] = d.Source
		if err := d.unsupportedReason(c.repositoryIsEngine(cfg), c.startsOnMergeRequest(cfg)); err != nil {
			d.Unsupported = err
		}
	}
	c.definitions = all
	return nil
}

func (c *sentenceCatalog) rank(name string) int {
	if name == coreSourceName {
		return 0
	}
	return 1
}

func (c *sentenceCatalog) Definitions() []SentenceDefinition {
	return slices.Clone(c.definitions)
}

func (c *sentenceCatalog) Check(text string) error {
	for _, d := range c.definitions {
		captures, ok := d.Declaration.Match(text)
		if !ok {
			continue
		}
		if d.Unsupported != nil {
			return d.Unsupported
		}
		return d.Declaration.Check(captures)
	}
	return ErrUndefinedStep
}

func (c *sentenceCatalog) UndefinedTypes(types map[string]config.Type) []UndefinedType {
	var out []UndefinedType
	for _, d := range c.definitions {
		seen := map[string]bool{}
		for _, p := range d.Declaration.Parameters {
			_, configured := c.cfg.Types[p.Name]
			_, own := types[p.Name]
			if p.Type != expression.Custom || configured || own || seen[p.Name] {
				continue
			}
			seen[p.Name] = true
			out = append(out, UndefinedType{Sentence: d.Text, Type: p.Name})
		}
	}
	return out
}

func (c *sentenceCatalog) Bind(sc StepRegistry, b *runtime.Binder, s ScenarioScope) error {
	_, git := s.Driver.(service.GitEngine)
	_, mergeRequest := s.Driver.(service.MergeRequestStarter)
	var errs []error
	for _, d := range c.definitions {
		inv := d.Bind
		if err := d.unsupportedReason(git, mergeRequest); err != nil {
			inv = c.failingBind(err)
		}
		stepFunc, err := b.StepFunc(d.Declaration, inv(s))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sc.Step(d.Declaration.Matcher(), stepFunc)
	}
	return errors.Join(errs...)
}

func (c *sentenceCatalog) failingBind(err error) func(ScenarioScope) runtime.Invoker {
	return func(ScenarioScope) runtime.Invoker {
		return runtime.InvokerFunc(func(context.Context, []any) error { return err })
	}
}

type SentenceDefinition struct {
	Keyword     string
	Text        string
	Description string
	Example     string
	// "core", or the alias of the plugin that declares the sentence.
	Source      string
	Declaration runtime.Declaration
	// Of the sentence's {table}; nil without one or when its source names none.
	Columns     []Column
	Unsupported error
	Bind        func(ScenarioScope) runtime.Invoker

	needsGitEngine           bool
	needsMergeRequestStarter bool
}

type UndefinedType struct {
	Sentence string
	// The placeholder's name, without its braces.
	Type string
}

type Column struct {
	Name     string
	Required bool
	Type     string
}

type sentenceSource interface {
	Definitions(ctx context.Context, types runtime.ParameterTypes) ([]SentenceDefinition, error)
}

type ScenarioScope struct {
	Driver builtin.Driver
	Tools  builtin.Toolkit
	State  *runtime.State
}

var (
	ErrUndefinedStep       = errors.New("integration: no sentence matches")
	ErrNotGitEngine        = errors.New("integration: the sentence needs the repository's CI as the engine: `$ref: repository`")
	ErrNoMergeRequestStart = errors.New("integration: the engine cannot start a workflow on a merge request: push a commit to it instead")
)

func (d SentenceDefinition) unsupportedReason(isGitEngine, startsOnMergeRequest bool) error {
	switch {
	case d.needsGitEngine && !isGitEngine:
		return ErrNotGitEngine
	case d.needsMergeRequestStarter && !startsOnMergeRequest:
		return ErrNoMergeRequestStart
	default:
		return nil
	}
}

// With no engine selected, the repository's own CI is the engine.
func (c *sentenceCatalog) repositoryIsEngine(cfg config.Configuration) bool {
	e, ok := cfg.Engine()
	return !ok || e.IsRepositoryCI()
}

// Only GitHub's own CI is refused: validate takes a configuration that names no
// repository, and reports nothing for it.
func (c *sentenceCatalog) startsOnMergeRequest(cfg config.Configuration) bool {
	return c.repositoryIsEngine(cfg) && cfg.Repository.Kind != config.KindGitHub
}

type StepRegistry interface {
	Step(expr, stepFunc any)
}
