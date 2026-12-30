package formatter

import (
	"fmt"
	"math"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// Builtins returns the formatter operations for the compose namespace.
func Builtins() starlark.StringDict {
	return starlark.StringDict{
		"extent":    geometry("compose.extent", "first", "gap", "second", extent),
		"remaining": geometry("compose.remaining", "total", "first", "gap", remaining),
		"widths":    starlark.NewBuiltin("compose.widths", newWidths),
	}
}

// Store the pair by value so equality and attribute access use layout precision.
type widths layout.IntrinsicWidths

var _ starlark.HasAttrs = widths{}

func (widths) Type() string          { return "IntrinsicWidths" }
func (widths) Freeze()               {}
func (widths) Truth() starlark.Bool  { return starlark.True }
func (widths) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: IntrinsicWidths") }

func (w widths) String() string {
	return fmt.Sprintf("IntrinsicWidths(min_content=px(%g), max_content=px(%g))", w.MinContent, w.MaxContent)
}

func (widths) AttrNames() []string { return []string{"max_content", "min_content"} }

func (w widths) Attr(name string) (starlark.Value, error) {
	switch name {
	case "min_content":
		return dimen.FromPixels(float64(w.MinContent))
	case "max_content":
		return dimen.FromPixels(float64(w.MaxContent))
	}
	return nil, nil
}

func newWidths(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var minimum, maximum dimen.Length
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "min_content", &minimum, "max_content", &maximum); err != nil {
		return nil, err
	}
	// Narrowing first could make a reversed pair appear equal.
	lo, hi := minimum.Pixels(), maximum.Pixels()
	if !validWidths(lo, hi) {
		return nil, fmt.Errorf("%s: expected 0 <= min_content <= max_content within float32 range, got %s and %s", fn.Name(), minimum, maximum)
	}
	return widths{MinContent: float32(lo), MaxContent: float32(hi)}, nil
}

func validWidths(lo, hi float64) bool {
	return 0 <= lo && lo <= hi && hi <= math.MaxFloat32
}

// WrapWidths copies a native measurement into a value independent of the
// callback scope. Invalid measurements match [compose.ErrInvalidExtensionOutput].
func WrapWidths(w layout.IntrinsicWidths) (starlark.Value, error) {
	if !validWidths(float64(w.MinContent), float64(w.MaxContent)) {
		return nil, fmt.Errorf("invalid native measurement %+v: %w", w, compose.ErrInvalidExtensionOutput)
	}
	return widths(w), nil
}

// UnwrapWidths checks a formatter result before returning it to the layout
// engine. Wrong types and invalid bounds match [compose.ErrInvalidExtensionOutput].
func UnwrapWidths(value starlark.Value) (layout.IntrinsicWidths, error) {
	w, ok := value.(widths)
	if !ok {
		return layout.IntrinsicWidths{}, fmt.Errorf("expected IntrinsicWidths result: %w", compose.ErrInvalidExtensionOutput)
	}
	if !validWidths(float64(w.MinContent), float64(w.MaxContent)) {
		return layout.IntrinsicWidths{}, fmt.Errorf("invalid formatter result %s: %w", w, compose.ErrInvalidExtensionOutput)
	}
	return layout.IntrinsicWidths(w), nil
}
