package vocabulary

import "github.com/delfimarime/sauron/cli/internal/integration/runtime"

// typesOf is the document's types: every one of ts, in its order (by name).
func typesOf(ts runtime.Types) []Type {
	all := ts.All()
	out := make([]Type, len(all))
	for i, t := range all {
		out[i] = Type{Name: t.Name, Description: t.Description, Schema: t.Schema, Builtin: t.Builtin}
	}
	return out
}
