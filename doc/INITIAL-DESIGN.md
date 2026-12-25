# Initial design: Starlark extensions for TySE

Status: agreed direction; proposed script spelling and numeric conventions.
See the [implementation plan](INITIAL-DESIGN-PLAN.md) for milestones and tests.

## First use case

An extension author can write a reusable Starlark function that combines finished
boxes and inspects the result. A Go host can call it without starting a publication
job, loading fonts or opening a page template.

```python
def spaced_pair(left, right, gap):
    return compose.hbox(left, compose.hspace(gap), right)

def example():
    left = compose.empty_box(mm(20), mm(10))
    right = compose.empty_box(mm(30), mm(15))
    return spaced_pair(left, right, mm(5))
```

The host calls `example()` and receives a box approximately 55 mm wide and
15 mm high. Empty boxes reserve space; they do not paint anything. This example
tests composition, not rendering or whether the result fits a particular frame.

## Ownership

The binding is a client of the Go extension API. Introduce script abstractions
only when they make an existing capability safer or easier to use. If the public
API cannot express a required operation, document the gap for `tyse-api` rather
than reaching into engine internals.

| Owner | Responsibility |
| --- | --- |
| `tyse-api` | Language-independent composition, validation and extension contracts. |
| `tyse-starlark` | Interpreter, script vocabulary, value conversions, calls and diagnostics. |
| `tyse` | Job lifetime, extension selection, trusted inputs, resource policy and integration with publication and rendering. |

Use `go.starlark.net/starlark`. Only this binding needs to understand interpreter
values. It must not import `tyse`, and `tyse-api` must not depend on the binding.
Keep the initial implementation in one Go package. No CLI or generic language
adapter is needed.

## Execution model

The host supplies a diagnostic filename and source bytes. The filename labels
errors; it is not permission to read a file. Evaluate the source with Starlark's
standard built-ins and a small set of TySE names. Freeze the resulting globals.
The host can then look up and call a named function, passing arguments explicitly.
Use fresh thread state for each evaluation and call, not a shared global session.

Route `print` to a host-provided sink. Leave `load()` disabled and expose no
filesystem, network or font discovery functions. Apply host cancellation and
execution-step limits to both evaluation and invocation. A step budget is not a
memory limit and does not interrupt an arbitrary synchronous Go operation.
Preserve the script filename, line and call stack when reporting evaluation
errors; distinguish a missing or non-callable entry point from a script failure.

## Two first-class values

Use native Starlark strings, numbers, booleans, collections and `None` elsewhere.
Both custom values are immutable. No script-visible setters or engine pointers.

### `Length` — an absolute dimension

Go composition accepts bare CSS-pixel numbers. Script authors should be able to
mix physical units without knowing which unit the engine expects. Constructors
`mm`, `cm`, `inch`, `bp` and `px` take a finite integer or float and return the
same type. Read-only attributes with those names return numerical magnitudes.
For example, `inch(1).bp` is `72.0` and `bp(12).px` is `16.0`.

Proposed representation: store finite `float64` CSS pixels privately, using
1 inch = 96 CSS pixels = 72 big points = 25.4 mm. Convert to `float32` only at
the composition boundary, checking range. Do not expose `pt` until the choice
between CSS and traditional TeX points is explicit.

| Expression | Result |
| --- | --- |
| `a + b`, `a - b`, `-a` for lengths | Length |
| `a * n`, `n * a`, `a / n` for a scalar `n` | Length |
| `a / b` for lengths | Numerical ratio |
| Ordering and equality of lengths | Boolean |

Reject mixed addition, products of lengths, division by zero and non-finite
results. Signed lengths are useful for offsets; box dimensions must be
nonnegative. Compare canonical values exactly. Use tolerances in tests of
converted measurements, especially after a round trip through Go composition.

### `Box` — a finished allocation

Wrap an immutable `compose.Box`, not a recipe for reflow. Expose `width` and
`height` as lengths. `baseline` is a length from the top, or `None` when absent;
a present zero baseline is not absence. Obtain these values from `BoxInfo`.

| Starlark | Go service | Behaviour |
| --- | --- | --- |
| `compose.empty_box(width, height)` | `compose.EmptyBox` | Empty allocation |
| `compose.hspace(width)` | `compose.HSpace` | Zero height |
| `compose.vspace(height)` | `compose.VSpace` | Zero width |
| `compose.hbox(*boxes)` | `compose.HBox` | Pack left to right, top aligned |
| `compose.vbox(*boxes)` | `compose.VBox` | Pack top to bottom, left aligned |

Require lengths for dimension arguments, not bare numbers. Preserve child order
and delegate packing and validation to `tyse-api/compose`. Provide a checked way
for the Go host to recover the native box without parsing script output.

## Deliberate limits

No `Point`, `Size`, `Rect`, `Insets`, template or frame access. Whether to
introduce a template extension API is a separate decision. Explicit placement,
relative units, graphics, font and style objects are also outside this scope.

The next candidate is reusable `Content`, distinct from a finished `Box`, then
`Container` and producer/formatter callbacks. Before exposing layout callbacks,
settle which values survive a trial and how retries avoid repeated side effects.
These are questions for the Go extension contract, not interpreter-specific rules.
