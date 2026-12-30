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

## Intrinsic widths

`compose.widths(min_content, max_content)` constructs an immutable
`IntrinsicWidths` value. The minimum describes how narrow the content can
become using available breaks. The maximum describes its natural width
without soft wrapping. Neither is the final width of a laid-out box.

```python
bounds = compose.widths(bp(36), inch(1))
minimum = bounds.min_content  # px(48)
maximum = bounds.max_content  # px(96)
```

Both arguments must be finite, nonnegative `Length` values in float32
range. Equal bounds, including two zeros, are valid. The constructor checks
ordering before rounding to layout precision. Attributes are read-only;
equality compares the stored pair. Calculate with the lengths, not the pair.

## Measuring borrowed content (internal)

The [measurement adapter](formatter.go) calls `intrinsic(r)` with a fresh
`MeasureRequest` for each trial. The host supplies two prepared inputs.
This is an internal callback, not a script-loading option in the TySE CLI.

| Expression | Meaning |
| --- | --- |
| `r.width` | Containing width for this trial, as a `Length`. Zero is valid. A later layout offer may differ. |
| `r.items` | Tuple of opaque `Content` handles in source order. |
| `r.params.gap` | Read-only gap for this occurrence, as a `Length`. |
| `r.intrinsic(item)` | Measure one of these inputs at `r.width` and return `IntrinsicWidths`. Repeated calls do not consume the input. |

A `Content` handle identifies one input slot, not a finished `Box`. Two
slots remain distinct even if they refer to the same native input. Scripts
cannot construct or inspect handles, change the offer or lay out a child
in this callback. The request, handles and saved methods expire on return,
even on failure. Measured width pairs remain ordinary values.

### Run the stack example

The [complete script](testdata/stack.star) reports the widths of a vertical
stack. Each bound is the larger of the two child bounds. The gap contributes
height, not width.

```python
def intrinsic(r):
    label, description = r.items
    a = r.intrinsic(label)
    b = r.intrinsic(description)
    return compose.widths(max(a.min_content, b.min_content),
                          max(a.max_content, b.max_content))
```

The [dispatch test](formatter_test.go) embeds this file and calls it through
`compose.Execution` with fixed inputs of 76 and 112 CSS pixels. Both result
bounds must be 112 px. No fonts are needed.

```sh
go test . -run '^TestStackMeasurementDispatch$' -v -count=1
```

Return an `IntrinsicWidths` pair, not a tuple, `Content` or `Box`. Missing
or non-callable exports match `tysestar.ErrLookup`. Invalid return values
match `compose.ErrInvalidExtensionOutput`. A native measurement failure
aborts the trial. The adapter preserves the native cause alongside the
script traceback so Go callers can use `errors.Is` and `errors.As`.

### Reproduce the typography checks

The [typography test](typography_test.go) uses two optional Gentium Plus
fixtures, relative to the module root:

- `../opentype/testdata/fonts/GentiumPlus-R.ttf`
- `../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf`

```sh
go test . -run '^TestLabelledTypography$' -v -count=1
```

Check for `PASS` rather than `SKIP`: the test skips if either file is
missing. With 20 px text and a 12 px gap, the script compares each child's
measurements with native results and selects the following arrangements:

| Offer | Label | Weight | Expected arrangement |
| ---: | --- | ---: | --- |
| 360 px | Requires | 700 | Row |
| 360 px | Operating system | 700 | Stack |
| 220 px | Requires | 400 | Row |
| 220 px | Requires | 700 | Stack |

At 220 px the regular label measures about 71.36 px and the bold label
76.64 px. Only the regular label fits the one-third limit. These fixtures
check measurement and policy away from rounding boundaries, not child
placement, pagination or PDF output.

## Development

Use Go 1.27.4 or newer. The local replacements in [go.mod](go.mod) expect
sibling checkouts of `tyse-api`, `arithm`, `cords`, `css-box-layout`, `khipu`,
`opentype`, `pagelayout`, `schuko`, `tree`, `typography`, `uax` and `w3c-dom`.
Only the optional typography check needs fonts. No test needs page templates
or the TySE executable.

From the module root:

```sh
go test ./... -run Example -v
go test ./...
go test -race ./...
go vet ./...
```
