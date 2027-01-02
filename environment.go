package tysestar

import (
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/boxes"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// predeclared assembles the TySE vocabulary for one module evaluation.
func predeclared() starlark.StringDict {
	env := dimen.Builtins()
	members := boxes.Builtins()
	for name, fn := range formatter.Builtins() {
		if _, exists := members[name]; exists {
			panic("duplicate compose built-in: " + name)
		}
		members[name] = fn
	}
	env["compose"] = &starlarkstruct.Module{Name: "compose", Members: members}
	env["blocks"] = &starlarkstruct.Module{Name: "blocks", Members: formatter.BlockBuiltins()}
	env["params"] = &starlarkstruct.Module{Name: "params", Members: formatter.ParamBuiltins()}
	return env
}

// AsBox extracts a finished native box from a Starlark result. It rejects
// nil and values that were not produced by the box binding.
func AsBox(v starlark.Value) (compose.Box, error) {
	return boxes.Unwrap(v)
}
