package config

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

const (
	TypeString  = "string"
	TypeInteger = "integer"
	TypeNumber  = "number"
	TypeBoolean = "boolean"
)

type Type struct {
	Type             string         `mapstructure:"type"`
	Enum             []any          `mapstructure:"enum"`
	Pattern          string         `mapstructure:"pattern"`
	Minimum          *float64       `mapstructure:"minimum"`
	Maximum          *float64       `mapstructure:"maximum"`
	ExclusiveMinimum *float64       `mapstructure:"exclusiveMinimum"`
	ExclusiveMaximum *float64       `mapstructure:"exclusiveMaximum"`
	MinLength        *int           `mapstructure:"minLength"`
	MaxLength        *int           `mapstructure:"maxLength"`
	Format           string         `mapstructure:"format"`
	Description      string         `mapstructure:"description"`
	Examples         []any          `mapstructure:"examples"`
	Unknown          map[string]any `mapstructure:",remain"`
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
	return t.Validate()
}

// Checks the definition itself, whatever names it: its type, its keywords and the values it lists.
func (t Type) Validate() error {
	switch t.Type {
	case TypeString, TypeInteger, TypeNumber, TypeBoolean:
	case "":
		return errors.New("type is required: string, integer, number or boolean")
	default:
		return fmt.Errorf("type %q is not string, integer, number or boolean", t.Type)
	}
	re, err := t.compilePattern()
	if err := errors.Join(t.validateKeywords(), t.validateBounds(), err); err != nil {
		return err
	}
	return errors.Join(t.validateEnum(re), t.validateExamples(re))
}

func (t Type) compilePattern() (*regexp.Regexp, error) {
	if t.Pattern == "" {
		return nil, nil
	}
	re, err := regexp.Compile(t.Pattern)
	if err != nil {
		return nil, fmt.Errorf("pattern %q: %w", t.Pattern, err)
	}
	return re, nil
}

func (t Type) validateKeywords() error {
	var errs []error
	if unknown := slices.Sorted(maps.Keys(t.Unknown)); len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("unknown keywords %s", strings.Join(unknown, ", ")))
	}
	if t.Type != TypeString {
		errs = append(errs, t.inapplicable("a string", map[string]bool{
			"maxLength": t.MaxLength != nil, "minLength": t.MinLength != nil, "pattern": t.Pattern != "",
		}))
	}
	if t.Type != TypeInteger && t.Type != TypeNumber {
		errs = append(errs, t.inapplicable("an integer or a number", map[string]bool{
			"exclusiveMaximum": t.ExclusiveMaximum != nil, "exclusiveMinimum": t.ExclusiveMinimum != nil,
			"maximum": t.Maximum != nil, "minimum": t.Minimum != nil,
		}))
	}
	return errors.Join(errs...)
}

func (t Type) inapplicable(what string, set map[string]bool) error {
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

type bound struct {
	name      string
	value     float64
	exclusive bool
}

func (b bound) lowestInteger() float64 {
	n := math.Ceil(b.value)
	if b.exclusive && n == b.value {
		n++
	}
	return n
}

func (b bound) highestInteger() float64 {
	n := math.Floor(b.value)
	if b.exclusive && n == b.value {
		n--
	}
	return n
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

func (t Type) validateRange() error {
	lower := t.tighter(t.Minimum, t.ExclusiveMinimum, "minimum", "exclusiveMinimum", func(a, b float64) bool { return a > b })
	upper := t.tighter(t.Maximum, t.ExclusiveMaximum, "maximum", "exclusiveMaximum", func(a, b float64) bool { return a < b })
	if lower == nil || upper == nil {
		return nil
	}
	empty := lower.value > upper.value || (lower.value == upper.value && (lower.exclusive || upper.exclusive))
	if t.Type == TypeInteger {
		empty = lower.lowestInteger() > upper.highestInteger()
	}
	if empty {
		return fmt.Errorf("%s %s and %s %s leave no value", lower.name, ValueText(lower.value), upper.name, ValueText(upper.value))
	}
	return nil
}

// The bound of inclusive and exclusive, either nil, that restricts more: the
// one beyond the other, or the exclusive one when they are equal.
func (t Type) tighter(inclusive, exclusive *float64, inclusiveName, exclusiveName string, beyond func(a, b float64) bool) *bound {
	switch {
	case inclusive == nil && exclusive == nil:
		return nil
	case exclusive == nil || (inclusive != nil && beyond(*inclusive, *exclusive)):
		return &bound{name: inclusiveName, value: *inclusive}
	default:
		return &bound{name: exclusiveName, value: *exclusive, exclusive: true}
	}
}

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
			return fmt.Errorf("enum: %s: %w", ValueText(v), err)
		}
	}
	return nil
}

func (t Type) validateExamples(re *regexp.Regexp) error {
	for _, v := range t.Examples {
		if err := t.check(v, re); err != nil {
			return fmt.Errorf("examples: %s: %w", ValueText(v), err)
		}
	}
	return nil
}

// Compiles the pattern once, so the check can run for every value.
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
		return err == nil && t.equalNormalized(en, n)
	}) {
		return fmt.Errorf("not one of %s", t.enumText())
	}
	return t.checkConstraints(n, re)
}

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

func (t Type) equalNormalized(a, b any) bool {
	if x, ok := a.(*big.Float); ok {
		y, ok := b.(*big.Float)
		return ok && x.Cmp(y) == 0
	}
	return a == b
}

// Returns a string, a bool, or an exact *big.Float for a number or an integer, so a value beyond 2^53 compares
// exactly with the enum and with a bound; the bounds themselves are float64, so one beyond 2^53 is rounded.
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
		values[i] = ValueText(e)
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
		return fmt.Errorf("less than %s", ValueText(*t.Minimum))
	case t.Maximum != nil && cmp(t.Maximum) > 0:
		return fmt.Errorf("greater than %s", ValueText(*t.Maximum))
	case t.ExclusiveMinimum != nil && cmp(t.ExclusiveMinimum) <= 0:
		return fmt.Errorf("not greater than %s", ValueText(*t.ExclusiveMinimum))
	case t.ExclusiveMaximum != nil && cmp(t.ExclusiveMaximum) >= 0:
		return fmt.Errorf("not less than %s", ValueText(*t.ExclusiveMaximum))
	default:
		return nil
	}
}

// Writes a value as text, a number in plain decimal, never in exponent form, so 1000000 read from JSON is 1000000.
func ValueText(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}
