package runtime

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

var errTemplate = errors.New("runtime: dynamic value")

// The value a pipeline passes on comes last, as text.
var allowedFunctions = template.FuncMap{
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

var allowedFunctionNames = map[string]bool{"printf": true}

func init() {
	for name := range allowedFunctions {
		allowedFunctionNames[name] = true
	}
}

// Shared by every scenario.
var templateCache sync.Map

func NewResolver(s DynamicValueSource, rc RunContext) Resolver {
	return func(_ context.Context, text string) (string, error) {
		if !strings.Contains(text, "{{") {
			return text, nil
		}
		t, err := templateOf(text)
		if err != nil {
			return "", err
		}
		data, err := templateData(s, rc)
		if err != nil {
			return "", fmt.Errorf("%w %q: %w", errTemplate, text, err)
		}
		var b strings.Builder
		if err := t.Execute(&b, data); err != nil {
			return "", fmt.Errorf("%w %q: %w", errTemplate, text, withoutTemplatePosition(err))
		}
		return b.String(), nil
	}
}

// The namespaces known when a project is read, before any run.
var presetNamespaces = []string{"Configuration", "Config", "HTTP", "Date"}

// Fills a preset's value when its project is read, from cfg's public configuration, its http.servers' URLs and today's
// date only (cfg's pinned date, else the clock's, read once); a field only a run knows is refused, naming it.
func NewPresetResolver(cfg config.Configuration) Resolver {
	resolve := NewResolver(NewState(), NewRunContext(cfg))
	return func(ctx context.Context, text string) (string, error) {
		if !strings.Contains(text, "{{") {
			return text, nil
		}
		t, err := templateOf(text)
		if err != nil {
			return "", err
		}
		if field := runTimeField(t.Root); field != "" {
			return "", fmt.Errorf("%w %q: %s is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date", errTemplate, text, field)
		}
		return resolve(ctx, text)
	}
}

// The first field of n that names no preset namespace, "." for the whole data; "" when there is none.
func runTimeField(n parse.Node) string {
	switch n := n.(type) {
	case *parse.DotNode:
		return "."
	case *parse.FieldNode:
		if !slices.Contains(presetNamespaces, n.Ident[0]) {
			return "." + strings.Join(n.Ident, ".")
		}
	}
	for _, c := range children(n) {
		if field := runTimeField(c); field != "" {
			return field
		}
	}
	return ""
}

func templateOf(text string) (*template.Template, error) {
	if t, ok := templateCache.Load(text); ok {
		return t.(*template.Template), nil //nolint:forcetypeassert // only templates are stored
	}
	t, err := template.New("dynamic value").Option("missingkey=error").Funcs(allowedFunctions).Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", errTemplate, text, err)
	}
	if len(t.Templates()) > 1 {
		return nil, fmt.Errorf("%w %q: define is not allowed", errTemplate, text)
	}
	if err := checkTemplateNode(t.Root); err != nil {
		return nil, fmt.Errorf("%w %q: %w", errTemplate, text, err)
	}
	templateCache.Store(text, t)
	return t, nil
}

// The names text refers to as .Parameters.<name>, each once, in the order they first appear; nil when it has no
// dynamic value. It refuses what the resolver refuses.
func ParameterNames(text string) ([]string, error) {
	if !strings.Contains(text, "{{") {
		return nil, nil
	}
	t, err := templateOf(text)
	if err != nil {
		return nil, err
	}
	var names []string
	var walk func(n parse.Node)
	walk = func(n parse.Node) {
		if f, ok := n.(*parse.FieldNode); ok && len(f.Ident) > 1 && f.Ident[0] == "Parameters" && !slices.Contains(names, f.Ident[1]) {
			names = append(names, f.Ident[1])
		}
		for _, c := range children(n) {
			walk(c)
		}
	}
	walk(t.Root)
	return names, nil
}

func checkTemplateNode(n parse.Node) error {
	if err := refusalOf(n); err != nil {
		return err
	}
	for _, c := range children(n) {
		if err := checkTemplateNode(c); err != nil {
			return err
		}
	}
	return nil
}

func refusalOf(n parse.Node) error {
	switch n := n.(type) {
	case *parse.IfNode, *parse.RangeNode, *parse.WithNode, *parse.TemplateNode, *parse.BreakNode, *parse.ContinueNode:
		return fmt.Errorf("%s is not allowed: a dynamic value has no logic", keywordOf(n))
	case *parse.VariableNode:
		return errors.New("variables are not allowed")
	case *parse.PipeNode:
		if len(n.Decl) > 0 {
			return errors.New("variables are not allowed")
		}
	case *parse.IdentifierNode:
		if !allowedFunctionNames[n.Ident] {
			return fmt.Errorf("function %q is not allowed", n.Ident)
		}
	case *parse.ChainNode:
		return errors.New("a chain is not allowed: name the field directly")
	case *parse.FieldNode:
		if len(n.Ident) == 1 && n.Ident[0] == "Parameters" {
			return errors.New("name a parameter: .Parameters.<name>")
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

func keywordOf(n parse.Node) string {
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

var executionErrorAt = regexp.MustCompile(`at <(.*?)>: (.*)$`)

// Such as `.Workflow.ID: map has no entry for key "Workflow"`.
func withoutTemplatePosition(err error) error {
	if m := executionErrorAt.FindStringSubmatch(err.Error()); m != nil {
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
