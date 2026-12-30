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

func TestBoxEnvironment(t *testing.T) {
	const src = `def spacer(): return compose.hspace(inch(1))
def inspect():
    b = compose.empty_box(bp(12), compose.vspace(bp(9)).height)
    return type(b) == "Box" and b.width == px(16) and b.height == px(12) and b.baseline == None
def change():
    b = spacer()
    b.width = mm(1)
def invalid(): return compose.hspace(px(-1))
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "spacers.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	result, err := mod.Call(t.Context(), "spacer")
	if err != nil {
		t.Fatal(err)
	}
	b, err := tysestar.AsBox(result)
	if err != nil {
		t.Fatal(err)
	}
	if info, ok := b.Info(); !ok || info.Width != 96 || info.Height != 0 {
		t.Errorf("expected 96 × 0 CSS pixels, got %+v", info)
	}
	if got, err := mod.Call(t.Context(), "inspect"); err != nil || got != starlark.True {
		t.Errorf("inspect: %v, %v", got, err)
	}
	for name, location := range map[string]string{"change": "spacers.star:7:", "invalid": "spacers.star:8:"} {
		if _, err := mod.Call(t.Context(), name); err == nil || !strings.Contains(err.Error(), location) {
			t.Errorf("%s: want error at %s, got %v", name, location, err)
		}
	}
}

func TestAsBoxRejectsNonBoxes(t *testing.T) {
	for _, v := range []starlark.Value{nil, starlark.None, starlark.String("Box")} {
		if b, err := tysestar.AsBox(v); err == nil || b.Valid() {
			t.Errorf("accepted %v", v)
		}
	}
}

func TestIntrinsicWidths(t *testing.T) {
	const src = `
w = compose.widths(max_content=inch(1), min_content=bp(36))
def pair(): return w
def check():
    zero = compose.widths(px(0), px(0))
    rounded = compose.widths(px(1), px(1.00000001))
    return (w.min_content == px(48) and w.max_content == px(96) and
            w == compose.widths(px(48), px(96)) and w != zero and
            rounded.max_content == px(1) and rounded == compose.widths(px(1), px(1)))
def change():
    w.min_content = px(0)
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "widths.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mod.Call(t.Context(), "change"); err == nil {
		t.Error("min_content should be read-only")
	}
	if v, err := mod.Call(t.Context(), "check"); err != nil || v != starlark.True {
		t.Errorf("widths check: %v, %v", v, err)
	}
	v, err := mod.Call(t.Context(), "pair")
	if err != nil || v.Type() != "IntrinsicWidths" || v.String() != "IntrinsicWidths(min_content=px(48), max_content=px(96))" {
		t.Errorf("pair: %v, %v", v, err)
	}
}

func TestInvalidIntrinsicWidths(t *testing.T) {
	rt := tysestar.NewRuntime(tysestar.Config{})
	for args, want := range map[string]string{
		"1, px(2)":              "Length",
		"px(1), 2":              "Length",
		"px(-1), px(2)":         "0 <= min_content",
		"px(2), px(1)":          "min_content <= max_content",
		"px(1.00000001), px(1)": "min_content <= max_content",
		"px(1), px(1e40)":       "float32",
	} {
		src := []byte("w = compose.widths(" + args + ")")
		if _, err := rt.Eval(t.Context(), "invalid.star", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: expected %q, got %v", src, want, err)
		}
	}
}

func TestLayoutGeometry(t *testing.T) {
	const src = `
def check():
    rest = compose.remaining(total=inch(1), gap=px(12), first=bp(18))
    tiny = px(1e-30)
    return (rest == px(60) and compose.extent(px(24), px(12), rest) == inch(1) and
            compose.extent(px(1), tiny, px(0)) > px(1) and
            compose.remaining(px(1), px(0), tiny) < px(1) and
            px(1) + tiny == px(1))
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "geometry.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mod.Call(t.Context(), "check"); err != nil || got != starlark.True {
		t.Fatalf("geometry: %v, %v", got, err)
	}
	for _, expr := range []string{
		"extent(px(1), 0, px(2))",
		"remaining(px(1), px(-1), px(0))",
		"remaining(px(1e40), px(1), px(0))",
		"extent(px(3e38), px(0), px(3e38))",
	} {
		if _, err := rt.Eval(t.Context(), "invalid.star", []byte("x = compose."+expr)); err == nil {
			t.Errorf("accepted %s", expr)
		}
	}
}
