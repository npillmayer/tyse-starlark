package dimen_test

import (
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func eval(t *testing.T, expr string) starlark.Value {
	t.Helper()
	v, err := starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{}, "length.star", expr, dimen.Builtins())
	if err != nil {
		t.Fatalf("%s: %v", expr, err)
	}
	return v
}

func TestUnits(t *testing.T) {
	for expr, want := range map[string]float64{
		"inch(1).bp": 72, "bp(12).px": 16, "px(96).inch": 1,
		"mm(-12.7).px": -48, "cm(value=2.54).px": 96,
		"inch(1).mm": 25.4, "mm(15).cm": 1.5,
	} {
		got := eval(t, expr).(starlark.Float)
		if math.Abs(float64(got)-want) > 1e-12 {
			t.Errorf("%s = %v, want %g", expr, got, want)
		}
	}
}

func TestLengthSemantics(t *testing.T) {
	for _, expr := range []string{
		`type(mm(0)) == "Length"`, `str(bp(12)) == "px(16)"`,
		`not px(0) and bool(mm(-1))`, `mm(-1) < px(0) and inch(1) >= bp(72)`,
		`px(1) != px(1.0000000000000002)`, `px(1) != 1`,
		`{inch(1): True}[px(96)]`, `{mm(-0.0): True}[bp(0)]`,
		`not hasattr(inch(1), "pt")`,
	} {
		if got := eval(t, expr); got != starlark.True {
			t.Errorf("%s = %v", expr, got)
		}
	}
}

func TestInvalidLengths(t *testing.T) {
	for _, expr := range []string{`mm()`, `cm(1, 2)`, `px(True)`, `inch("1")`, `bp(None)`,
		`mm(px(1))`, `px(float("nan"))`, `bp(float("-inf"))`, `inch(1e308)`,
		`px(1` + strings.Repeat("0", 310) + `)`, `px(1) < 2`} {
		_, err := starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{}, "invalid.star", expr, dimen.Builtins())
		if err == nil {
			t.Errorf("accepted %s", expr)
		}
	}
}

func TestFromPixels(t *testing.T) {
	for _, n := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		if _, err := dimen.FromPixels(n); err == nil {
			t.Errorf("accepted %v", n)
		}
	}
	const n = 1.0000000000000002
	l, err := dimen.FromPixels(n)
	if err != nil || l.Pixels() != n {
		t.Fatalf("FromPixels: %v, %v", l, err)
	}
}
