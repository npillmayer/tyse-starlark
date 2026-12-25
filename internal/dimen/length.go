// Package dimen binds absolute lengths to Starlark.
package dimen

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"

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

// FromPixels rejects non-finite lengths before they can enter comparisons.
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

func (l Length) String() string       { return fmt.Sprintf("px(%g)", l.px) }
func (Length) Type() string           { return "Length" }
func (Length) Freeze()                {}
func (l Length) Truth() starlark.Bool { return starlark.Bool(l.px != 0) }

func (l Length) Hash() (uint32, error) {
	bits := math.Float64bits(l.px)
	return uint32(bits) ^ uint32(bits>>32), nil
}

func (l Length) Cmp(other starlark.Value, _ int) (int, error) {
	return cmp.Compare(l.px, other.(Length).px), nil
}

// Both constructor and attribute conversions use the same scale factors.
var pixelsPerUnit = map[string]float64{
	"bp":   96 / 72.0,
	"cm":   96 / 2.54,
	"inch": 96,
	"mm":   96 / 25.4,
	"px":   1,
}

func (Length) AttrNames() []string { return slices.Sorted(maps.Keys(pixelsPerUnit)) }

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
