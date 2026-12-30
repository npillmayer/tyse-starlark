package tysestar_test

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

const measureScript = `
def inspect(r):
    label, description = r.items
    return r.width, r.params.gap, label, description

def surface(r):
    return (type(r) == "MeasureRequest" and
            dir(r) == ["intrinsic", "items", "params", "width"] and
            dir(r.params) == ["gap"] and type(r.items) == "tuple" and
            r.width == px(360.5) and r.params.gap == px(12) and
            not hasattr(r, "layout_at"))

def change_width(r): r.width = px(10)
def change_items(r): r.items = ()
def change_slot(r): r.items[0] = r.items[1]
def change_params(r): r.params = None
def change_gap(r): r.params.gap = px(1)
`

func TestMeasureRequest(t *testing.T) {
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "measure.star", []byte(measureScript))
	if err != nil {
		t.Fatal(err)
	}
	inputs := formatterInputs(t)
	scope, request, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: inputs, Width: 360.5}, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	other, zero, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: inputs}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for _, name := range []string{"change_width", "change_items", "change_slot", "change_params", "change_gap"} {
		if _, err := mod.Call(t.Context(), name, request); err == nil {
			t.Errorf("%s succeeded", name)
		}
	}
	if got, err := mod.Call(t.Context(), "surface", request); err != nil || got != starlark.True {
		t.Fatalf("request surface: %v, %v", got, err)
	}
	for _, tc := range []struct {
		request          starlark.Value
		current, foreign *formatter.Scope
		width, gap       string
	}{
		{request, scope, other, "px(360.5)", "px(12)"},
		{zero, other, scope, "px(0)", "px(0)"},
	} {
		got, err := mod.Call(t.Context(), "inspect", tc.request)
		if err != nil {
			t.Fatal(err)
		}
		values := got.(starlark.Tuple)
		if values[0].String() != tc.width || values[1].String() != tc.gap {
			t.Errorf("unexpected width or gap: %v", values)
		}
		for i, handle := range values[2:] {
			if item, err := tc.current.Resolve(handle); err != nil || item != inputs[i] {
				t.Errorf("slot %d: lost native identity: %v", i, err)
			}
			if _, err := tc.foreign.Resolve(handle); !errors.Is(err, compose.ErrInvalidContent) {
				t.Errorf("slot %d: expected foreign handle rejection, got %v", i, err)
			}
		}
	}
	scope.Close()
	if _, err := request.(starlark.HasAttrs).Attr("items"); !errors.Is(err, formatter.ErrClosed) {
		t.Errorf("expired request: %v", err)
	}
}

func TestInvalidMeasurementDimensions(t *testing.T) {
	for _, n := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		for _, pair := range [][2]float32{{n, 0}, {0, n}} {
			scope, r, err := formatter.NewMeasureRequest(compose.MeasureRequest{Width: pair[0]}, pair[1])
			if scope != nil || r != nil || !errors.Is(err, compose.ErrInvalidRequest) {
				t.Errorf("width and gap %v: expected invalid request, got %v", pair, err)
			}
		}
	}
}
