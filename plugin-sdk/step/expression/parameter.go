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

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// Parameter is a scalar or list placeholder of a declaration.
type Parameter struct {
	// Name is the placeholder as written between its braces, such as "string" or
	// "enum:AUTO,MANUAL".
	Name string
	// Type is its parameter type, one of Names: "enum" for every {enum:…}, and Custom
	// for a custom placeholder.
	Type string
	// Choices are the words an enum takes, in order; nil for another type.
	Choices []string
	// Quoted is set when the declaration writes the placeholder between quotes, as in
	// "{string}". Only a Quotable type may be quoted; for a custom placeholder, whose
	// type only Sauron knows, Sauron checks it.
	Quoted bool
}

// GoType is the type of the value the parameter delivers; nil for a custom placeholder,
// whose type only Sauron knows.
func (p Parameter) GoType() reflect.Type { return goTypes[p.Type] }

// Custom is the parameter type of a custom placeholder, such as {environment}: a
// lowercase identifier that is no built-in placeholder. Sauron's configuration defines
// it, which the plugin cannot see, so Sauron resolves it when it reads the sentence.
const Custom = "custom"

// customBases are the Go types a custom placeholder's value may be: those of {string},
// {int}, {float} and {bool}.
var customBases = []reflect.Type{
	reflect.TypeFor[string](), reflect.TypeFor[int64](), reflect.TypeFor[float64](), reflect.TypeFor[bool](),
}

var lowercaseIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// CheckCustomName tells why name cannot name a custom placeholder: it must be a lowercase
// identifier and no built-in placeholder or block.
func CheckCustomName(name string) error {
	_, parameter := goTypes[name]
	_, block := blocks[name]
	switch {
	case !lowercaseIdentifier.MatchString(name):
		return fmt.Errorf("%q is not a lowercase identifier", name)
	case parameter || block:
		return fmt.Errorf("{%s} is a built-in placeholder", name)
	default:
		return nil
	}
}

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

// quotable are the text types, the only ones a declaration may quote.
var quotable = []string{"string", "url", "glob", "regexp", "[]string"}

// Quotable reports whether a parameter of type name may be quoted.
func Quotable(name string) bool { return slices.Contains(quotable, name) }

// Names are the parameter types, sorted.
func Names() []string { return slices.Sorted(maps.Keys(goTypes)) }

// GoType is the type of the value a parameter of type name delivers; false for a name
// that is not a parameter type.
func GoType(name string) (reflect.Type, bool) {
	t, ok := goTypes[name]
	return t, ok
}

// accepts reports whether a parameter of type to can take p's value.
func (p Parameter) accepts(to reflect.Type) bool {
	if p.Type != Custom {
		return step.Assignable(p.GoType(), to)
	}
	return slices.ContainsFunc(customBases, func(base reflect.Type) bool { return step.Assignable(base, to) })
}

func parameterOf(name string) (Parameter, error) {
	if values, ok := strings.CutPrefix(name, enum+":"); ok {
		choices := strings.Split(values, ",")
		if slices.Contains(choices, "") {
			return Parameter{}, errors.New("{enum} has an empty value")
		}
		return Parameter{Name: name, Type: enum, Choices: choices}, nil
	}
	if CheckCustomName(name) == nil {
		return Parameter{Name: name, Type: Custom}, nil
	}
	if _, ok := goTypes[name]; !ok || name == enum {
		return Parameter{}, fmt.Errorf("unknown placeholder {%s}", name)
	}
	return Parameter{Name: name, Type: name}, nil
}
