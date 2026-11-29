package integration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
)

const sourceCore = "core"

// Catalog is every sentence a scenario may use, from every source, read once the
// application has started.
type Catalog interface {
	// Definitions are the sentences in declaration order, Sauron's first, then each
	// plugin's, plugins in name order. Those the configured engine cannot carry out
	// are kept, marked Unsupported.
	Definitions() []Definition
	// Check reports why the sentence a step's text matches cannot run as written: the
	// engine cannot carry it out, or a literal value its type refuses. A value holding
	// a dynamic value is not checked; a text no sentence matches is ErrUndefinedStep.
	Check(text string) error
	// Bind binds every sentence to sc with b, for the scenario s. A sentence s's engine
	// cannot carry out is bound all the same, and fails with the reason.
	Bind(sc StepRegistry, b *runtime.Binder, s Scope) error
}

type catalog struct {
	definitions []Definition
}

// newCatalog reads every source once the application starts: the plugins' sentences
// are known only after their launch, which their source's own start hook does first.
func newCatalog(in struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    config.Configuration
	Types     runtime.Types
	Sources   []source `group:"sources"`
}) Catalog {
	c := &catalog{}
	in.Lifecycle.Append(fx.Hook{OnStart: func(ctx context.Context) error {
		return c.load(ctx, in.Config, in.Types, in.Sources)
	}})
	return c
}

func AsSource(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(source)), fx.ResultTags(`group:"sources"`)))
}

func (c *catalog) load(ctx context.Context, cfg config.Configuration, types runtime.Types, sources []source) error {
	var all []Definition
	for _, s := range sources {
		ds, err := s.Definitions(ctx, types)
		if err != nil {
			return err
		}
		all = append(all, ds...)
	}
	slices.SortStableFunc(all, func(a, b Definition) int {
		return cmp.Or(cmp.Compare(c.rank(a.Source), c.rank(b.Source)), strings.Compare(a.Source, b.Source))
	})
	claimed := map[string]string{}
	for i := range all {
		d := &all[i]
		if other, ok := claimed[d.Text]; ok {
			return fmt.Errorf("integration: sentence %q is declared by both %q and %q", d.Text, other, d.Source)
		}
		claimed[d.Text] = d.Source
		if err := d.unsupported(c.repositoryIsEngine(cfg), c.startsOnMergeRequest(cfg)); err != nil {
			d.Unsupported = err
		}
	}
	c.definitions = all
	return nil
}

func (c *catalog) rank(name string) int {
	if name == sourceCore {
		return 0
	}
	return 1
}

func (c *catalog) Definitions() []Definition {
	return slices.Clone(c.definitions)
}

func (c *catalog) Check(text string) error {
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

func (c *catalog) Bind(sc StepRegistry, b *runtime.Binder, s Scope) error {
	_, git := s.Driver.(service.GitEngine)
	_, mergeRequest := s.Driver.(service.MergeRequestStarter)
	var errs []error
	for _, d := range c.definitions {
		inv := d.Bind
		if err := d.unsupported(git, mergeRequest); err != nil {
			inv = c.fails(err)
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

func (c *catalog) fails(err error) func(Scope) runtime.Invoker {
	return func(Scope) runtime.Invoker {
		return runtime.InvokerFunc(func(context.Context, []any) error { return err })
	}
}

type Definition struct {
	Keyword     string
	Text        string
	Description string
	Example     string
	// Source is sourceCore or the name of the plugin that declares the sentence.
	Source      string
	Declaration runtime.Declaration
	// Columns are those of the sentence's {table}, with their placeholder types; nil
	// without one or when its source names none.
	Columns []Column
	// Unsupported is why the configured engine cannot carry the sentence out; nil when
	// it can.
	Unsupported error
	Bind        func(Scope) runtime.Invoker

	// gitOnly sentences need the repository's own CI as the engine.
	gitOnly           bool
	mergeRequestStart bool
}

type Column struct {
	Name     string
	Required bool
	Type     string
}

type source interface {
	Definitions(ctx context.Context, types runtime.Types) ([]Definition, error)
}

// Scope is what one scenario's sentences are bound to.
type Scope struct {
	Driver builtin.Driver
	Tools  builtin.Toolkit
	Shared *runtime.State
}

var (
	ErrUndefinedStep       = errors.New("integration: no sentence matches")
	ErrNotGitEngine        = errors.New("integration: the sentence needs the repository's CI as the engine: `$ref: repository`")
	ErrNoMergeRequestStart = errors.New("integration: the engine cannot start a workflow on a merge request: push a commit to it instead")
)

func (d Definition) unsupported(git, mergeRequest bool) error {
	switch {
	case d.gitOnly && !git:
		return ErrNotGitEngine
	case d.mergeRequestStart && !mergeRequest:
		return ErrNoMergeRequestStart
	default:
		return nil
	}
}

// With no engine selected, the repository's own CI is the engine.
func (c *catalog) repositoryIsEngine(cfg config.Configuration) bool {
	e, ok := cfg.Engine()
	return !ok || e.IsRepository()
}

// Only GitHub's own CI is refused: validate takes a configuration that names no
// repository, and reports nothing for it.
func (c *catalog) startsOnMergeRequest(cfg config.Configuration) bool {
	return c.repositoryIsEngine(cfg) && cfg.Repository.Kind != config.KindGitHub
}

type StepRegistry interface {
	Step(expr, stepFunc any)
}
