package formatter

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

func TestWidthsRoundTrip(t *testing.T) {
	for _, want := range []layout.IntrinsicWidths{
		{},
		{MinContent: 76.640625, MaxContent: 112.12890625},
		{MinContent: math.SmallestNonzeroFloat32, MaxContent: math.MaxFloat32},
		{MinContent: math.MaxFloat32, MaxContent: math.MaxFloat32},
	} {
		value, err := WrapWidths(want)
		if err != nil {
			t.Fatal(err)
		}
		value.Freeze()
		if got, err := UnwrapWidths(value); err != nil || got != want {
			t.Errorf("round trip of %+v: got %+v, %v", want, got, err)
		}
	}
}

func TestInvalidWidths(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for _, pair := range []layout.IntrinsicWidths{
		{MinContent: nan, MaxContent: 1},
		{MaxContent: nan},
		{MinContent: -inf},
		{MaxContent: inf},
		{MinContent: -math.SmallestNonzeroFloat32},
		{MinContent: 2, MaxContent: 1},
	} {
		if v, err := WrapWidths(pair); v != nil || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
			t.Errorf("wrap %+v: got %v, %v", pair, v, err)
		}
		// Bypass the constructor to exercise the independent result check.
		if got, err := UnwrapWidths(widths(pair)); got != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
			t.Errorf("unwrap %+v: got %+v, %v", pair, got, err)
		}
	}
}

func TestWidthsResultType(t *testing.T) {
	for _, v := range []starlark.Value{nil, starlark.None, dimen.Length{}, starlark.Tuple{dimen.Length{}, dimen.Length{}}} {
		if _, err := UnwrapWidths(v); !errors.Is(err, compose.ErrInvalidExtensionOutput) {
			t.Errorf("unwrap %T: got %v, want invalid extension output", v, err)
		}
	}
}

func TestWidthsConstructorBoundary(t *testing.T) {
	fn := Builtins()["widths"]
	lo, _ := dimen.FromPixels(76.640625)
	hi, _ := dimen.FromPixels(112.12890625)
	thread := &starlark.Thread{Name: "widths"}
	v, err := starlark.Call(thread, fn, starlark.Tuple{lo, hi}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := layout.IntrinsicWidths{MinContent: 76.640625, MaxContent: 112.12890625}
	if got, err := UnwrapWidths(v); err != nil || got != want {
		t.Errorf("constructor result: got %+v, %v; want %+v", got, err, want)
	}
	_, err = starlark.Call(thread, fn, starlark.Tuple{hi, lo}, nil)
	if err == nil || errors.Is(err, compose.ErrInvalidExtensionOutput) {
		t.Errorf("reversed arguments: want constructor error, got %v", err)
	}
}
