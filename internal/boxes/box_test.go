package boxes

import (
	"maps"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func evalBox(expr string) (starlark.Value, error) {
	env := dimen.Builtins()
	maps.Copy(env, Builtins())
	return starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{}, "box.star", expr, env)
}

func TestConstructors(t *testing.T) {
	empty, err := compose.EmptyBox(16, 48)
	if err != nil {
		t.Fatal(err)
	}
	h, err := compose.HSpace(96)
	if err != nil {
		t.Fatal(err)
	}
	v, err := compose.VSpace(12.5)
	if err != nil {
		t.Fatal(err)
	}
	for expr, want := range map[string]compose.Box{
		`empty_box(height=inch(0.5), width=bp(12))`: empty,
		`hspace(inch(1))`:         h,
		`vspace(height=px(12.5))`: v,
	} {
		t.Run(expr, func(t *testing.T) {
			val, err := evalBox(expr)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Unwrap(val)
			if err != nil {
				t.Fatal(err)
			}
			info, ok := got.Info()
			expected, _ := want.Info()
			if !ok || info != expected {
				t.Errorf("got %+v, want %+v", info, expected)
			}
		})
	}
}

func TestBaseline(t *testing.T) {
	for _, tc := range []struct {
		baseline compose.OptionalBaseline
		want     starlark.Value
	}{
		{compose.OptionalBaseline{}, starlark.None},
		{compose.OptionalBaseline{Present: true}, dimen.Length{}},
	} {
		b, err := wrap(compose.Compose(compose.CompositionSpec{Width: 10, Height: 20, Baseline: tc.baseline}))
		if err != nil {
			t.Fatal(err)
		}
		got, err := b.(starlark.HasAttrs).Attr("baseline")
		if err != nil || got != tc.want {
			t.Errorf("baseline %+v: got %v, %v; want %v", tc.baseline, got, err, tc.want)
		}
	}
}

func TestInvalidDimensions(t *testing.T) {
	for expr, want := range map[string]string{
		`empty_box(1, px(0))`: "Length", `empty_box(px(1), None)`: "Length",
		`hspace(1.0)`: "Length", `vspace(px(-1))`: "nonnegative",
		`empty_box(px(1), px(-1e-100))`: "nonnegative", `hspace(px(1e40))`: "range",
		`vspace(width=mm(1))`: "width",
	} {
		_, err := evalBox(expr)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error containing %q", expr, err, want)
		}
	}
}
