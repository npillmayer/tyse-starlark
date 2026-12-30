package formatter

import (
	"math"
	"testing"
)

func TestExtent(t *testing.T) {
	const tiny = math.SmallestNonzeroFloat32
	const largest = math.MaxFloat32
	up := math.Nextafter32(1, 2)
	for _, tc := range []struct{ first, gap, second, want float32 }{
		{0, 0, 0, 0}, {76.640625, 12, 112.12890625, 200.76953125},
		{1, tiny, 0, up}, {0.5, tiny, 0.5, up}, {tiny, tiny, tiny, 3 * tiny},
		{1, (up - 1) / 2, (up - 1) / 2, up}, {largest, 0, 0, largest},
		{largest, tiny, 0, float32(math.Inf(1))},
	} {
		if got := extent(tc.first, tc.gap, tc.second); got != tc.want {
			t.Errorf("extent(%g, %g, %g) = %g, want %g", tc.first, tc.gap, tc.second, got, tc.want)
		}
	}
}

func TestRemaining(t *testing.T) {
	const tiny = math.SmallestNonzeroFloat32
	const largest = math.MaxFloat32
	below := math.Nextafter32(1, 0)
	for _, tc := range []struct{ total, first, gap, want float32 }{
		{360, 76.640625, 12, 271.359375}, {12, 10, 2, 0}, {12, 10, 3, 0},
		{1, 0, tiny, below}, {1, below, tiny, math.Nextafter32(1-below, 0)},
		{1, tiny, below, math.Nextafter32(1-below, 0)}, {3 * tiny, tiny, tiny, tiny},
		{largest, 0, tiny, math.Nextafter32(largest, 0)},
	} {
		if got := remaining(tc.total, tc.first, tc.gap); got != tc.want {
			t.Errorf("remaining(%g, %g, %g) = %g, want %g", tc.total, tc.first, tc.gap, got, tc.want)
		}
	}
}
