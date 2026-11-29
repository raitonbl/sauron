package runtime

import (
	"context"
	"reflect"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

var (
	typeOfContext        = reflect.TypeFor[context.Context]()
	typeOfError          = reflect.TypeFor[error]()
	typeOfString         = reflect.TypeFor[string]()
	typeOfGodogTable     = reflect.TypeFor[*godog.Table]()
	typeOfGodogDocString = reflect.TypeFor[*godog.DocString]()
)

func (b *Binder) values(ctx context.Context, d Declaration, args []reflect.Value, resolve Resolver) ([]any, error) {
	captures := make([]string, len(d.Parameters))
	for i := range d.Parameters {
		captures[i] = args[i].String()
	}
	var block any
	switch d.Block {
	case expression.TableBlock:
		block = b.tableOf(args[len(d.Parameters)].Interface().(*godog.Table))
	case expression.DocStringBlock:
		block = b.docStringOf(args[len(d.Parameters)].Interface().(*godog.DocString))
	}
	return d.values(ctx, captures, block, resolve)
}

// The first row is the header.
func (b *Binder) tableOf(t *godog.Table) step.Table {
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

func (b *Binder) docStringOf(d *godog.DocString) step.DocString {
	if d == nil {
		return step.DocString{}
	}
	return step.DocString{Content: d.Content, MediaType: d.MediaType}
}
