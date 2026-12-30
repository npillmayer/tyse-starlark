# tyse-starlark

`tysestar` embeds Starlark for TySE extensions. The host supplies source
bytes and a diagnostic filename. `load()` is disabled. See the
[executable greeting example](runtime_test.go).

```go
rt := tysestar.NewRuntime(tysestar.Config{
    MaxSteps: 100_000,
    Print:    func(msg string) { log.Print(msg) },
})
mod, err := rt.Eval(ctx, "greeting.star", src)
if err != nil {
    return err
}
result, err := mod.Call(ctx, "greet", starlark.String("World"))
```

Each evaluation creates an isolated module with frozen globals. Every `Eval`
and `Call` starts with a fresh thread and the full step budget. The default
`Config{}` has no step limit and discards `print` output. A supplied print sink
runs synchronously and must handle concurrent calls if the host uses them.

Use `errors.Is` to detect `context.Canceled`, `context.DeadlineExceeded`,
`tysestar.ErrStepLimit` or `tysestar.ErrLookup` (missing or non-callable name).
Execution errors include the script traceback. Use `errors.As` to recover the
underlying `*starlark.EvalError`.

Use trusted scripts: interpreter steps do not limit memory or compilation time,
and cancellation cannot interrupt a synchronous Go function.

## Absolute lengths

`mm`, `cm`, `inch`, `bp` (big points) and `px` (CSS pixels) construct the same
immutable `Length` type. Read the corresponding attribute to get a number:

```python
page_width = mm(210)
width_cm = page_width.cm
points = inch(1).bp                 # 72.0
pixels = bp(12).px                  # 16.0
label = {inch(1): "one inch"}[px(96)]
```

Constructors accept signed integers and floats. Values are stored as finite
64-bit floating-point CSS pixels (96 px = 1 inch = 25.4 mm). Inputs outside
that range are rejected. Zero is false, including negative zero; all other
lengths are true. Ordering, equality and dictionary keys use the exact stored
value. Allow for rounding when checking converted measurements.

Add or subtract lengths in any supported units, negate them, multiply by a
scalar in either order, or divide by a scalar. Dividing two lengths returns a
dimensionless float. See the [executable measurements example](example_test.go).

```python
column = (mm(210) - 2 * mm(20) - mm(5)) / 2
width_mm = column.mm                # approximately 82.5
ratio = inch(1) / bp(36)            # 2.0
```

Bare numbers cannot be added to lengths. Length products, scalar divided by
length, floor division and modulo are unsupported. Division by zero, non-finite
scalars and overflow raise evaluation errors.

## Finished boxes and spacers

The `compose` namespace creates finished, immutable boxes. They reserve space
without painting anything. All dimensions must be nonnegative `Length` values
within the layout engine's `float32` range, not bare numbers.

```python
def spacer():
    return compose.hspace(inch(1))    # 96 × 0 CSS pixels

vertical = compose.vspace(height=mm(4))  # zero width
panel = compose.empty_box(width=mm(80), height=vertical.height)
```

Read `box.width`, `box.height` and `box.baseline` as lengths. An absent baseline
is `None`, distinct from `px(0)`. Measurements reflect layout precision. To
recover a native `compose.Box` in Go, pass a successful `Module.Call` result to
`box, err := tysestar.AsBox(result)` and check the error before using `box.Info()`.

### Packing boxes

`compose.hbox(*boxes)` packs boxes left to right with their tops aligned.
`compose.vbox(*boxes)` packs them top to bottom with their left edges aligned.
Both accept positional boxes in order and preserve nested groups. Use `*items`
to unpack a list. A gap must be a spacer box, not a bare length.

```python
def spaced_pair(left, right, gap):
    return compose.hbox(left, compose.hspace(gap), right)
```

The [complete script](testdata/spaced_pair.star) combines two boxes with a
5 mm gap. The [Go example](example_test.go) embeds the script, calls `example()`
and extracts a native box measuring approximately 55 × 15 mm. Run it with
`go test . -run '^ExampleAsBox$' -v`. This checks allocation, not PDF rendering.

## Borrowed formatter inputs (internal)

A `Box` is a finished allocation. A `Content` handle identifies one input
that the host lends to a script for a single call. Two slots have distinct
identities even if they refer to the same native input. A later call cannot
reuse an earlier handle.

The [interpreter tests](content_test.go) pass an ordered tuple of handles to
Starlark and recover the exact native input selected by the script. Returning
`Content` is a test of the [binding](internal/formatter/scope.go), not a
formatter return type. There is no public constructor or request adapter yet.
The next step is to let a formatter measure its inputs during the call.

## Development

Use Go 1.27.4 or newer. The local replacements in [go.mod](go.mod) expect
sibling checkouts of `tyse-api`, `arithm`, `cords`, `css-box-layout`, `khipu`,
`opentype`, `pagelayout`, `schuko`, `tree`, `typography`, `uax` and `w3c-dom`.
The composition tests need no fonts, page templates or TySE executable.

From the module root:

```sh
go test ./... -run Example -v
go test ./...
go test -race ./...
go vet ./...
```
