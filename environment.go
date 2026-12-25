package tysestar

import (
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// predeclared assembles the TySE vocabulary for one module evaluation.
func predeclared() starlark.StringDict {
	return dimen.Builtins()
}
