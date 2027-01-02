// Package dimen binds absolute lengths to Starlark.
//
// [Builtins] supplies the mm, cm, inch, bp and px constructors. Use
// [FromPixels] for native inputs and [Length.Pixels] to read them back.
// Lengths can be negative. Check sign and range before converting a value
// to a float32 layout dimension.
package dimen

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/npillmayer/tyse-api/length"
	"go.starlark.net/starlark"
)

// Length is an immutable, signed distance in CSS pixels. Its zero value is
// zero pixels, the only length that is false in a Starlark condition.
type Length struct{ px float64 }

var (
	_ starlark.TotallyOrdered = Length{}
	_ starlark.HasAttrs       = Length{}
)

func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }

// FromPixels constructs a length from finite CSS pixels and normalizes signed zero.
func FromPixels(px float64) (Length, error) {
	if !finite(px) {
		return Length{}, fmt.Errorf("length must be finite")
	}
	if px == 0 {
		return Length{}, nil // Canonicalise negative zero for hashing and display.
	}
	return Length{px: px}, nil
}

// Pixels returns the length in CSS pixels without narrowing it for layout.
func (l Length) Pixels() float64 { return l.px }

// FromValue preserves the full precision of a validated extension parameter.
func FromValue(v length.Value) Length { return Length{px: v.Pixels()} }

// String expresses the length in CSS pixels regardless of its original unit.
func (l Length) String() string { return fmt.Sprintf("px(%g)", l.px) }

// Type returns the Starlark type name shared by all absolute units.
func (Length) Type() string { return "Length" }

// Freeze has no effect because a Length is immutable.
func (Length) Freeze() {}

// Truth reports whether the distance is nonzero.
func (l Length) Truth() starlark.Bool { return starlark.Bool(l.px != 0) }

// Hash uses the stored pixel value so equal lengths in different units
// address the same Starlark dictionary entry.
func (l Length) Hash() (uint32, error) {
	bits := math.Float64bits(l.px)
	return uint32(bits) ^ uint32(bits>>32), nil
}

// Cmp compares exact pixel values. Starlark supplies another [Length]
// after checking the operand types.
func (l Length) Cmp(other starlark.Value, _ int) (int, error) {
	return cmp.Compare(l.px, other.(Length).px), nil
}

// Both constructor and attribute conversions use the same scale factors.
var pixelsPerUnit = map[string]float64{
	"bp":   length.PixelsPerPoint,
	"cm":   length.PixelsPerCentimeter,
	"inch": length.PixelsPerInch,
	"mm":   length.PixelsPerMillimeter,
	"px":   1,
}

// AttrNames lists the supported unit names in alphabetical order.
func (Length) AttrNames() []string { return slices.Sorted(maps.Keys(pixelsPerUnit)) }

// Attr returns the distance in the named unit as a Starlark float.
// An unknown unit returns (nil, nil) for Starlark's attribute lookup.
func (l Length) Attr(name string) (starlark.Value, error) {
	scale, ok := pixelsPerUnit[name]
	if !ok {
		return nil, nil
	}
	return starlark.Float(l.px / scale), nil
}

// Builtins returns a fresh set of unit constructors for one evaluation.
func Builtins() starlark.StringDict {
	env := make(starlark.StringDict, len(pixelsPerUnit))
	for name := range pixelsPerUnit {
		env[name] = starlark.NewBuiltin(name, newLength)
	}
	return env
}

func newLength(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var value starlark.Value
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "value", &value); err != nil {
		return nil, err
	}
	n, ok := starlark.AsFloat(value)
	if !ok {
		return nil, fmt.Errorf("%s: got %s, want int or float", fn.Name(), value.Type())
	}
	l, err := FromPixels(n * pixelsPerUnit[fn.Name()])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fn.Name(), err)
	}
	return l, nil
}
