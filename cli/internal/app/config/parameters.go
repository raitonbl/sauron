package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"go.yaml.in/yaml/v3"
)

const parametersKind = "Parameters"

// A parameter a collection's parameters file declares: its own definition, or the configuration's type its $ref
// names, described by the description beside the $ref when there is one.
type Parameter struct {
	Type Type
	// nil when it has none.
	Default any
}

// The parameters file is not YAML or JSON.
type SyntaxError struct{ Err error }

func (e *SyntaxError) Error() string { return e.Err.Error() }

func (e *SyntaxError) Unwrap() error { return e.Err }

// Decodes a collection's parameters file, in JSON when name ends in .json and in YAML otherwise, against the
// configuration's types. It fails with one *SyntaxError, or with one error per problem of the file.
func ReadParameters(name string, data []byte, types map[string]Type) (map[string]Parameter, error) {
	doc, err := decodeParametersDocument(name, data)
	if err != nil {
		return nil, err
	}
	spec, err := documentSpec(doc, parametersKind)
	if err == nil {
		err = checkNoNullValues(nil, spec)
	}
	if err != nil {
		return nil, err
	}
	out := map[string]Parameter{}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(spec)) {
		p, err := parameterOf(spec[name], types)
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
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

// Fails with a *SyntaxError.
func decodeParametersDocument(name string, data []byte) (map[string]any, error) {
	var doc map[string]any
	if filepath.Ext(name) != ".json" {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, &SyntaxError{Err: err}
		}
		return doc, nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := d.Decode(&doc); err != nil {
		return nil, &SyntaxError{Err: err}
	}
	if d.More() {
		return nil, &SyntaxError{Err: errors.New("more than one JSON value")}
	}
	return doc, nil
}

var refCompanions = []string{"$ref", "default", "description"}

func parameterOf(definition any, types map[string]Type) (Parameter, error) {
	def, ok := definition.(map[string]any)
	if !ok || len(def) == 0 {
		return Parameter{}, errors.New("has no definition: a mapping of keywords")
	}
	p := Parameter{Default: def["default"]}
	if ref, ok := def["$ref"]; ok {
		t, err := referencedType(def, ref, types)
		if err != nil {
			return Parameter{}, err
		}
		p.Type = t
	} else {
		if err := decodeType(def, &p.Type); err != nil {
			return Parameter{}, err
		}
		if err := p.Type.Validate(); err != nil {
			return Parameter{}, err
		}
	}
	if p.Default != nil {
		if err := p.Type.Checker()(p.Default); err != nil {
			return Parameter{}, fmt.Errorf("default: %s: %w", ValueText(p.Default), err)
		}
	}
	return p, nil
}

func referencedType(def map[string]any, ref any, types map[string]Type) (Type, error) {
	var beside []string
	for _, key := range slices.Sorted(maps.Keys(def)) {
		if !slices.Contains(refCompanions, key) {
			beside = append(beside, key)
		}
	}
	if len(beside) > 0 {
		return Type{}, fmt.Errorf("$ref takes only default and description beside it, not %s", strings.Join(beside, ", "))
	}
	name, ok := ref.(string)
	if !ok {
		return Type{}, fmt.Errorf("$ref %s is not a type's name", ValueText(ref))
	}
	t, ok := types[name]
	if !ok {
		return Type{}, fmt.Errorf("$ref %q names no type of the configuration's types", name)
	}
	if description, ok := def["description"]; ok {
		text, ok := description.(string)
		if !ok {
			return Type{}, fmt.Errorf("description %s is not a text", ValueText(description))
		}
		t.Description = text
	}
	return t, nil
}

// Decoded as the configuration's file is, with no weak typing, and keywords matched as written.
func decodeType(def map[string]any, t *Type) error {
	d, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:     t,
		DecodeHook: wholeNumbers,
		MatchName:  func(key, field string) bool { return key == field },
	})
	if err != nil {
		return fmt.Errorf("decoder: %w", err)
	}
	if err := d.Decode(maps.Clone(def)); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	delete(t.Unknown, "default")
	if len(t.Unknown) == 0 {
		t.Unknown = nil
	}
	return nil
}

// Each error a joined error holds, at any depth, so a definition's problems are one each.
func leafErrors(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, leafErrors(e)...)
	}
	return out
}
