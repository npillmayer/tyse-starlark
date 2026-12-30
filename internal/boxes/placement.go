package boxes

import (
	"fmt"
	"math"

	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

// WrapAtWidth exposes an issued child as a Starlark Box advancing by width
// CSS pixels. A different allocation must retain the original child at the
// origin so the fitter can still see overflow and verify its identity.
func WrapAtWidth(child compose.Box, width float32) (starlark.Value, error) {
	if !(width > 0 && width <= math.MaxFloat32) {
		return nil, fmt.Errorf("invalid assigned width %g: %w", width, compose.ErrInvalidRequest)
	}
	info, ok := child.Info()
	if !ok {
		return nil, fmt.Errorf("invalid layout box: %w", compose.ErrInvalidExtensionOutput)
	}
	if info.Width == width {
		return box{child}, nil
	}
	return wrap(compose.Compose(compose.CompositionSpec{
		Width: width, Height: info.Height,
		Children: []compose.Placement{{Box: child}},
	}))
}
