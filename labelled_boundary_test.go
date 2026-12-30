package tysestar

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

// Exercise the same exact reference values through measurement and packing.
func labelledBoundaries() []labelledCase {
	below := func(x float32) float32 { return math.Nextafter32(x, 0) }
	above := func(x float32) float32 { return math.Nextafter32(x, math.MaxFloat32) }
	const tiny = math.SmallestNonzeroFloat32
	const rounded = 3 + 4*0x1p-22
	w := labelledWidths
	label, short, long := w(5, 20), w(25, 75), w(70, 120)
	return []labelledCase{
		{"third-prev", below(60), 10, label, short, short, false, [2]float32{below(60), below(60)}},
		{"third-next", above(60), 10, label, short, w(55, 105), true, [2]float32{20, above(above(30))}},
		{"minimum-prev", below(100), 10, label, long, long, false, [2]float32{below(100), below(100)}},
		{"minimum-next", above(100), 10, label, long, w(100, 150), true, [2]float32{20, above(70)}},
		// Narrowing the product 3 * natural before comparison would admit a row.
		{"rounded-third", rounded, 0, w(1, 1+3*0x1p-23), w(1, 2), w(1, 2), false, [2]float32{rounded, rounded}},
		{"zero-natural", 60, 0, w(0, 0), short, short, false, [2]float32{60, 60}},
		{"zero-remainder", 60, 40, label, w(0, 15), label, false, [2]float32{60, 60}},
		{"tiny-remainder", 64, below(48), w(8, 16), w(0, 0), w(below(64), below(64)), true, [2]float32{16, 0x1p-18}},
		{"tiny-gap", 128, tiny, w(16, 32), w(64, 128), w(above(96), above(160)), true, [2]float32{32, below(96)}},
		{"tiny-gap-at-limit", 96, tiny, w(16, 32), w(64, 128), w(64, 128), false, [2]float32{96, 96}},
		{"exact-sum", 8, 0x1p-24, w(1, 1), w(0x1p-24, 1), w(above(1), above(2)), true, [2]float32{1, below(7)}},
	}
}

func TestLabelledInvalidRequest(t *testing.T) {
	mod := formatterModule(t, labelledScript)
	for _, gap := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		t.Run(fmt.Sprintf("gap-%g", gap), func(t *testing.T) {
			exec, pair, p := (labelledCase{gap: gap}).bind(t, mod)
			req := layout.ContainerRequest{Width: 60}
			if got, err := exec.Intrinsic(t.Context(), pair, req); got != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidRequest) {
				t.Fatalf("measurement: %+v, %v", got, err)
			}
			if box, err := exec.Compose(t.Context(), pair, req); box.Valid() || !errors.Is(err, compose.ErrInvalidRequest) {
				t.Fatalf("composition: %v, %v", box, err)
			}
			if len(p.measured)+len(p.laidOut) != 0 {
				t.Fatal("invalid gap reached child services")
			}
		})
	}
	t.Run("zero-width", func(t *testing.T) {
		exec, pair, p := (labelledCase{}).bind(t, mod)
		box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{})
		if box.Valid() || !errors.Is(err, compose.ErrInvalidRequest) || len(p.measured)+len(p.laidOut) != 0 {
			t.Fatalf("zero composition width: %v, %v", box, err)
		}
	})
}

func TestLabelledExtentOverflow(t *testing.T) {
	c := labelledCase{gap: 10, label: labelledWidths(5, 20), description: labelledWidths(1, math.MaxFloat32)}
	exec, pair, p := c.bind(t, formatterModule(t, labelledScript))
	req := layout.ContainerRequest{Width: 360}
	bounds, measureErr := exec.Intrinsic(t.Context(), pair, req)
	box, composeErr := exec.Compose(t.Context(), pair, req)
	if bounds != (layout.IntrinsicWidths{}) || box.Valid() || len(p.laidOut) != 0 {
		t.Fatal("overflow published a result or reached layout")
	}
	for _, err := range []error{measureErr, composeErr} {
		var eval *starlark.EvalError
		if !errors.Is(err, compose.ErrInvalidExtensionOutput) || !errors.As(err, &eval) || !strings.Contains(eval.Backtrace(), "compose.extent") {
			t.Errorf("expected invalid output and extent traceback, got %v", err)
		}
	}
}

func TestLabelledPackedWidth(t *testing.T) {
	// The complete sum fits, but the first advance plus the gap rounds up
	// before the description is added, widening the row by one float32 step.
	c := labelledCase{gap: math.Nextafter32(200, 201), label: labelledWidths(76, 76), description: labelledWidths(1, 124)}
	exec, pair, p := c.bind(t, formatterModule(t, labelledScript))
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 400})
	widened := fmt.Sprint(math.Nextafter32(400, 401))
	if box.Valid() || !errors.Is(err, compose.ErrInvalidExtensionOutput) || !strings.Contains(err.Error(), widened) {
		t.Fatalf("expected rejection of %s px row: %v, %v", widened, box, err)
	}
	want := []labelledCall{{p.inputs[0], 76}, {p.inputs[1], 124 - 0x1p-16}}
	if !slices.Equal(p.laidOut, want) {
		t.Fatalf("layouts %v, want %v", p.laidOut, want)
	}
	// Both children were laid out before rejection. Retry the same inputs
	// at a width that selects a stack instead of the inexact row.
	p.laidOut = nil
	box, err = exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 220})
	want = []labelledCall{{p.inputs[0], 220}, {p.inputs[1], 220}}
	if info, ok := box.Info(); err != nil || !ok || info.Width != 220 || !slices.Equal(p.laidOut, want) {
		t.Fatalf("retry: %+v, layouts %v, %v", info, p.laidOut, err)
	}
}
