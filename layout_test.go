package tysestar_test

import (
	"slices"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

type recordingLayout struct {
	compositionProbe
	layouts   []measurementCall
	layoutErr error
	issued    map[compose.Content]compose.Box
}

func (s *recordingLayout) Layout(item compose.Content, r compose.LayoutRequest) (compose.Box, error) {
	s.layouts = append(s.layouts, measurementCall{item, r.Width})
	return s.issued[item], s.layoutErr
}

func TestLayoutAtPacking(t *testing.T) {
	const src = `
def pack(r, row):
    first, second = r.items
    a = r.layout_at(first, px(80.5))
    b = r.layout_at(width=r.width - a.width - r.params.gap, item=second)
    if row:
        return compose.hbox(a, compose.hspace(r.params.gap), b)
    return compose.vbox(a, compose.vspace(r.params.gap), b)
`
	mod, err := tysestar.NewRuntime(tysestar.Config{}).Eval(t.Context(), "pack.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	items := formatterInputs(t)
	wide, err := compose.EmptyBox(120, 10)
	if err != nil {
		t.Fatal(err)
	}
	exact, err := compose.EmptyBox(107.5, 15)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []bool{true, false} {
		service := &recordingLayout{issued: map[compose.Content]compose.Box{items[0]: wide, items[1]: exact}}
		scope, r, err := formatter.NewComposeRequest(compose.ComposeRequest{
			Context: t.Context(), Items: items, ContentWidth: 200, Services: service,
		}, 12)
		if err != nil {
			t.Fatal(err)
		}
		v, err := mod.Call(t.Context(), "pack", r, starlark.Bool(row))
		err = scope.CallError(err)
		scope.Close()
		if err != nil {
			t.Fatal(err)
		}
		want := []measurementCall{{items[0], 80.5}, {items[1], 107.5}}
		if !slices.Equal(service.layouts, want) {
			t.Fatalf("layout calls: got %v, want %v", service.layouts, want)
		}
		box, err := tysestar.AsBox(v)
		if err != nil {
			t.Fatal(err)
		}
		checkPackedChildren(t, box, wide, exact, row)
	}
}

func checkPackedChildren(t *testing.T, box, wide, exact compose.Box, row bool) {
	t.Helper()
	parts := box.Children()
	if len(parts) != 3 || parts[2].Box != exact {
		t.Fatalf("expected two children and spacer, got %v", parts)
	}
	if children := parts[0].Box.Children(); len(children) != 1 || children[0].Box != wide {
		t.Fatal("original overflowing child not retained")
	}
	info, _ := box.Info()
	if row {
		if info.Width != 200 || info.Height != 15 || parts[2].X != 92.5 {
			t.Errorf("unexpected horizontal packing: %+v, %v", info, parts)
		}
	} else if info.Width != 107.5 || info.Height != 37 || parts[2].Y != 22 {
		t.Errorf("unexpected vertical packing: %+v, %v", info, parts)
	}
}

func TestLayoutAtValidation(t *testing.T) {
	const src = `
def exposed(r): return hasattr(r, "layout_at") and "layout_at" in dir(r)
def layout(r, item): return r.layout_at(item, px(10))
def bad_width(r, i):
    widths = (1, px(0), px(-1), px(1e-60), px(1e40))
    return r.layout_at(r.items[0], widths[i])
`
	mod, err := tysestar.NewRuntime(tysestar.Config{}).Eval(t.Context(), "layout.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	items := formatterInputs(t)
	service := new(recordingLayout)
	m, measure, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: items, Services: service}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	c, trial, err := formatter.NewComposeRequest(compose.ComposeRequest{Items: items, Services: service, ContentWidth: 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got, err := mod.Call(t.Context(), "exposed", measure); err != nil || got != starlark.False {
		t.Fatalf("measurement exposed layout: %v, %v", got, err)
	}
	if got, err := mod.Call(t.Context(), "exposed", trial); err != nil || got != starlark.True {
		t.Fatalf("composition missing layout: %v, %v", got, err)
	}
	for _, v := range []starlark.Value{starlark.None, m.Items()[0]} {
		if _, err := mod.Call(t.Context(), "layout", trial, v); err == nil {
			t.Errorf("accepted item %v", v)
		}
	}
	for i := range 5 {
		if _, err := mod.Call(t.Context(), "bad_width", trial, starlark.MakeInt(i)); err == nil {
			t.Errorf("accepted invalid width at index %d", i)
		}
	}
	if len(service.layouts) != 0 {
		t.Fatal("invalid arguments reached native layout")
	}
}
