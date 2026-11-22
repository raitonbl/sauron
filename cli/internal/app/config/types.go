package config

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// The JSON Schema types a custom type may have.
const (
	TypeString  = "string"
	TypeInteger = "integer"
	TypeNumber  = "number"
	TypeBoolean = "boolean"
)

// Type is a custom placeholder type, spec.types.<name>: a JSON Schema of one simple
// type, which a plugin's sentence names as {<name>}. Its value is written as the
// built-in placeholder of its type, and its Checker checks it before the step runs.
type Type struct {
	Type             string   `mapstructure:"type"`
	Enum             []any    `mapstructure:"enum"`
	Pattern          string   `mapstructure:"pattern"`
	Minimum          *float64 `mapstructure:"minimum"`
	Maximum          *float64 `mapstructure:"maximum"`
	ExclusiveMinimum *float64 `mapstructure:"exclusiveMinimum"`
	ExclusiveMaximum *float64 `mapstructure:"exclusiveMaximum"`
	MinLength        *int     `mapstructure:"minLength"`
	MaxLength        *int     `mapstructure:"maxLength"`
	// Format and Description annotate the type; Format is not checked.
	Format      string `mapstructure:"format"`
	Description string `mapstructure:"description"`
	Examples    []any  `mapstructure:"examples"`
	// Unknown holds the keywords a custom type does not have, which validation rejects.
	Unknown map[string]any `mapstructure:",remain"`
}

func (c Configuration) validateTypes() error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(c.Types)) {
		if err := c.Types[name].validate(name); err != nil {
			errs = append(errs, fmt.Errorf("type %q: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

func (t Type) validate(name string) error {
	if err := expression.CheckCustomName(name); err != nil {
		return err
	}
	switch t.Type {
	case TypeString, TypeInteger, TypeNumber, TypeBoolean:
	case "":
		return errors.New("type is required: string, integer, number or boolean")
	default:
		return fmt.Errorf("type %q is not string, integer, number or boolean", t.Type)
	}
	re, err := t.compile()
	if err := errors.Join(t.validateKeywords(), t.validateBounds(), err); err != nil {
		return err
	}
	return errors.Join(t.validateEnum(re), t.validateExamples(re))
}

func (t Type) compile() (*regexp.Regexp, error) {
	if t.Pattern == "" {
		return nil, nil
	}
	re, err := regexp.Compile(t.Pattern)
	if err != nil {
		return nil, fmt.Errorf("pattern %q: %w", t.Pattern, err)
	}
	return re, nil
}

// validateKeywords rejects the keywords no custom type has, and those its type has not.
func (t Type) validateKeywords() error {
	var errs []error
	if unknown := slices.Sorted(maps.Keys(t.Unknown)); len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("unknown keywords %s", strings.Join(unknown, ", ")))
	}
	if t.Type != TypeString {
		errs = append(errs, inapplicable("a string", map[string]bool{
			"maxLength": t.MaxLength != nil, "minLength": t.MinLength != nil, "pattern": t.Pattern != "",
		}))
	}
	if t.Type != TypeInteger && t.Type != TypeNumber {
		errs = append(errs, inapplicable("an integer or a number", map[string]bool{
			"exclusiveMaximum": t.ExclusiveMaximum != nil, "exclusiveMinimum": t.ExclusiveMinimum != nil,
			"maximum": t.Maximum != nil, "minimum": t.Minimum != nil,
		}))
	}
	return errors.Join(errs...)
}

// inapplicable reports the keywords set, which apply only to what.
func inapplicable(what string, set map[string]bool) error {
	var keywords []string
	for _, k := range slices.Sorted(maps.Keys(set)) {
		if set[k] {
			keywords = append(keywords, k)
		}
	}
	switch len(keywords) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("%s applies only to %s", keywords[0], what)
	default:
		return fmt.Errorf("%s apply only to %s", strings.Join(keywords, ", "), what)
	}
}

// validateBounds rejects lengths and bounds that leave no value, and bounds that are not
// finite numbers.
func (t Type) validateBounds() error {
	var errs []error
	for _, l := range []struct {
		name  string
		value *int
	}{{"minLength", t.MinLength}, {"maxLength", t.MaxLength}} {
		if l.value != nil && *l.value < 0 {
			errs = append(errs, fmt.Errorf("%s %d is negative", l.name, *l.value))
		}
	}
	if t.MinLength != nil && t.MaxLength != nil && *t.MinLength > *t.MaxLength {
		errs = append(errs, fmt.Errorf("minLength %d is greater than maxLength %d", *t.MinLength, *t.MaxLength))
	}
	finite := true
	for _, b := range t.bounds() {
		if math.IsNaN(b.value) || math.IsInf(b.value, 0) {
			errs = append(errs, fmt.Errorf("%s %v is not a finite number", b.name, b.value))
			finite = false
		}
	}
	if finite {
		errs = append(errs, t.validateRange())
	}
	return errors.Join(errs...)
}

// bound is a numeric keyword that is set.
type bound struct {
	name      string
	value     float64
	exclusive bool
}

func (t Type) bounds() []bound {
	var out []bound
	for _, b := range []struct {
		name      string
		value     *float64
		exclusive bool
	}{
		{"minimum", t.Minimum, false}, {"exclusiveMinimum", t.ExclusiveMinimum, true},
		{"maximum", t.Maximum, false}, {"exclusiveMaximum", t.ExclusiveMaximum, true},
	} {
		if b.value != nil {
			out = append(out, bound{name: b.name, value: *b.value, exclusive: b.exclusive})
		}
	}
	return out
}

// validateRange rejects bounds between which no value of the type lies.
func (t Type) validateRange() error {
	lower := tighter(t.Minimum, t.ExclusiveMinimum, "minimum", "exclusiveMinimum", func(a, b float64) bool { return a > b })
	upper := tighter(t.Maximum, t.ExclusiveMaximum, "maximum", "exclusiveMaximum", func(a, b float64) bool { return a < b })
	if lower == nil || upper == nil {
		return nil
	}
	empty := lower.value > upper.value || (lower.value == upper.value && (lower.exclusive || upper.exclusive))
	if t.Type == TypeInteger {
		empty = lowestInteger(*lower) > highestInteger(*upper)
	}
	if empty {
		return fmt.Errorf("%s %v and %s %v leave no value", lower.name, lower.value, upper.name, upper.value)
	}
	return nil
}

// tighter is the bound of inclusive and exclusive, either nil, that restricts more: the
// one beyond the other, or the exclusive one when they are equal.
func tighter(inclusive, exclusive *float64, inclusiveName, exclusiveName string, beyond func(a, b float64) bool) *bound {
	switch {
	case inclusive == nil && exclusive == nil:
		return nil
	case exclusive == nil || (inclusive != nil && beyond(*inclusive, *exclusive)):
		return &bound{name: inclusiveName, value: *inclusive}
	default:
		return &bound{name: exclusiveName, value: *exclusive, exclusive: true}
	}
}

func lowestInteger(b bound) float64 {
	n := math.Ceil(b.value)
	if b.exclusive && n == b.value {
		n++
	}
	return n
}

func highestInteger(b bound) float64 {
	n := math.Floor(b.value)
	if b.exclusive && n == b.value {
		n--
	}
	return n
}

// validateEnum rejects an enum value of another type or one the type's constraints refuse.
func (t Type) validateEnum(re *regexp.Regexp) error {
	if t.Enum != nil && len(t.Enum) == 0 {
		return errors.New("enum is empty: it leaves no value")
	}
	for _, v := range t.Enum {
		if v == "" {
			return errors.New("enum: an empty value")
		}
		n, err := t.normalize(v)
		if err == nil {
			err = t.checkConstraints(n, re)
		}
		if err != nil {
			return fmt.Errorf("enum: %v: %w", v, err)
		}
	}
	return nil
}

func (t Type) validateExamples(re *regexp.Regexp) error {
	for _, v := range t.Examples {
		if err := t.check(v, re); err != nil {
			return fmt.Errorf("examples: %v: %w", v, err)
		}
	}
	return nil
}

// Checker returns the check of a value of the type, a type validation accepts, with its
// pattern compiled once. The check tells why v is not a value of the type, if it is not:
// a string for a string, an int64, an int or a whole float64 for an integer, any of those
// or a float64 for a number, a bool for a boolean, within the type's enum and constraints.
func (t Type) Checker() func(any) error {
	var re *regexp.Regexp
	if t.Pattern != "" {
		re = regexp.MustCompile(t.Pattern)
	}
	return func(v any) error { return t.check(v, re) }
}

func (t Type) check(v any, re *regexp.Regexp) error {
	n, err := t.normalize(v)
	if err != nil {
		return err
	}
	if t.Enum != nil && !slices.ContainsFunc(t.Enum, func(e any) bool {
		en, err := t.normalize(e)
		return err == nil && equal(en, n)
	}) {
		return fmt.Errorf("not one of %s", t.enumText())
	}
	return t.checkConstraints(n, re)
}

// checkConstraints checks n, a value normalize returned, against the type's lengths,
// pattern and bounds.
func (t Type) checkConstraints(n any, re *regexp.Regexp) error {
	switch n := n.(type) {
	case string:
		return t.checkString(n, re)
	case *big.Float:
		return t.checkNumber(n)
	default:
		return nil
	}
}

// equal compares two values normalize returned.
func equal(a, b any) bool {
	if x, ok := a.(*big.Float); ok {
		y, ok := b.(*big.Float)
		return ok && x.Cmp(y) == 0
	}
	return a == b
}

// normalize is v as the type compares it: a string, a bool, or an exact *big.Float for a
// number or an integer, so a value beyond 2^53 compares exactly with the enum and with a
// bound; the bounds themselves are float64, so a bound beyond 2^53 is rounded.
func (t Type) normalize(v any) (any, error) {
	switch t.Type {
	case TypeString:
		if s, ok := v.(string); ok {
			return s, nil
		}
		return nil, errors.New("not a string")
	case TypeBoolean:
		if b, ok := v.(bool); ok {
			return b, nil
		}
		return nil, errors.New("not a boolean")
	}
	n := new(big.Float)
	switch v := v.(type) {
	case int:
		n.SetInt64(int64(v))
	case int64:
		n.SetInt64(v)
	case uint64:
		n.SetUint64(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("not a finite number")
		}
		if t.Type == TypeInteger && v != math.Trunc(v) {
			return nil, errors.New("not an integer")
		}
		n.SetFloat64(v)
	default:
		if t.Type == TypeInteger {
			return nil, errors.New("not an integer")
		}
		return nil, errors.New("not a number")
	}
	return n, nil
}

func (t Type) enumText() string {
	values := make([]string, len(t.Enum))
	for i, e := range t.Enum {
		values[i] = fmt.Sprint(e)
	}
	return strings.Join(values, ", ")
}

func (t Type) checkString(s string, re *regexp.Regexp) error {
	length := utf8.RuneCountInString(s)
	switch {
	case t.MinLength != nil && length < *t.MinLength:
		return fmt.Errorf("shorter than %d characters", *t.MinLength)
	case t.MaxLength != nil && length > *t.MaxLength:
		return fmt.Errorf("longer than %d characters", *t.MaxLength)
	case re != nil && !re.MatchString(s):
		return fmt.Errorf("does not match %s", t.Pattern)
	default:
		return nil
	}
}

func (t Type) checkNumber(n *big.Float) error {
	cmp := func(b *float64) int { return n.Cmp(big.NewFloat(*b)) }
	switch {
	case t.Minimum != nil && cmp(t.Minimum) < 0:
		return fmt.Errorf("less than %v", *t.Minimum)
	case t.Maximum != nil && cmp(t.Maximum) > 0:
		return fmt.Errorf("greater than %v", *t.Maximum)
	case t.ExclusiveMinimum != nil && cmp(t.ExclusiveMinimum) <= 0:
		return fmt.Errorf("not greater than %v", *t.ExclusiveMinimum)
	case t.ExclusiveMaximum != nil && cmp(t.ExclusiveMaximum) >= 0:
		return fmt.Errorf("not less than %v", *t.ExclusiveMaximum)
	default:
		return nil
	}
}
