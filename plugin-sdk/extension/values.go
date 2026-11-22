package extension

import (
	"github.com/delfimarime/sauron/plugin-sdk/internal/wire"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// The scenario's shared values as an operation reads and changes them, and one change.
type (
	Values = wire.Values
	Change = wire.Change
	Action = wire.Action
)

const (
	ActionSet   = wire.ActionSet
	ActionUnset = wire.ActionUnset
)

// NewValues returns Values holding a copy of values.
func NewValues(values map[string]any) *Values {
	return wire.NewValues(values)
}

// The values of the placeholders that have no Go type of their own.
type (
	Date      = step.Date
	Size      = step.Size
	Glob      = step.Glob
	Table     = step.Table
	DocString = step.DocString
)

// The scenario's files as an operation reads and changes them, and one change.
type (
	Files      = wire.Files
	FileChange = wire.FileChange
)

// NewFiles returns the Files of the scenario's folder dir, holding a copy of files.
func NewFiles(dir string, files map[string]string) *Files {
	return wire.NewFiles(dir, files)
}
