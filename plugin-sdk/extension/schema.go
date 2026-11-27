package extension

import "github.com/delfimarime/sauron/plugin-sdk/internal/wire"

// Schema declares the settings a Factory takes, by attribute name at every level. A
// name is [a-z][a-z0-9_]*, and no two settings may read one environment variable
// (auth.token and auth_token both read SAURON_PLUGIN_<NAME>_AUTH_TOKEN). An empty
// Schema takes no settings.
type Schema = wire.Schema

// Attribute is one setting.
//   - Required is checked when the object holding the attribute is present. The
//     settings always are, and so is a required object: its members are checked, and
//     New receives it empty when none is set. Required means present, not non-empty: an
//     empty string or list is present.
//   - Sensitive marks a secret: Sauron refuses it in its configuration file, takes it
//     only from the environment and masks it in its outputs. Only a string, a number
//     or a bool may be sensitive.
//   - Attributes are an object's members, at least one, and only an object's.
type Attribute = wire.Attribute

// AttributeType is the type of a setting, and the Go type it reaches New as in
// Configuration.Settings: a string, a float64, a bool, a []any of strings or a
// map[string]any.
type AttributeType = wire.AttributeType

const (
	TypeString     = wire.TypeString
	TypeNumber     = wire.TypeNumber
	TypeBool       = wire.TypeBool
	TypeStringList = wire.TypeStringList
	TypeObject     = wire.TypeObject
)
