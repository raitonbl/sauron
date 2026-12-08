package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

const (
	projectKind = "Project"
	valuesKind  = "Values"
	presetKind  = "Preset"
)

var indexMembers = []string{"name", "description", "tags", "parameters", "types"}

// A project's index file (kind Project).
type Index struct {
	Name, Description string
	Tags              []string
	Parameters        map[string]Parameter
	Types             map[string]Type
}

// The index, in JSON when name ends in .json and in YAML otherwise: name, description, tags, parameters and types (the
// configuration's keywords; a built-in name refused). Parameters' $ref resolve against its own types over the given
// ones. Fails with one *SyntaxError, or one error per problem.
func ReadIndex(name string, data []byte, types map[string]Type) (Index, error) {
	doc, err := decodeDocument(name, data)
	if err != nil {
		return Index{}, err
	}
	spec, err := documentSpec(doc, projectKind)
	if err == nil {
		err = checkNoNullValues(nil, spec)
	}
	if err != nil {
		return Index{}, err
	}
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(spec)) {
		if !slices.Contains(indexMembers, key) {
			errs = append(errs, fmt.Errorf("spec.%s is not name, description, tags, parameters or types", key))
		}
	}
	var index Index
	index.Name, err = textMember(spec, "name")
	errs = append(errs, err)
	index.Description, err = textMember(spec, "description")
	errs = append(errs, err)
	index.Tags, err = tagsMember(spec)
	errs = append(errs, err)
	index.Types, err = typesMember(spec)
	errs = append(errs, err)
	// A project's types apply to its parameters only, over the configuration's.
	parameterTypes := maps.Clone(types)
	if len(index.Types) > 0 {
		if parameterTypes == nil {
			parameterTypes = map[string]Type{}
		}
		maps.Copy(parameterTypes, index.Types)
	}
	index.Parameters, err = parametersMember(spec, parameterTypes)
	errs = append(errs, err)
	if err := errors.Join(errs...); err != nil {
		return Index{}, err
	}
	return index, nil
}

// The values file (kind Values): spec maps a parameter name to a string, number or boolean, returned as text.
func ReadValues(name string, data []byte) (map[string]string, error) {
	return readValueDocument(name, data, valuesKind)
}

// A preset file (kind Preset), read as the values file is.
func ReadPreset(name string, data []byte) (map[string]string, error) {
	return readValueDocument(name, data, presetKind)
}

func readValueDocument(name string, data []byte, kind string) (map[string]string, error) {
	doc, err := decodeDocument(name, data)
	if err != nil {
		return nil, err
	}
	spec, err := documentSpec(doc, kind)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(spec)) {
		switch v := spec[key]; v.(type) {
		case nil:
			errs = append(errs, fmt.Errorf("%s: has no value", key))
		case string, bool, int, int64, uint64, float64:
			if !ValidParameterName(key) {
				errs = append(errs, fmt.Errorf("%s: a name holds letters, digits and underscores only, not starting with a digit", key))
				continue
			}
			out[key] = ValueText(v)
		default:
			errs = append(errs, fmt.Errorf("%s: %s is not a string, a number or a boolean", key, ValueText(v)))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

func textMember(spec map[string]any, key string) (string, error) {
	v, ok := spec[key]
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s %s is not a text", key, ValueText(v))
	}
	return s, nil
}

func tagsMember(spec map[string]any) ([]string, error) {
	v, ok := spec["tags"]
	if !ok {
		return nil, nil
	}
	list, _ := v.([]any)
	tags := make([]string, 0, len(list))
	for _, item := range list {
		tag, ok := item.(string)
		if !ok {
			list = nil
			break
		}
		tags = append(tags, tag)
	}
	if list == nil {
		return nil, fmt.Errorf("tags %s is not a list of texts", ValueText(v))
	}
	return tags, nil
}

// Only the valid ones, each problem under its type's name.
func typesMember(spec map[string]any) (map[string]Type, error) {
	v, ok := spec["types"]
	if !ok {
		return nil, nil
	}
	defs, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("types %s is not a mapping of type names", ValueText(v))
	}
	var out map[string]Type
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		t, err := typeOf(name, defs[name])
		if err != nil {
			for _, e := range leafErrors(err) {
				errs = append(errs, fmt.Errorf("type %q: %w", name, e))
			}
			continue
		}
		if out == nil {
			out = map[string]Type{}
		}
		out[name] = t
	}
	return out, errors.Join(errs...)
}

func typeOf(name string, definition any) (Type, error) {
	def, ok := definition.(map[string]any)
	if !ok || len(def) == 0 {
		return Type{}, errors.New("has no definition: a mapping of keywords")
	}
	var t Type
	if err := decodeType(def, &t); err != nil {
		return Type{}, err
	}
	return t, t.validate(name)
}

func parametersMember(spec map[string]any, types map[string]Type) (map[string]Parameter, error) {
	v, ok := spec["parameters"]
	if !ok {
		return nil, nil
	}
	defs, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parameters %s is not a mapping of parameter names", ValueText(v))
	}
	out := map[string]Parameter{}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(defs)) {
		p, err := parameterOf(defs[name], types)
		if err == nil && !ValidParameterName(name) {
			err = errors.New("a name holds letters, digits and underscores only, not starting with a digit")
		}
		if err != nil {
			for _, e := range leafErrors(err) {
				errs = append(errs, fmt.Errorf("parameter %q: %w", name, e))
			}
			continue
		}
		out[name] = p
	}
	return out, errors.Join(errs...)
}
