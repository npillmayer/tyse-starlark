# Working with Starlark lengths

Use `dimen` inside `tyse-starlark` when a Go binding accepts or returns
a physical length. Scripts evaluated by [`tysestar.Runtime`](../../README.md#absolute-lengths)
already have `mm`, `cm`, `inch`, `bp` and `px`. Each constructor returns
the same immutable `Length`. A unit attribute such as `.mm` returns a number.

## Evaluate a length expression

This example gives a trusted expression just the unit constructors.
A one-inch track with a 12-point inset on each side leaves 64 CSS pixels.

```go
package example

import (
    "fmt"

    "github.com/npillmayer/tyse-starlark/internal/dimen"
    "go.starlark.net/starlark"
    "go.starlark.net/syntax"
)

func Example() {
    value, err := starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{},
        "track.star", "inch(1) - 2 * bp(12)", dimen.Builtins())
    if err != nil {
        panic(err)
    }
    width, ok := value.(dimen.Length)
    if !ok {
        panic("expected a length")
    }
    fmt.Println(width.Pixels())
    // Output: 64
}
```

Use `FromPixels` for the reverse conversion. It rejects NaN and infinity.
The zero value is `px(0)`. Signed values are valid for arithmetic, and
comparison and hashing use the exact float64 pixel value. One inch equals
96 CSS pixels or 72 big points.

Before passing a dimension to layout, check its sign and range. A width
that must be positive must still be positive after conversion to float32.
For example, see [`layout_at`](../formatter/compose.go).

Run `go test ./internal/dimen -count=1` from the module root to check
[unit conversion](length_test.go) and [arithmetic](arithmetic_test.go).
