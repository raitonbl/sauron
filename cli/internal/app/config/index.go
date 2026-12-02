package config

import "errors"

// shortcut: the contract's stubs fail with it until the project index is implemented.
var errNotImplemented = errors.New("config: not implemented")

// A project's index file (kind Project).
type Index struct {
	Name, Description string
	Tags              []string
	Parameters        map[string]Parameter
	Types             map[string]Type
}

// The index: name, description, tags, parameters (the schema parameters.yaml had, moved unchanged) and types (the
// configuration's keywords; a built-in name refused). Parameters' $ref resolve against its own types over the given
// ones. Fails with one *SyntaxError, or one error per problem. Replaces ReadParameters.
func ReadIndex(name string, data []byte, types map[string]Type) (Index, error) {
	return Index{}, errNotImplemented
}

// The values file (kind Values): spec maps a parameter name to a string, number or boolean, returned as text.
func ReadValues(name string, data []byte) (map[string]string, error) {
	return nil, errNotImplemented
}
