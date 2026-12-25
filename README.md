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

## Development

From the module root, with Go 1.27.4 or newer:

```sh
go test ./... -run Example -v
go test ./...
go vet ./...
```
