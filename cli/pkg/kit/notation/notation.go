// Package notation reads a sentence declaration, words and typed placeholders such as
// `job {string} should take at most {duration}`, and binds it to godog.
//
// Parse gives the declaration's regular expression, one capture group per placeholder,
// and each placeholder's Type, which converts the captured text to its Go value. A
// block placeholder, {docstring} or {table}, captures nothing: it ends the declaration,
// stands for the step's closing colon, and godog passes the block as the last argument.
//
// godog converts a capture only to a string or a number, so the step function godog
// receives takes strings and the block, and Bind converts them for the function bound.
package notation

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// ErrDeclaration is returned for a declaration Parse cannot read.
var ErrDeclaration = errors.New("notation: invalid declaration")

// Block is the block a step carries under it.
type Block int

const (
	NoBlock Block = iota
	TableBlock
	DocStringBlock
)

// Declaration is a parsed sentence declaration.
type Declaration struct {
	Text string
	// Regexp is the anchored regular expression godog binds.
	Regexp string
	Types  []Type
	Block  Block
}

var placeholder = regexp.MustCompile(`\{([^{}]*)\}`)

// Parse reads declaration.
func Parse(declaration string) (Declaration, error) {
	if !balanced(declaration) {
		return Declaration{}, fmt.Errorf("%w: %q: a brace outside a placeholder", ErrDeclaration, declaration)
	}
	d := Declaration{Text: declaration}
	var b strings.Builder
	b.WriteString("^")
	last := 0
	for _, loc := range placeholder.FindAllStringSubmatchIndex(declaration, -1) {
		words, name := declaration[last:loc[0]], declaration[loc[2]:loc[3]]
		last = loc[1]
		if block, ok := blocks[name]; ok {
			if last != len(declaration) {
				return Declaration{}, fmt.Errorf("%w: %q: {%s} must end the declaration", ErrDeclaration, declaration, name)
			}
			d.Block = block
			b.WriteString(regexp.QuoteMeta(strings.TrimSuffix(words, " ") + ":"))
			continue
		}
		t, err := typeOf(name)
		if err != nil {
			return Declaration{}, fmt.Errorf("%w: %q: %w", ErrDeclaration, declaration, err)
		}
		d.Types = append(d.Types, t)
		b.WriteString(regexp.QuoteMeta(words))
		b.WriteString(t.pattern)
	}
	b.WriteString(regexp.QuoteMeta(declaration[last:]))
	b.WriteString("$")
	d.Regexp = b.String()
	return d, nil
}

// MustParse is Parse for declarations known to be valid, such as Hecate's own grammar.
func MustParse(declaration string) Declaration {
	d, err := Parse(declaration)
	if err != nil {
		panic(err)
	}
	return d
}

var blocks = map[string]Block{"table": TableBlock, "docstring": DocStringBlock}

// balanced reports whether every brace of s belongs to a placeholder.
func balanced(s string) bool {
	return !strings.ContainsAny(placeholder.ReplaceAllString(s, ""), "{}")
}

// Accepts reports whether params, in order, can take the declaration's values: one per
// placeholder, then the block when there is one.
func (d Declaration) Accepts(params []reflect.Type) error {
	want := len(d.Types)
	if d.Block != NoBlock {
		want++
	}
	if len(params) != want {
		return fmt.Errorf("notation: %q has %d values, the function takes %d", d.Text, want, len(params))
	}
	for i, t := range d.Types {
		if !assignable(t.goType, params[i]) {
			return fmt.Errorf("notation: %q: {%s} cannot be a %v", d.Text, t.Name, params[i])
		}
	}
	if d.Block != NoBlock {
		if p := params[len(params)-1]; !d.acceptsBlock(p) {
			return fmt.Errorf("notation: %q: its block cannot be a %v", d.Text, p)
		}
	}
	return nil
}

func (d Declaration) acceptsBlock(p reflect.Type) bool {
	if d.Block == TableBlock {
		return p == typeOfGodogTable || assignable(typeOfTable, p)
	}
	return p == typeOfGodogDocString || assignable(typeOfDocString, p)
}
