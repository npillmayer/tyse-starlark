// Package boxes binds finished TySE allocations to Starlark.
//
// Install [Builtins] in the compose namespace to let scripts create spacers
// and pack boxes. Use [WrapAtWidth] for a child issued by a layout service
// and [Unwrap] to recover the native tree from a script result.
package boxes

import (
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// A box retains the immutable native allocation, not just its metrics.
type box struct{ native compose.Box }

var _ starlark.HasAttrs = box{}

func (box) Type() string          { return "Box" }
func (box) Freeze()               {}
func (box) Truth() starlark.Bool  { return starlark.True }
func (box) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: Box") }

func (b box) String() string {
	info, _ := b.native.Info()
	return fmt.Sprintf("Box(width=px(%g), height=px(%g))", info.Width, info.Height)
}

func (box) AttrNames() []string { return []string{"baseline", "height", "width"} }

func (b box) Attr(name string) (starlark.Value, error) {
	info, _ := b.native.Info()
	switch name {
	case "width":
		return dimen.FromPixels(float64(info.Width))
	case "height":
		return dimen.FromPixels(float64(info.Height))
	case "baseline":
		if !info.Baseline.Present {
			return starlark.None, nil
		}
		return dimen.FromPixels(float64(info.Baseline.Y))
	}
	return nil, nil
}

// Unwrap extracts a native box without relying on the script-visible type name.
func Unwrap(v starlark.Value) (compose.Box, error) {
	if b, ok := v.(box); ok && b.native.Valid() {
		return b.native, nil
	}
	if v == nil {
		return compose.Box{}, fmt.Errorf("expected Box, got nil")
	}
	return compose.Box{}, fmt.Errorf("expected a valid Box, got %s", v.Type())
}
