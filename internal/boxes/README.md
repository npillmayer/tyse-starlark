# Packing and recovering finished boxes

Use `boxes` inside `tyse-starlark` to expose finished native allocations
to scripts. Applications can use [`tysestar.AsBox`](../../README.md#finished-boxes-and-spacers)
on the result of a module call. The public runtime installs the `compose`
namespace for them.

## Pack two boxes with a gap

For a focused binding test, install the unit constructors and just the
box operations. The two boxes below have widths of 20 and 30 CSS pixels.
The gap adds four pixels and the taller child determines the row height.

```go
package example

import (
    "fmt"

    "github.com/npillmayer/tyse-starlark/internal/boxes"
    "github.com/npillmayer/tyse-starlark/internal/dimen"
    "go.starlark.net/starlark"
    "go.starlark.net/starlarkstruct"
    "go.starlark.net/syntax"
)

func Example() {
    env := dimen.Builtins()
    env["compose"] = &starlarkstruct.Module{Name: "compose", Members: boxes.Builtins()}
    expr := `compose.hbox(compose.empty_box(px(20), px(8)),
        compose.hspace(px(4)), compose.empty_box(px(30), px(12)))`
    value, err := starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{},
        "row.star", expr, env)
    if err != nil {
        panic(err)
    }
    row, err := boxes.Unwrap(value)
    if err != nil {
        panic(err)
    }
    info, _ := row.Info()
    fmt.Println(info.Width, info.Height)
    // Output: 54 12
}
```

Use `compose.vbox` and `compose.vspace` to stack children. Both packers
accept positional boxes in order. Dimensions must be nonnegative lengths
in float32 range. A missing baseline appears as `None`.

## Keep a child at its assigned width

When implementing `r.layout_at`, pass the issued child and its positive
track width in CSS pixels to `WrapAtWidth`. If the widths differ, the
wrapper advances by the assigned width and retains the original child at
the origin. Overflow remains visible to the fitter. Rebuilding an empty
box from the child's metrics would lose its content and identity.

Run `go test ./internal/boxes -count=1` from the module root for
[constructor](box_test.go) and [placement](placement_test.go) examples.
