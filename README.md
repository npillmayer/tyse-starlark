# tyse-starlark

Import `github.com/npillmayer/tyse-starlark` as `tysestar` to run trusted
scripts in Go. The host supplies the source bytes and a diagnostic filename.
`load()` is disabled.

| Task | Entry point |
| --- | --- |
| Evaluate a module and call a function | [`Runtime.Eval` and `Module.Call`](#call-a-script-from-go) |
| Recover a finished layout box | [`AsBox`](#finished-boxes-and-spacers) |
| Bind named roles to authored content | [`Module.BlockFormatter`](#named-block-formatters) |
| Bind lengths for each occurrence | [`Module.BlockFormatterPlan`](#named-length-parameters) |
| Lay out a pair with a host-supplied gap | [`Module.TwoBlockFormatter`](#two-block-formatters) |

## Call a script from Go

With the [sibling modules](#development) in place, run the
[greeting example](runtime_test.go) from the module root with
`go test . -run '^ExampleModule_Call$' -count=1 -v`. To try the shorter
example below, save it in a new `example/greeting_test.go` under the
module root and run `go test ./example -v`.

```go
package example

import (
    "context"
    "fmt"

    "github.com/npillmayer/tyse-starlark"
    "go.starlark.net/starlark"
)

func Example() {
    ctx := context.Background()
    rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
    src := []byte(`def greet(name): return "Hello, " + name`)
    mod, err := rt.Eval(ctx, "greeting.star", src)
    if err != nil {
        panic(err)
    }
    result, err := mod.Call(ctx, "greet", starlark.String("World"))
    if err != nil {
        panic(err)
    }
    fmt.Println(result)
    // Output: "Hello, World"
}
```

Each evaluation creates an isolated module with frozen globals. Every `Eval`
and `Call` starts with a fresh thread and the full step budget. The default
`Config{}` has no step limit and discards `print` output. A supplied print sink
runs synchronously and must handle concurrent calls if the host uses them.

Use `errors.Is` to detect `context.Canceled`, `context.DeadlineExceeded`,
`tysestar.ErrStepLimit` or `tysestar.ErrLookup` (missing or non-callable name).
Execution errors include the script traceback. Use `errors.As` to recover the
underlying `*starlark.EvalError`.

The step budget does not limit memory or compilation time, and cancellation
cannot interrupt a synchronous Go function.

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

## Named block formatters

The [executable example](example_blocks_test.go) uses one
[stack script](testdata/entries.star) for two HTML sections. At a width
of 240 px the first stack contains one 20 px line and the second contains
two. Its small line fitter lets the example run without font files.

```sh
GOWORK=off go test -mod=readonly . -run '^ExampleModule_BlockFormatter$' -count=1 -v
```

Set a positive `Config.MaxSteps` before evaluating the module. Call
[`Module.BlockFormatter()`](blocks.go) on the result and supply the
returned `extensions.FormatterFactory` as `extensions.Definition.Formatter`.
The method rejects a module evaluated with the unlimited default.

Export `intrinsic(r)`, `compose_box(r)` and a nonempty tuple such as
`inputs = (blocks.one("body"), blocks.optional("note"))`. The
[extension service](../tyse-api/extensions/README.md) binds the roles
in order for each occurrence. Each callback receives fresh handles. Within
that callback, `r.items` and the read-only `r.args` refer to the same
handles. Here `r.args.body == r.items[0]`.

| Declaration | Value of the named argument |
| --- | --- |
| `blocks.one("body")` | One handle |
| `blocks.optional("note")` | One handle if present, otherwise `None` |
| `blocks.one_or_more("entries")` | A nonempty tuple, even for one entry |
| `blocks.zero_or_more("entries")` | A tuple, possibly empty |

Only the last role may be optional or repeated. Use unique names matching
`[a-z][a-z0-9_]*` and avoid Starlark keywords. An empty paragraph still
has a handle and needs a layout. The [callback contract](#callback-contract)
applies to all formatter entry points.
If calling `NewFormatter` directly, pass slots bound to the same ordered
names and cardinalities as the factory's signature. Both callbacks reject
incompatible slots with `compose.ErrInvalidContent` before running the script.

### Named length parameters

Alongside `inputs`, a script can export a tuple of length declarations.
Here each occurrence requires an indent and defaults to a 12 px gap.

```python
length_params = (params.length("indent"), params.length("gap", default=px(12)))
```

Call `mod.BlockFormatterPlan()` once after evaluating with a positive
`Config.MaxSteps`. The plan checks both tuples and the callback exports.
Its `Signature()` describes the content roles and `Lengths()` describes
the parameters. Length names follow the role spelling rules and must be
unique within `length_params`. A role and a length may share a name.

Use [`tyse-api/length`](../tyse-api/length) to supply values by name.
Given a checked `plan`, bind one occurrence and pass the resulting
factory to `extensions.Definition.Formatter`.

```go
indent, err := length.Parse("4mm")
if err != nil {
    return err
}
factory, err := plan.BindLengths(length.Argument{Name: "indent", Value: indent})
if err != nil {
    return err
}
```

Both callbacks see `r.params.indent == mm(4)` and `r.params.gap == px(12)`.
Supplying `length.Argument{Name: "gap"}` explicitly sets the gap to zero.
An empty `BindLengths()` requests all defaults and fails for any missing
required name. Defaults must be nonnegative `Length` values in layout
range, even when overridden. The [binding tests](lengths_test.go) cover
both argument orders, concurrent reuse and full-precision conversions.

**Compatibility.** Named block formatters reserve the global
`length_params`. Rename any unrelated use before selecting an existing
script. Omission and `()` keep `r.params` absent and allow the shorter
`mod.BlockFormatter()` call. Any nonempty tuple requires the plan, even
when every parameter has a default. Use `plan.BindLengths()` to request
just those defaults. The separate two-block entry point ignores this export.

The bridge accepts typed arguments from its Go caller. In TySE,
`data-tyse-param-length--indent="4mm"` on the marked host supplies
`indent`. Every implementation selected for that markup must accept the
supplied names. See the [HTML binding rules](../tyse-api/doc/EXT-CALL-LENGTHS.md#recognising-attributes)
for the reserved prefix and literal grammar.

The [labelled formatter](testdata/labelled_lengths.star) uses the gap
between columns when a row fits and between blocks when they stack.
The [authored test](labelled_lengths_test.go) binds two entries from one
plan. At 330 px the 12 px default fits a row and the 20 px override
produces a stack. Both entries fit a row at 360 px.

### From styled HTML to a page

The [test application](authored_test.go) selects the factory for each
`section` and passes it to `Observations.Declare`. It prepares the document
once with `calls.Prefixes()`, calls `calls.Bind`, then gives the paginator
`bindings.Interiors` and `bindings.Containers()`. It can try several frames
before closing the bindings and then the preparation session.

| Script | What to look for |
| --- | --- |
| [Glossary](testdata/glossary.star) | A styled term and its definition share a row with a 3 mm gutter at 360 px and stack at 160 px. The [native comparison](glossary_test.go) checks the selected glyphs after cleanup. |
| [Entries](testdata/entries.star) | One or three ordered blocks. A Go producer adds a heading inside one entry. The heading takes no extra slot. |
| [Optional note](testdata/note.star) | A suppressed paragraph leaves the note absent. An empty paragraph still participates in layout. |

The [mixed document](mixed_test.go) uses all three scripts alongside
a Go formatter. Each section gets its own factory through the same resolver.

Use `bindings.TrialError(err)` to locate a failing formatter by its
source occurrence. The [failure cases](authored_test.go) also retry a
failed second span at a wider offer. Pagination retains earlier selected
spans for the caller. For whole-document output, wait for a successful
`Paginate`, `result.Complete()` and successful cleanup before shipout.

Run the page tests with the [Gentium Plus fixtures](#reproduce-the-typography-checks).

```sh
GOWORK=off go test -mod=readonly . -run '^Test(Authored|Glossary)' -count=1 -v
```

## Two-block formatters

For scripts that take exactly two ordered items and a host-supplied gap,
call `Module.TwoBlockFormatter` after evaluation. It ignores `inputs` and `length_params`
and uses the configured `MaxSteps`, including the unlimited default.
The factory has type
`func(gap float32) compose.ContainerFormatter`. Reuse it for
multiple occurrences, each with its own gap in CSS pixels. Each callback also
implements `compose.IntrinsicFormatter`. All entry points take scripts
supplied by the Go application.

```go
factory, err := mod.TwoBlockFormatter()
if err != nil {
    return err
}
binding := compose.FormatterBinding{Container: pair, Callback: factory(12)}
```

Register the binding with `compose.NewExecution` and close the execution
when done. The [executable examples](example_test.go) use two fixed blocks
and need no fonts. For standalone prepared text, register its layout service
as well. For an authored interior, bind the exact ordered children of the
host with `pair.BindInterior(host)`; the document fitter lends the services.

## Callback contract

Export `intrinsic(r)` returning `compose.widths(...)` and `compose_box(r)`
returning a finished `Box`. The engine may call either first, repeat trials
or resolve a different content width after measurement. Decide the arrangement
from each fresh request, not from a previous trial.

| Expression | Meaning |
| --- | --- |
| `r.width` | Containing width for measurement (zero allowed), resolved content width for composition (positive). Both are `Length` values. |
| `r.items` | Tuple of opaque `Content` handles in source order. Slots remain distinct even for the same input. |
| `r.args` | Named content roles from `inputs`. The view and its handles expire on return. |
| `r.params` | Read-only view for a nonempty `length_params` tuple. The view expires on return. Retrieved `Length` values remain usable. `TwoBlockFormatter` supplies only `r.params.gap`. |
| `r.intrinsic(item)` | Measure a supplied input at `r.width` without consuming it. Available in both callbacks. |
| `r.layout_at(item, width)` | Composition only. Request a complete native layout at a positive `Length` and return a `Box`. |

Both callbacks see the same bound distances throughout retries. Lengths
consume no entries in `r.items`. A content role and a parameter called
`gap` are accessible independently as `r.args.gap` and `r.params.gap`.
Read a length from the view during the callback. Saving the view itself
does not extend its lifetime.

Requests, handles and borrowed methods expire on return, even on failure.
Widths and finished boxes retain their values. You may discard trial layouts,
but the returned tree must contain one intact result from this trial for each
input, including empty inputs. `compose.Execution` checks coverage; a box with
the same dimensions cannot replace the original.

`layout_at` reserves the assigned width even when the child is wider or
narrower. It preserves the native child at the origin without scaling or
clipping. The host box must match `r.width` exactly. Descendants can still
overflow; the surrounding fitter decides whether the result fits.

### From a stack to a typography-dependent layout

These three scripts are local examples, not built-ins or a standard library.
Each uses the same Go factory and the same two callbacks.

The [stack](testdata/stack.star) uses the larger child requirement for each
intrinsic bound. Its vertical spacer adds height, not width:

```python
def compose_box(r):
    label, description = r.items
    top = r.layout_at(label, r.width)
    bottom = r.layout_at(description, r.width)
    return compose.vbox(top, compose.vspace(r.params.gap), bottom)
```

The [responsive formatter](testdata/responsive.star) stacks below 100 mm.
At or above 100 mm, if the offer exceeds the gap, it divides the remaining
width equally. Each track must accommodate the larger child requirement.
For 76 and 112 px blocks with a 12 px gap, the minimum is 112 px in a stack
and 236 px in a row.

The [labelled showcase](testdata/labelled.star) replaces the fixed breakpoint
and equal tracks with a decision based on measured content. Its `plan(r)`
helper measures both inputs and reserves the label's natural width (its
`max_content`, without soft wrapping). The description gets the remainder:

```python
natural = a.max_content
remaining = compose.remaining(r.width, natural, r.params.gap)
row = (natural > px(0) and 3 * natural <= r.width and
       remaining > px(0) and remaining >= b.min_content)
```

Otherwise, both blocks get the full width and the gap becomes vertical.
`intrinsic` and `compose_box` share the helper, not its result: they may run
in either order with different offers. The script chooses the arrangement;
Go typesets the paragraphs and preserves overflow even when an unbreakable
word is wider than its assigned track.

The one-third rule selects a row but does **not** set its intrinsic minimum.
With the same fixed blocks, a row needs only 76 + 12 + 112 = 200 px, yet the
script waits until 228 px to put the label beside the description:

| Offer | Arrangement | Intrinsic minimum | Finished box |
| ---: | --- | ---: | ---: |
| 220 px | Stack | 112 px | 220 × 32 px |
| 228 px | Row | 200 px | 228 × 10 px |

Run all three [executable examples](example_test.go) without fonts:

```sh
go test . -run '^ExampleModule_TwoBlockFormatter_' -v -count=1
```

### Precision and failures

Ordinary `Length` arithmetic uses float64. Layout uses float32 CSS pixels.
For nonnegative lengths in layout range, `compose.extent(first, gap, second)`
rounds the total outward. `compose.remaining(total, first, gap)` rounds the
unused width inward and clamps it at zero. `hbox` rounds after each advance.
The [glossary](testdata/glossary.star) first computes the packed origin
of the definition with `compose.extent(left, gutter, px(0))`. It uses
that origin both for the remaining width and for intrinsic bounds.
The adapter rejects a packed width that differs from the offer.

The module methods return an error matching `tysestar.ErrLookup` for a
missing required export or a non-callable callback. `BlockFormatterPlan` checks
the declarations before binding. Callback parameter mismatches surface
only when invoked. For `TwoBlockFormatter`, a negative or non-finite gap
matches `compose.ErrInvalidRequest` at invocation. Wrong
result types, unrepresentable extents and incorrect host widths match
`compose.ErrInvalidExtensionOutput`.
A native service failure aborts the trial and preserves its cause alongside
the script traceback. Use `errors.Is` and `errors.As` to inspect failures.

### Reproduce the typography checks

The [typography test](typography_test.go) uses two optional Gentium Plus
fixtures, relative to the module root:

- `../opentype/testdata/fonts/GentiumPlus-R.ttf`
- `../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf`

```sh
go test . -run '^Test(Labelled|LabelledScript|Responsive)Typography$' -v -count=1
```

Check for `PASS` rather than `SKIP`: these tests skip if either font is missing.
The [responsive test](responsive_test.go) compares native and scripted geometry,
retained paragraphs and reflow at 720, 180 and 720 px on the same inputs.

The [labelled typography tests](labelled_typography_test.go) run the complete
script with 20 px text and a 12 px gap. They compare intrinsic widths against
reference values and finished boxes against native layouts constructed from
explicit track widths on the same prepared inputs:

| Offer | Label | Weight | Expected arrangement |
| ---: | --- | ---: | --- |
| 360 px | Requires | 700 | Row |
| 360 px | Operating system | 700 | Stack |
| 220 px | Requires | 400 | Row |
| 220 px | Requires | 700 | Stack |

At 220 px the regular label measures about 71.36 px and the bold label
76.64 px. Only the regular label fits the one-third limit. The tests also check
wrapped labels, retained paragraphs, text bounds and an overflowing word.
They do not require application integration, pagination or PDF output.

## Development

For examples of extending the Go bindings, see the internal guides for
[lengths](internal/dimen/README.md), [boxes](internal/boxes/README.md) and
[formatter requests](internal/formatter/README.md). Their Go examples
belong in test files inside this module's import boundary.

Use Go 1.27.4 or newer. The local replacements in [go.mod](go.mod) expect
sibling checkouts of `tyse-api`, `arithm`, `cords`, `css-box-layout`, `khipu`,
`opentype`, `pagelayout`, `schuko`, `tree`, `typography`, `uax` and `w3c-dom`.
Typography, authored page and some integrity tests use the optional fonts.
Page tests supply their own templates. No test needs the TySE executable.

From the module root:

```sh
go test ./... -run Example -v
go test ./...
go test -race ./...
go vet ./...
```
