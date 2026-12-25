package tysestar

import (
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/boxes"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// predeclared assembles the TySE vocabulary for one module evaluation.
func predeclared() starlark.StringDict {
	env := dimen.Builtins()
	env["compose"] = &starlarkstruct.Module{Name: "compose", Members: boxes.Builtins()}
	return env
}

// AsBox extracts a finished native box from a Starlark result. It rejects
// nil and values that were not produced by the box binding.
func AsBox(v starlark.Value) (compose.Box, error) {
	return boxes.Unwrap(v)
}
