package tysestar_test

import (
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
)

func callBox(t *testing.T, src []byte, name string) (compose.Box, error) {
	t.Helper()
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "packing.star", src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := mod.Call(t.Context(), name)
	if err != nil {
		return compose.Box{}, err
	}
	return tysestar.AsBox(v)
}

// Compare placements recursively: matching outer dimensions alone would not
// catch reordered children, flattened groups or incorrect alignment.
func checkPacking(t *testing.T, got, want compose.Box) {
	t.Helper()
	info, ok := got.Info()
	expected, _ := want.Info()
	if !ok || info != expected {
		t.Fatalf("box metrics: got %+v, want %+v", info, expected)
	}
	children, placements := got.Children(), want.Children()
	if len(children) != len(placements) {
		t.Fatalf("got %d children, want %d", len(children), len(placements))
	}
	for i, p := range placements {
		c := children[i]
		if c.X != p.X || c.Y != p.Y {
			t.Fatalf("child %d: got (%g,%g), want (%g,%g)", i+1, c.X, c.Y, p.X, p.Y)
		}
		checkPacking(t, c.Box, p.Box)
	}
}

func TestSpacedPair(t *testing.T) {
	got, err := callBox(t, spacedPair, "example")
	if err != nil {
		t.Fatal(err)
	}
	const px = 96 / 25.4
	left, err := compose.EmptyBox(20*px, 10*px)
	if err != nil {
		t.Fatal(err)
	}
	gap, err := compose.HSpace(5 * px)
	if err != nil {
		t.Fatal(err)
	}
	right, err := compose.EmptyBox(30*px, 15*px)
	if err != nil {
		t.Fatal(err)
	}
	want, err := compose.HBox(left, gap, right)
	if err != nil {
		t.Fatal(err)
	}
	checkPacking(t, got, want)
}

func TestNestedPacking(t *testing.T) {
	const src = `def nested():
    a = compose.empty_box(px(12), px(7))
    b = compose.empty_box(px(5), px(16))
    row = compose.hbox(*[a, b])
    return compose.vbox(b, row, a)
`
	got, err := callBox(t, []byte(src), "nested")
	if err != nil {
		t.Fatal(err)
	}
	a, err := compose.EmptyBox(12, 7)
	if err != nil {
		t.Fatal(err)
	}
	b, err := compose.EmptyBox(5, 16)
	if err != nil {
		t.Fatal(err)
	}
	row, err := compose.HBox(a, b)
	if err != nil {
		t.Fatal(err)
	}
	want, err := compose.VBox(b, row, a)
	if err != nil {
		t.Fatal(err)
	}
	checkPacking(t, got, want)
}

func TestEmptyPacking(t *testing.T) {
	for name, pack := range map[string]func(...compose.Box) (compose.Box, error){"hbox": compose.HBox, "vbox": compose.VBox} {
		got, err := callBox(t, []byte("def empty(): return compose."+name+"()"), "empty")
		want, nativeErr := pack()
		if (err == nil) != (nativeErr == nil) {
			t.Fatalf("%s: script error %v, native error %v", name, err, nativeErr)
		}
		if err == nil {
			checkPacking(t, got, want)
		}
	}
}

func TestPackingDiagnostics(t *testing.T) {
	const src = `gap = compose.hspace(mm(1))
def invalid(): return compose.hbox(gap, mm(2), gap)
def keyword(): return compose.vbox(child=gap)
`
	for name, parts := range map[string][]string{
		"invalid": {"packing.star:2:", "compose.hbox", "child 2", "Length"},
		"keyword": {"packing.star:3:", "compose.vbox", "keyword", "child"},
	} {
		_, err := callBox(t, []byte(src), name)
		for _, part := range parts {
			if err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%s: want %q in %v", name, part, err)
			}
		}
	}
}
