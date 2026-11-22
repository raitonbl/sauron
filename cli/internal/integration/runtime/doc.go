// Package runtime is how a step runs. Types are the placeholder types, built-in and
// custom (NewTypes); a Declaration reads a step's text against them: the regular
// expression of its sentence and how each captured text becomes its parameter's value
// (Declare). A Binder gives godog a step function per declaration that fills each
// value's dynamic values, converts them, and calls an Invoker with them inside the
// scenario's step scope: Method decodes (WithDecoder) or converts each value to a typed
// function's parameter. Format writes a value back in the notation.
//
// Dynamic values are Go templates such as {{ .Git.Commit.ShortSHA | upper }}, filled
// from a scenario's State by the Resolver NewResolver returns, the one Sauron binds
// every sentence with. State is what the scenario's repository, engine and plugins
// share; it is the only implementation of the State roles of package service.
//
// It shadows the standard library's package of the same name: alias one of them in a
// file that needs both.
package runtime
