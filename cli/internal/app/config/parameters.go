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

// A parameter a project's index declares: its own definition, or the project's or the configuration's type its $ref
// names, described by the description beside the $ref when there is one.
type Parameter struct {
	Type Type
	// nil when it has none.
	Default any
}

// The index or the values file is not YAML or JSON.
type SyntaxError struct{ Err error }

func (e *SyntaxError) Error() string { return e.Err.Error() }

func (e *SyntaxError) Unwrap() error { return e.Err }

// In JSON when name ends in .json, in YAML otherwise. Fails with a *SyntaxError.
func decodeDocument(name string, data []byte) (map[string]any, error) {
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
		if err := decodeType(def, &p.Type, "default"); err != nil {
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
		return Type{}, fmt.Errorf("$ref %q names no type of the project's or the configuration's types", name)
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

// Decoded as the configuration's file is, with no weak typing, and keywords matched as written; besides are keywords
// of what holds the type, not unknown ones.
func decodeType(def map[string]any, t *Type, besides ...string) error {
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
	for _, key := range besides {
		delete(t.Unknown, key)
	}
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
