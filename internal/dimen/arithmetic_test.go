package dimen_test

import (
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func TestLengthArithmetic(t *testing.T) {
	for expr, want := range map[string]float64{
		`-bp(12)`:                           -16,
		`inch(1) + bp(6)`:                   104,
		`px(8) - inch(1)`:                   -88,
		`px(-3) * 2`:                        -6,
		`-2 * px(-3)`:                       6,
		`px(3) * 0.5`:                       1.5,
		`0.5 * inch(1)`:                     48,
		`px(3) / 2`:                         1.5,
		`bp(12) / -0.5`:                     -32,
		`px(1e-300) / 1e-300`:               1,
		`px(1) + px(2.220446049250313e-16)`: math.Nextafter(1, 2),
	} {
		got := eval(t, expr).(dimen.Length)
		if got.Pixels() != want {
			t.Errorf("%s = %v, want %g px", expr, got, want)
		}
	}
}

func TestLengthRatios(t *testing.T) {
	for expr, want := range map[string]starlark.Float{
		`inch(1) / bp(36)`: 2,
		`px(-1) / px(4)`:   -0.25,
		`px(0) / mm(2)`:    0,
	} {
		if got := eval(t, expr); got != want {
			t.Errorf("%s = %v (%s), want float %v", expr, got, got.Type(), want)
		}
	}
}

func TestInvalidArithmetic(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{`px(1) + 1`, "Length"}, {`1 - px(2)`, "Length"},
		{`px(2) * mm(1)`, "Length"}, {`1 / mm(1)`, "Length"},
		{`px(1) * True`, "Length"}, {`px(2) // 2`, "Length"}, {`px(1) % 2`, "Length"},
		{`px(1) / 0`, "zero"}, {`px(0) / -0.0`, "zero"}, {`px(1) / mm(0)`, "zero"},
		{`px(1e308) + px(1e308)`, "finite"}, {`px(-1e308) - px(1e308)`, "finite"},
		{`px(1e308) * 10`, "finite"}, {`px(1e308) / 1e-300`, "finite"},
		{`px(1e308) / px(1e-300)`, "finite"}, {`px(1) / float("inf")`, "finite"},
		{`float("nan") * px(1)`, "finite"},
	} {
		_, err := starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{}, "invalid.star", tc.expr, dimen.Builtins())
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want error containing %q", tc.expr, err, tc.want)
		}
	}
}
