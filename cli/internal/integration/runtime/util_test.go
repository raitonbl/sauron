package runtime

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

var errBoom = errors.New("boom")

func builtinTypes(t *testing.T) ParameterTypes {
	t.Helper()
	types, err := NewParameterTypes(nil)
	require.NoError(t, err)
	return types
}

func declare(t *testing.T, text string, types ParameterTypes) Declaration {
	t.Helper()
	d, err := Declare(expression.MustParse(text), types)
	require.NoError(t, err)
	return d
}

func single(t *testing.T, placeholder string) Declaration {
	t.Helper()
	return declare(t, placeholder, builtinTypes(t))
}

type boundStep struct {
	regexp string
	step   any
	err    error
}

func bindStep(t *testing.T, b *Binder, declaration string, fn any) boundStep {
	t.Helper()
	d := declare(t, declaration, builtinTypes(t))
	step, err := b.StepFunc(d, Method(fn))
	return boundStep{regexp: d.Regexp, step: step, err: err}
}

func resolver(values map[string]string) Resolver {
	return func(_ context.Context, text string) (string, error) {
		for k, v := range values {
			text = strings.ReplaceAll(text, "{{ ."+k+" }}", v)
		}
		if strings.Contains(text, "{{") {
			return "", errors.New("no value")
		}
		return text, nil
	}
}

func callStep(t *testing.T, step any, args ...any) (context.Context, error) {
	t.Helper()
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for _, a := range args {
		in = append(in, reflect.ValueOf(a))
	}
	out := reflect.ValueOf(step).Call(in)
	ctx, _ := out[0].Interface().(context.Context)
	err, _ := out[1].Interface().(error)
	return ctx, err
}

func godogTable(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		cells := make([]*messages.PickleTableCell, len(r))
		for i, c := range r {
			cells[i] = &messages.PickleTableCell{Value: c}
		}
		t.Rows = append(t.Rows, &messages.PickleTableRow{Cells: cells})
	}
	return t
}
