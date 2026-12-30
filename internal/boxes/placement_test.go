package boxes

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
)

func placedBox(t *testing.T, child compose.Box, width float32) compose.Box {
	t.Helper()
	value, err := WrapAtWidth(child, width)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unwrap(value)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWrapAtWidth(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height float32
	}{
		{"matching", 80, 15},
		{"narrower", 50, 15},
		{"wider", 120, 15},
		{"empty", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const assigned = 80
			child, err := compose.EmptyBox(tc.width, tc.height)
			if err != nil {
				t.Fatal(err)
			}
			got := placedBox(t, child, assigned)
			info, ok := got.Info()
			if !ok || info.Width != assigned || info.Height != tc.height {
				t.Fatalf("unexpected allocation: %+v", info)
			}
			if tc.width == assigned {
				if got != child {
					t.Error("matching allocation lost child identity")
				}
				return
			}
			parts := got.Children()
			if len(parts) != 1 || parts[0] != (compose.Placement{Box: child}) {
				t.Fatalf("expected original child at origin, got %+v", parts)
			}
		})
	}
}

func TestAssignedAdvanceRetainsOverflow(t *testing.T) {
	wide, err := compose.EmptyBox(120, 15)
	if err != nil {
		t.Fatal(err)
	}
	placed := placedBox(t, wide, 80)
	next, err := compose.HSpace(10)
	if err != nil {
		t.Fatal(err)
	}
	row, err := compose.HBox(placed, next)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := row.Info()
	original, _ := wide.Info()
	if info.Width != 90 || row.Children()[1].X != 80 {
		t.Fatalf("row advanced by child width instead of assigned width: %+v", info)
	}
	if info.AllocationBounds != original.AllocationBounds {
		t.Errorf("lost overflow: got %+v, want %+v", info.AllocationBounds, original.AllocationBounds)
	}
}

func TestWrapAtWidthRejectsInvalidInputs(t *testing.T) {
	if v, err := WrapAtWidth(compose.Box{}, 10); v != nil || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
		t.Fatalf("invalid child: %v, %v", v, err)
	}
	child, err := compose.EmptyBox(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		if v, err := WrapAtWidth(child, width); v != nil || !errors.Is(err, compose.ErrInvalidRequest) {
			t.Errorf("width %g: %v, %v", width, v, err)
		}
	}
}
