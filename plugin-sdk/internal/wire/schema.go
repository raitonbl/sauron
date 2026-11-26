package wire

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/protocol/extensionpb"
)

// AttributeType's values are extensionpb.Attribute_Type's numbers, so the codec converts
// between them directly and CheckSchema refuses a number this version does not know.
type AttributeType int

const (
	TypeString AttributeType = iota + 1
	TypeNumber
	TypeBool
	TypeStringList
	TypeObject
)

func (t AttributeType) String() string {
	switch t {
	case TypeString:
		return "a string"
	case TypeNumber:
		return "a number"
	case TypeBool:
		return "a bool"
	case TypeStringList:
		return "a list of strings"
	case TypeObject:
		return "an object"
	default:
		return fmt.Sprintf("type %d", int(t))
	}
}

type Schema map[string]Attribute

type Attribute struct {
	Type        AttributeType
	Required    bool
	Sensitive   bool
	Description string
	Attributes  Schema
}

// attributeName is the only form viper keeps intact: it folds the keys of a settings
// map to lower case and splits them on dots.
var attributeName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func EncodeSchema(s Schema) map[string]*extensionpb.Attribute {
	if len(s) == 0 {
		return nil
	}
	out := make(map[string]*extensionpb.Attribute, len(s))
	for name, a := range s {
		out[name] = &extensionpb.Attribute{
			Type:        extensionpb.Attribute_Type(a.Type),
			Required:    a.Required,
			Sensitive:   a.Sensitive,
			Description: a.Description,
			Attributes:  EncodeSchema(a.Attributes),
		}
	}
	return out
}

// DecodeSchema refuses what CheckSchema refuses: the host does not trust a plugin
// written in another language to have checked its own schema.
func DecodeSchema(in map[string]*extensionpb.Attribute) (Schema, error) {
	s := decodeSchema(in)
	if err := CheckSchema(s); err != nil {
		return nil, err
	}
	return s, nil
}

func decodeSchema(in map[string]*extensionpb.Attribute) Schema {
	if len(in) == 0 {
		return nil
	}
	out := make(Schema, len(in))
	for name, a := range in {
		out[name] = Attribute{
			Type:        AttributeType(a.GetType()),
			Required:    a.GetRequired(),
			Sensitive:   a.GetSensitive(),
			Description: a.GetDescription(),
			Attributes:  decodeSchema(a.GetAttributes()),
		}
	}
	return out
}

// CheckSchema returns every fault of s: each attribute's, in the order of their dotted
// paths, then each environment variable that two settings would share, which Sauron
// refuses at every start.
func CheckSchema(s Schema) error {
	errs := checkSchema("", s)
	variables := map[string][]string{}
	for _, path := range leaves("", s) {
		variable := normalize(path)
		variables[variable] = append(variables[variable], path)
	}
	for _, variable := range slices.Sorted(maps.Keys(variables)) {
		if paths := variables[variable]; len(paths) > 1 {
			errs = append(errs, fmt.Errorf("schema: attributes %s read one variable, SAURON_PLUGIN_<NAME>_%s", quoteAll(paths), variable))
		}
	}
	return errors.Join(errs...)
}

func checkSchema(parent string, s Schema) []error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(s)) {
		path := join(parent, name)
		a := s[name]
		for _, reason := range checkAttribute(name, a) {
			errs = append(errs, fmt.Errorf("schema: attribute %q: %s", path, reason))
		}
		errs = append(errs, checkSchema(path, a.Attributes)...)
	}
	return errs
}

func checkAttribute(name string, a Attribute) []string {
	var reasons []string
	if !attributeName.MatchString(name) {
		reasons = append(reasons, "a name is [a-z][a-z0-9_]*")
	}
	switch {
	case a.Type == 0:
		return append(reasons, "no type")
	case a.Type < TypeString || a.Type > TypeObject:
		return append(reasons, fmt.Sprintf("unknown type %d", int(a.Type)))
	}
	if a.Sensitive && (a.Type == TypeStringList || a.Type == TypeObject) {
		reasons = append(reasons, a.Type.String()+" cannot be sensitive")
	}
	switch {
	case a.Type == TypeObject && len(a.Attributes) == 0:
		reasons = append(reasons, "an object has at least one attribute")
	case a.Type != TypeObject && len(a.Attributes) > 0:
		reasons = append(reasons, a.Type.String()+" has no attributes")
	}
	return reasons
}

// leaves are the dotted paths of the settings a variable may name: every attribute but
// an object.
func leaves(parent string, s Schema) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(s)) {
		path := join(parent, name)
		if a := s[name]; a.Type == TypeObject {
			out = append(out, leaves(path, a.Attributes)...)
		} else {
			out = append(out, path)
		}
	}
	return out
}

// normalize is Sauron's reading of a dotted path in a variable's name: upper case, and
// every character outside A-Z and 0-9 as "_".
func normalize(path string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, path)
}

func quoteAll(paths []string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = strconv.Quote(p)
	}
	last := len(quoted) - 1
	return strings.Join(quoted[:last], ", ") + " and " + quoted[last]
}

func join(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}
