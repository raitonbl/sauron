package notation

import (
	"context"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"
)

var (
	typeOfContext        = reflect.TypeFor[context.Context]()
	typeOfError          = reflect.TypeFor[error]()
	typeOfGodogTable     = reflect.TypeFor[*godog.Table]()
	typeOfGodogDocString = reflect.TypeFor[*godog.DocString]()
	typeOfTable          = reflect.TypeFor[Table]()
	typeOfDocString      = reflect.TypeFor[DocString]()
)

// StepType is the type of the step functions godog is given for d: the context, one
// string per placeholder, then the block, returning (context.Context, error). godog
// converts nothing for it.
func (d Declaration) StepType() reflect.Type {
	in := []reflect.Type{typeOfContext}
	for range d.Types {
		in = append(in, typeOfString)
	}
	switch d.Block {
	case TableBlock:
		in = append(in, typeOfGodogTable)
	case DocStringBlock:
		in = append(in, typeOfGodogDocString)
	}
	return reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
}

// Values converts what godog passed to a step function of StepType, after the context:
// each placeholder's value, then the block as a Table or a DocString.
func (d Declaration) Values(args []reflect.Value) ([]any, error) {
	out := make([]any, 0, len(args))
	for i, t := range d.Types {
		v, err := t.Convert(args[i].String())
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	switch d.Block {
	case TableBlock:
		out = append(out, TableOf(args[len(d.Types)].Interface().(*godog.Table)))
	case DocStringBlock:
		out = append(out, DocStringOf(args[len(d.Types)].Interface().(*godog.DocString)))
	}
	return out, nil
}

// TableOf is t as a Table.
func TableOf(t *godog.Table) Table {
	var out Table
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

// DocStringOf is d as a DocString.
func DocStringOf(d *godog.DocString) DocString {
	if d == nil {
		return DocString{}
	}
	return DocString{Content: d.Content, MediaType: d.MediaType}
}

// Bind returns the regular expression of declaration and a step function for godog that
// converts each value and calls fn. fn takes a context, one parameter per value that
// Accepts allows, and returns an error or (context.Context, error). A block parameter
// may also be godog's own *godog.Table or *godog.DocString, which it receives as is.
func Bind(declaration string, fn any) (string, any, error) {
	d, err := Parse(declaration)
	if err != nil {
		return "", nil, err
	}
	f := reflect.ValueOf(fn)
	if err := d.check(f.Type()); err != nil {
		return "", nil, err
	}
	step := reflect.MakeFunc(d.StepType(), func(in []reflect.Value) []reflect.Value {
		ctx := in[0]
		args, err := d.args(f.Type(), in[1:])
		if err != nil {
			return []reflect.Value{ctx, errorValue(err)}
		}
		out := f.Call(append([]reflect.Value{ctx}, args...))
		if len(out) == 1 {
			return []reflect.Value{ctx, out[0]}
		}
		return out
	})
	return d.Regexp, step.Interface(), nil
}

// MustBind is Bind for declarations and functions known to match, such as Hecate's own
// grammar and methods.
func MustBind(declaration string, fn any) (string, any) {
	expr, step, err := Bind(declaration, fn)
	if err != nil {
		panic(err)
	}
	return expr, step
}

// Check reports whether a function of type fn can be bound to declaration.
func Check(declaration string, fn reflect.Type) error {
	d, err := Parse(declaration)
	if err != nil {
		return err
	}
	return d.check(fn)
}

func (d Declaration) check(fn reflect.Type) error {
	if fn.Kind() != reflect.Func || fn.NumIn() == 0 || fn.In(0) != typeOfContext {
		return fmt.Errorf("notation: %q: %v does not take a context first", d.Text, fn)
	}
	returnsError := fn.NumOut() == 1 && fn.Out(0) == typeOfError
	returnsContext := fn.NumOut() == 2 && fn.Out(0) == typeOfContext && fn.Out(1) == typeOfError
	if !returnsError && !returnsContext {
		return fmt.Errorf("notation: %q: %v returns neither error nor (context.Context, error)", d.Text, fn)
	}
	params := make([]reflect.Type, 0, fn.NumIn()-1)
	for i := 1; i < fn.NumIn(); i++ {
		params = append(params, fn.In(i))
	}
	return d.Accepts(params)
}

// args converts in, what godog passed after the context, to fn's parameters.
func (d Declaration) args(fn reflect.Type, in []reflect.Value) ([]reflect.Value, error) {
	values, err := d.Values(in)
	if err != nil {
		return nil, err
	}
	out := make([]reflect.Value, len(values))
	for i, v := range values {
		param := fn.In(i + 1)
		if param == typeOfGodogTable || param == typeOfGodogDocString {
			out[i] = in[i]
			continue
		}
		if out[i], err = Convert(v, param); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func errorValue(err error) reflect.Value {
	return reflect.ValueOf(&err).Elem()
}
