package expression

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// Parameter is a scalar or list placeholder of a declaration.
type Parameter struct {
	// Name is the placeholder as written between its braces, such as "string" or
	// "enum:AUTO,MANUAL".
	Name string
	// Type is its parameter type, one of Names: "enum" for every {enum:…}.
	Type string
	// Choices are the words an enum takes, in order; nil for another type.
	Choices []string
}

// GoType is the type of the value the parameter delivers.
func (p Parameter) GoType() reflect.Type { return goTypes[p.Type] }

var (
	typeOfTable     = reflect.TypeFor[step.Table]()
	typeOfDocString = reflect.TypeFor[step.DocString]()
)

// enum is the parameter type of {enum:…}, whose choices follow the colon.
const enum = "enum"

// goTypes are the parameter types and the Go type each delivers.
var goTypes = map[string]reflect.Type{
	"string":    reflect.TypeFor[string](),
	"regexp":    reflect.TypeFor[*regexp.Regexp](),
	"glob":      reflect.TypeFor[step.Glob](),
	"url":       reflect.TypeFor[string](),
	"status":    reflect.TypeFor[string](),
	"int":       reflect.TypeFor[int64](),
	"float":     reflect.TypeFor[float64](),
	"bool":      reflect.TypeFor[bool](),
	"duration":  reflect.TypeFor[time.Duration](),
	"date":      reflect.TypeFor[step.Date](),
	"timestamp": reflect.TypeFor[time.Time](),
	"size":      reflect.TypeFor[step.Size](),
	"[]string":  reflect.TypeFor[[]string](),
	"[]int":     reflect.TypeFor[[]int64](),
	"[]float":   reflect.TypeFor[[]float64](),
	"[]bool":    reflect.TypeFor[[]bool](),
	enum:        reflect.TypeFor[string](),
}

// Names are the parameter types, sorted.
func Names() []string { return slices.Sorted(maps.Keys(goTypes)) }

// GoType is the type of the value a parameter of type name delivers; false for a name
// that is not a parameter type.
func GoType(name string) (reflect.Type, bool) {
	t, ok := goTypes[name]
	return t, ok
}

func parameterOf(name string) (Parameter, error) {
	if values, ok := strings.CutPrefix(name, enum+":"); ok {
		choices := strings.Split(values, ",")
		if slices.Contains(choices, "") {
			return Parameter{}, errors.New("{enum} has an empty value")
		}
		return Parameter{Name: name, Type: enum, Choices: choices}, nil
	}
	if _, ok := goTypes[name]; !ok || name == enum {
		return Parameter{}, fmt.Errorf("unknown placeholder {%s}", name)
	}
	return Parameter{Name: name, Type: name}, nil
}
