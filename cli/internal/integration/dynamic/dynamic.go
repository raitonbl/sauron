// Package dynamic fills the dynamic values of a sentence, Go templates such as
// {{ .Git.Commit.ShortSHA | upper }}, from a scenario's State. It is the
// notation.Resolver Hecate binds every sentence with.
package dynamic

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"
	"unicode/utf8"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
)

// ErrTemplate is returned for a dynamic value that is not one: logic, an unknown
// function, or a template that does not parse.
var ErrTemplate = errors.New("dynamic value")

// functions are the only functions a dynamic value may call. The value a pipeline
// passes on comes last, as text.
var functions = template.FuncMap{
	"trunc": func(n int, v any) string { return truncate(fmt.Sprint(v), n) },
	"lower": func(v any) string { return strings.ToLower(fmt.Sprint(v)) },
	"upper": func(v any) string { return strings.ToUpper(fmt.Sprint(v)) },
	"replace": func(old, replacement string, v any) string {
		return strings.ReplaceAll(fmt.Sprint(v), old, replacement)
	},
	"trimPrefix": func(prefix string, v any) string { return strings.TrimPrefix(fmt.Sprint(v), prefix) },
	"trimSuffix": func(suffix string, v any) string { return strings.TrimSuffix(fmt.Sprint(v), suffix) },
	"regexQuote": func(v any) string { return regexp.QuoteMeta(fmt.Sprint(v)) },
}

// allowed are the functions above and Go's own printf.
var allowed = map[string]bool{"printf": true}

func init() {
	for name := range functions {
		allowed[name] = true
	}
}

// parsed caches the templates of the texts filled so far, which every scenario shares.
var parsed sync.Map

// Resolver fills a text's dynamic values from s, as it stands when the step runs, and
// rc. A text without {{ is returned as it is.
func Resolver(s *state.State, rc state.RunContext) notation.Resolver {
	return func(_ context.Context, text string) (string, error) {
		if !strings.Contains(text, "{{") {
			return text, nil
		}
		t, err := templateOf(text)
		if err != nil {
			return "", err
		}
		data, err := s.Data(rc)
		if err != nil {
			return "", fmt.Errorf("%w %q: %w", ErrTemplate, text, err)
		}
		var b strings.Builder
		if err := t.Execute(&b, data); err != nil {
			return "", fmt.Errorf("%w %q: %w", ErrTemplate, text, cause(err))
		}
		return b.String(), nil
	}
}

func templateOf(text string) (*template.Template, error) {
	if t, ok := parsed.Load(text); ok {
		return t.(*template.Template), nil //nolint:forcetypeassert // only templates are stored
	}
	t, err := template.New("dynamic value").Option("missingkey=error").Funcs(functions).Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", ErrTemplate, text, err)
	}
	if len(t.Templates()) > 1 {
		return nil, fmt.Errorf("%w %q: define is not allowed", ErrTemplate, text)
	}
	if err := check(t.Root); err != nil {
		return nil, fmt.Errorf("%w %q: %w", ErrTemplate, text, err)
	}
	parsed.Store(text, t)
	return t, nil
}

// check refuses logic, variables and any function but the allowed ones, in n and
// everything under it.
func check(n parse.Node) error {
	if err := refused(n); err != nil {
		return err
	}
	for _, c := range children(n) {
		if err := check(c); err != nil {
			return err
		}
	}
	return nil
}

// refused is why n itself is not allowed, if it is not.
func refused(n parse.Node) error {
	switch n := n.(type) {
	case *parse.IfNode, *parse.RangeNode, *parse.WithNode, *parse.TemplateNode, *parse.BreakNode, *parse.ContinueNode:
		return fmt.Errorf("%s is not allowed: a dynamic value has no logic", keyword(n))
	case *parse.VariableNode:
		return errors.New("variables are not allowed")
	case *parse.PipeNode:
		if len(n.Decl) > 0 {
			return errors.New("variables are not allowed")
		}
	case *parse.IdentifierNode:
		if !allowed[n.Ident] {
			return fmt.Errorf("function %q is not allowed", n.Ident)
		}
	}
	return nil
}

func children(n parse.Node) []parse.Node {
	switch n := n.(type) {
	case *parse.ListNode:
		if n != nil {
			return n.Nodes
		}
	case *parse.ActionNode:
		return []parse.Node{n.Pipe}
	case *parse.PipeNode:
		out := make([]parse.Node, len(n.Cmds))
		for i, c := range n.Cmds {
			out[i] = c
		}
		return out
	case *parse.CommandNode:
		return n.Args
	}
	return nil
}

func keyword(n parse.Node) string {
	switch n.Type() { //nolint:exhaustive // only the refused nodes reach it
	case parse.NodeIf:
		return "if"
	case parse.NodeRange:
		return "range"
	case parse.NodeWith:
		return "with"
	case parse.NodeTemplate:
		return "template"
	case parse.NodeBreak:
		return "break"
	default:
		return "continue"
	}
}

var execAt = regexp.MustCompile(`at <(.*?)>: (.*)$`)

// cause is what failed in a template's execution and where, without the template's
// position: such as `.Workflow.ID: map has no entry for key "Workflow"`.
func cause(err error) error {
	if m := execAt.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("%s: %s", m[1], m[2])
	}
	return err
}

func truncate(s string, n int) string {
	if n < 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
