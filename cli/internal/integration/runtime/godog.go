package runtime

import (
	"context"
	"reflect"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

var (
	typeOfContext        = reflect.TypeFor[context.Context]()
	typeOfError          = reflect.TypeFor[error]()
	typeOfString         = reflect.TypeFor[string]()
	typeOfGodogTable     = reflect.TypeFor[*godog.Table]()
	typeOfGodogDocString = reflect.TypeFor[*godog.DocString]()
)

// stepType is the type of the step functions godog is given for d: the context, one
// string per placeholder, then the block, returning (context.Context, error). godog
// converts nothing for it.
func stepType(d Declaration) reflect.Type {
	in := []reflect.Type{typeOfContext}
	for range d.Parameters {
		in = append(in, typeOfString)
	}
	switch d.Block {
	case expression.TableBlock:
		in = append(in, typeOfGodogTable)
	case expression.DocStringBlock:
		in = append(in, typeOfGodogDocString)
	}
	return reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
}

// values converts what godog passed to a step function of stepType, after the context:
// each placeholder's value, then the block as a step.Table or a step.DocString,
// filled with resolve when it is not nil.
func values(ctx context.Context, d Declaration, args []reflect.Value, resolve Resolver) ([]any, error) {
	captures := make([]string, len(d.Parameters))
	for i := range d.Parameters {
		captures[i] = args[i].String()
	}
	var block any
	switch d.Block {
	case expression.TableBlock:
		block = tableOf(args[len(d.Parameters)].Interface().(*godog.Table))
	case expression.DocStringBlock:
		block = docStringOf(args[len(d.Parameters)].Interface().(*godog.DocString))
	}
	return d.Values(ctx, captures, block, resolve)
}

// tableOf is t as a step.Table, its first row as the header.
func tableOf(t *godog.Table) step.Table {
	var out step.Table
	if t == nil {
		return out
	}
	for i, row := range t.Rows {
		cells := make([]string, len(row.Cells))
		for j, c := range row.Cells {
			cells[j] = c.Value
		}
		if i == 0 {
			out.Header = cells
			continue
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// docStringOf is d as a step.DocString.
func docStringOf(d *godog.DocString) step.DocString {
	if d == nil {
		return step.DocString{}
	}
	return step.DocString{Content: d.Content, MediaType: d.MediaType}
}
