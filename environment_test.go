package tysestar_test

import (
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-starlark"
	"go.starlark.net/starlark"
)

func TestLengthEnvironment(t *testing.T) {
	const src = `
labels = {inch(1): "one inch"}
def lookup():
    return labels[px(96)]
def change():
    length = mm(1)
    length.cm = 2
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "units.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mod.Call(t.Context(), "lookup"); err != nil || got != starlark.String("one inch") {
		t.Errorf("lookup: %v, %v", got, err)
	}
	if _, err := mod.Call(t.Context(), "change"); err == nil || !strings.Contains(err.Error(), "units.star:7:") {
		t.Errorf("want assignment failure at units.star:7, got %v", err)
	}
}

func TestLengthArithmeticRuntime(t *testing.T) {
	const src = `def column(): return (mm(210) - 2 * mm(20) - mm(5)) / 2
def mixed(): return mm(1) + 1
def divide(): return mm(1) / px(0)
def overflow(): return px(1e308) * 10
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "columns.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	v, err := mod.Call(t.Context(), "column")
	if err != nil {
		t.Fatal(err)
	}
	mm, err := v.(starlark.HasAttrs).Attr("mm")
	if err != nil || math.Abs(float64(mm.(starlark.Float))-82.5) > 1e-12 {
		t.Errorf("column: %v mm, %v", mm, err)
	}
	for name, parts := range map[string][]string{
		"mixed":    {"columns.star:2:", "Length", "+", "int"},
		"divide":   {"columns.star:3:", "zero"},
		"overflow": {"columns.star:4:", "finite"},
	} {
		_, err := mod.Call(t.Context(), name)
		for _, part := range parts {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%s: got %v, want error containing %q", name, err, part)
			}
		}
	}
}
