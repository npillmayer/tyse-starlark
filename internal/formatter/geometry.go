package formatter

import (
	"fmt"
	"math"
	"slices"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// Geometry uses the same float32 advances as native layout. Narrow each
// length once at the boundary, leaving ordinary Length arithmetic unchanged.
func geometry(name, a, b, c string, op func(float32, float32, float32) float32) *starlark.Builtin {
	return starlark.NewBuiltin(name, func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var x, y, z dimen.Length
		if err := starlark.UnpackArgs(name, args, kwargs, a, &x, b, &y, c, &z); err != nil {
			return nil, err
		}
		for _, length := range [...]dimen.Length{x, y, z} {
			if px := length.Pixels(); !(0 <= px && px <= math.MaxFloat32) {
				return nil, fmt.Errorf("%s: expected a nonnegative length in float32 range, got %s", name, length)
			}
		}
		width := op(float32(x.Pixels()), float32(y.Pixels()), float32(z.Pixels()))
		if width > math.MaxFloat32 {
			return nil, fmt.Errorf("%s: combined width exceeds float32 range: %w", name, compose.ErrInvalidExtensionOutput)
		}
		return dimen.FromPixels(float64(width))
	})
}

// extent rounds the whole sum outward. Checking the residual also detects
// gaps too small to affect the float64 sum. Overflow denotes an impossible fit.
func extent(first, gap, second float32) float32 {
	terms := [...]float64{float64(first), float64(gap), float64(second)}
	slices.Sort(terms[:])
	small, middle, large := terms[0], terms[1], terms[2]
	width := float32(large + middle + small)
	if float64(width)-large-middle < small {
		width = math.Nextafter32(width, float32(math.Inf(1)))
	}
	return width
}

// remaining subtracts the larger advance first to preserve small differences.
// Round inward if the candidate would overfill the offer, even by a tiny gap.
func remaining(total, first, gap float32) float32 {
	large, small := max(first, gap), min(first, gap)
	width := float32(max(0, float64(total)-float64(large)-float64(small)))
	if width > 0 && extent(first, gap, width) > total {
		width = math.Nextafter32(width, 0)
	}
	return width
}
