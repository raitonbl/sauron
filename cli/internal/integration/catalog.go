package integration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// sourceCore is the Source of Sauron's own sentences.
const sourceCore = "core"

// Catalog is every sentence a scenario may use, from every Source, read once the
// application has started.
type Catalog interface {
	// Definitions are the sentences in declaration order, Sauron's first, then each
	// plugin's, plugins in name order. Those the configured engine cannot carry out
	// are kept, marked Unsupported.
	Definitions() []Definition
	// Check reports why the sentence a step's text matches cannot run as written: the
	// engine cannot carry it out, or a literal value its type refuses. A value holding
	// a dynamic value is not checked, and a text no sentence matches passes.
	Check(text string) error
	// Bind binds every sentence to sc with b, for the scenario s. A sentence s's engine
	// cannot carry out is bound all the same, and fails with the reason.
	Bind(sc StepRegistry, b *runtime.Binder, s Scope) error
}

type catalog struct {
	definitions []Definition
	matchers    []*regexp.Regexp
}

// newCatalog reads every source once the application starts: the plugins' sentences
// are known only after their launch, which their source's own start hook does first.
func newCatalog(in struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    config.Configuration
	Types     runtime.Types
	Sources   []Source `group:"sources"`
}) Catalog {
	c := &catalog{}
	in.Lifecycle.Append(fx.Hook{OnStart: func(ctx context.Context) error {
		return c.load(ctx, in.Config, in.Types, in.Sources)
	}})
	return c
}

// AsSource adds what constructor returns, a Source, to the sources the Catalog reads.
func AsSource(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(Source)), fx.ResultTags(`group:"sources"`)))
}

func (c *catalog) load(ctx context.Context, cfg config.Configuration, types runtime.Types, sources []Source) error {
	var all []Definition
	for _, s := range sources {
		ds, err := s.Definitions(ctx, types)
		if err != nil {
			return err //nolint:wrapcheck // a source names itself
		}
		all = append(all, ds...)
	}
	slices.SortStableFunc(all, func(a, b Definition) int {
		return cmp.Or(cmp.Compare(rank(a.Source), rank(b.Source)), strings.Compare(a.Source, b.Source))
	})
	claimed := map[string]string{}
	matchers := make([]*regexp.Regexp, len(all))
	for i := range all {
		d := &all[i]
		if other, ok := claimed[d.Text]; ok {
			return fmt.Errorf("integration: sentence %q is declared by both %q and %q", d.Text, other, d.Source)
		}
		claimed[d.Text] = d.Source
		d.Unsupported = d.Requires.unmetBy(cfg)
		matchers[i] = regexp.MustCompile(d.Declaration.Regexp)
	}
	c.definitions, c.matchers = all, matchers
	return nil
}

// rank orders Sauron's sentences before the plugins'.
func rank(source string) int {
	if source == sourceCore {
		return 0
	}
	return 1
}

func (c *catalog) Definitions() []Definition {
	return slices.Clone(c.definitions)
}

func (c *catalog) Check(text string) error {
	for i, d := range c.definitions {
		m := c.matchers[i].FindStringSubmatch(text)
		if m == nil {
			continue
		}
		if d.Unsupported != nil {
			return d.Unsupported
		}
		return d.Declaration.Check(m[1:])
	}
	return nil
}

func (c *catalog) Bind(sc StepRegistry, b *runtime.Binder, s Scope) error {
	var errs []error
	for _, d := range c.definitions {
		inv := d.Bind
		if err := d.Requires.unmetByEngine(s.Driver); err != nil {
			inv = fails(err)
		}
		stepFunc, err := b.StepFunc(d.Declaration, inv(s))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sc.Step(d.Declaration.Regexp, stepFunc)
	}
	return errors.Join(errs...)
}

// fails binds a sentence to err.
func fails(err error) func(Scope) runtime.Invoker {
	return func(Scope) runtime.Invoker {
		return runtime.InvokerFunc(func(context.Context, []any) error { return err })
	}
}

// Definition is a sentence a scenario may use, Sauron's or a plugin's, compiled against
// the run's runtime.Types.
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
	// Requires is what the engine must be to carry the sentence out.
	Requires Requirement
	// Unsupported is why the configured engine cannot carry the sentence out; nil when
	// it can.
	Unsupported error
	// Bind is the Invoker a scenario's step calls, given the scenario.
	Bind func(Scope) runtime.Invoker
}

// Column is a column of a sentence's table, with the placeholder type its cells take.
type Column struct {
	Name     string
	Required bool
	Type     string
}

// Source discovers sentences: Sauron's own, or the launched plugins'.
type Source interface {
	// Definitions are the source's sentences in declaration order, each declared
	// against types.
	Definitions(ctx context.Context, types runtime.Types) ([]Definition, error)
}

// Scope is what one scenario's sentences are bound to.
type Scope struct {
	Driver builtin.Driver
	Tools  builtin.Toolkit
	Shared *runtime.State
}

// ErrNotGitEngine fails a sentence only the repository's own CI carries out, when the
// engine is another one.
var ErrNotGitEngine = errors.New("integration: the sentence needs the repository's CI as the engine: `$ref: repository`")

// Requirement is what the engine must be to carry out a sentence; the zero value asks
// nothing.
type Requirement int

const (
	// GitEngine is the repository's own CI, the engine Git events start.
	GitEngine Requirement = iota + 1
)

// unmetBy is why an engine of cfg does not meet r; nil when it does. With no engine
// selected, the repository's own CI is the engine.
func (r Requirement) unmetBy(cfg config.Configuration) error {
	if r == GitEngine {
		if e, ok := cfg.Engine(); ok && !e.IsRepository() {
			return ErrNotGitEngine
		}
	}
	return nil
}

// unmetByEngine is why e does not meet r; nil when it does.
func (r Requirement) unmetByEngine(e service.Engine) error {
	if _, ok := e.(service.GitEngine); r == GitEngine && !ok {
		return ErrNotGitEngine
	}
	return nil
}

// StepRegistry is what a scenario's steps are bound to: godog's ScenarioContext.
type StepRegistry interface {
	Step(expr, stepFunc any)
}
