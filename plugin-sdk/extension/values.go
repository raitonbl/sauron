package extension

import (
	"github.com/delfimarime/hecate/plugin-sdk/internal/wire"
	"github.com/delfimarime/hecate/plugin-sdk/step"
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
