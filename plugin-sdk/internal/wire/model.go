package wire

import "github.com/delfimarime/sauron/plugin-sdk/step"

// Input is what an operation sees of its step.
type Input struct {
	// Values are the scenario's shared values. Changes made through them come back to
	// Sauron with the response and are applied before the step ends.
	Values *Values
	// GitRef is nil before the repository recorded any.
	GitRef *step.GitRef
	// Workflow is nil before an action started or caused one.
	Workflow *step.Workflow
	// Files are the scenario's files. Changes made through them come back to Sauron
	// with the response and are applied after the values' changes.
	Files *Files
}

type Request struct {
	Input
	// Method is the operation's full gRPC path.
	Method string
	// Arguments are the sentence's values, one per placeholder in order, then its block,
	// each of its placeholder's type: a string, an int64, a float64, a bool, a
	// time.Duration, a time.Time, a Date, a Size, a Glob, a *regexp.Regexp, a Table, a
	// DocString, or a list of them. Once decoded, a list is a []any and a Glob or a
	// *regexp.Regexp is its text; step.Convert gives it back its type.
	Arguments []any
}

type Response struct {
	Error error
	// Changes are changes to the shared values, applied by Sauron in order after those
	// made through the request's Values.
	Changes []Change
	// FileChanges are changes to the files, applied by Sauron in order after those made
	// through the request's Files.
	FileChanges []FileChange
}

// Action is what a Change does.
type Action int

const (
	ActionSet Action = iota + 1
	ActionUnset
)

// Change is one change to the shared values. Value is unset for ActionUnset.
type Change struct {
	Key    string
	Value  any
	Action Action
}

// FileChange is one change to the files. Path is unset for ActionUnset.
type FileChange struct {
	Name   string
	Path   string
	Action Action
}
