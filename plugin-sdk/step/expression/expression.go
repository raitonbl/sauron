// Package expression reads how a sentence is written: words and typed placeholders such
// as `job {string} should take at most {duration}`.
//
// Parse splits a declaration into its Words and its Parameters, each of a parameter type
// that delivers one Go type (Names, GoType), or a custom placeholder (Custom) that
// Hecate's configuration defines. A block placeholder, {docstring} or {table}, is no
// parameter: it ends the declaration, stands for the step's closing colon, and the
// step's block is the last value. Accepts checks a function's parameters against a
// declaration. Hecate turns a step's text into the values; a plugin declares its
// sentences with Parse or MustParse.
package expression

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// ErrExpression is returned for a declaration Parse cannot read.
var ErrExpression = errors.New("expression: invalid declaration")

// Block is the block a step carries under it.
type Block int

const (
	NoBlock Block = iota
	TableBlock
	DocStringBlock
)

// Expression is a parsed sentence declaration.
type Expression struct {
	Text string
	// Words are the literal texts around the parameters: Words[i] comes before
	// Parameters[i], and the last one follows the last parameter, up to the block when
	// there is one. There is always one more than there are parameters.
	Words      []string
	Parameters []Parameter
	Block      Block
}

var placeholder = regexp.MustCompile(`\{([^{}]*)\}`)

var blocks = map[string]Block{"table": TableBlock, "docstring": DocStringBlock}

// Parse reads declaration.
func Parse(declaration string) (Expression, error) {
	if !balanced(declaration) {
		return Expression{}, fmt.Errorf("%w: %q: a brace outside a placeholder", ErrExpression, declaration)
	}
	e := Expression{Text: declaration}
	last := 0
	for _, loc := range placeholder.FindAllStringSubmatchIndex(declaration, -1) {
		words, name := declaration[last:loc[0]], declaration[loc[2]:loc[3]]
		last = loc[1]
		if block, ok := blocks[name]; ok {
			if last != len(declaration) {
				return Expression{}, fmt.Errorf("%w: %q: {%s} must end the declaration", ErrExpression, declaration, name)
			}
			e.Block = block
			e.Words = append(e.Words, words)
			return e, nil
		}
		p, err := parameterOf(name)
		if err != nil {
			return Expression{}, fmt.Errorf("%w: %q: %w", ErrExpression, declaration, err)
		}
		e.Words = append(e.Words, words)
		e.Parameters = append(e.Parameters, p)
	}
	e.Words = append(e.Words, declaration[last:])
	return e, nil
}

// MustParse is Parse for declarations known to be valid.
func MustParse(declaration string) Expression {
	e, err := Parse(declaration)
	if err != nil {
		panic(err)
	}
	return e
}

// balanced reports whether every brace of s belongs to a placeholder.
func balanced(s string) bool {
	return !strings.ContainsAny(placeholder.ReplaceAllString(s, ""), "{}")
}

// Accepts reports whether params, in order, can take the declaration's values: one per
// parameter, then the block when there is one. A custom placeholder's parameter must
// take the value of {string}, {int}, {float} or {bool}: which one, only Hecate knows.
func (e Expression) Accepts(params []reflect.Type) error {
	want := len(e.Parameters)
	if e.Block != NoBlock {
		want++
	}
	if len(params) != want {
		return fmt.Errorf("expression: %q has %d values, the function takes %d", e.Text, want, len(params))
	}
	for i, p := range e.Parameters {
		if !p.accepts(params[i]) {
			return fmt.Errorf("expression: %q: {%s} cannot be a %v", e.Text, p.Name, params[i])
		}
	}
	if e.Block != NoBlock {
		if p := params[len(params)-1]; !e.acceptsBlock(p) {
			return fmt.Errorf("expression: %q: its block cannot be a %v", e.Text, p)
		}
	}
	return nil
}

func (e Expression) acceptsBlock(p reflect.Type) bool {
	if e.Block == TableBlock {
		return step.Assignable(typeOfTable, p)
	}
	return step.Assignable(typeOfDocString, p)
}
