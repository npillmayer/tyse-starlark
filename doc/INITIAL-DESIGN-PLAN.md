# Implementation plan: first Starlark binding

Status: PRs 1–6 implemented and verified. Scope and rationale: [initial design](INITIAL-DESIGN.md).
The six PRs below are review units, not Git instructions. The maintainer handles
all Git operations. Each PR builds on the previous one and includes its tests.

| Milestone | PR | What the host or script author can do |
| --- | --- | --- |
| Runtime | 1 | Evaluate source and call a named function. |
| Runtime | 2 | Control execution and diagnose failures. |
| Length | 3 | Construct, inspect and compare absolute lengths. |
| Length | 4 | Calculate with dimensions and scalar values. |
| Box | 5 | Create spacers and recover a native box. |
| Box | 6 | Pack boxes and run the complete example. |

Use the internal packages in the [overall design](OVERALL-DESIGN.md). PRs 1–4 need no typesetting dependencies. PRs 5–6 use
`tyse-api/compose` without the TySE executable, fonts, templates or PDF output.
For **every PR**, run `gofmt` on changed Go files, `go test ./...` and
`go vet ./...` from the module root. Review exported names and Go documentation,
keep helpers near their callers and update usage examples with behaviour changes.

## Milestone 1 — Runtime

### PR 1 — Evaluate source and call a named function

- [x] Initialise or verify `go.mod` against the sibling module's Go version.
  Add `go.starlark.net/starlark` and record the selected version in `go.mod`
  and checksums in `go.sum`. Document the package purpose and test command.
- [x] In `runtime.go`, accept a diagnostic filename and source bytes, not a path
  to open. Use local interpreter options and a fresh predeclared environment.
  Leave `load()` disabled. Add no CLI or process-wide configuration.
- [x] Freeze module globals after evaluation. Provide named lookup and invocation
  with explicit arguments and a returned value. Keep the module state private;
  callers should not need a mutable globals map or a Starlark thread.
- [x] In `runtime_test.go`, cover syntax errors, missing and non-callable names,
  attempted mutation of a frozen global, disabled `load()` and module isolation.

**Acceptance:** evaluate `def greet(name): return "Hello, " + name` from memory.
Call it twice from Go with different names and verify both results. A second
module cannot see `greet`.

### PR 2 — Control execution and preserve diagnostics

- [x] Share thread setup between evaluation and invocation. Create a fresh
  thread per operation, route `print` to the host and specify the behaviour
  when no sink is provided. Keep output separate from function results.
- [x] Accept context cancellation and a host-selected step budget for each
  operation. Document the default and zero-budget semantics. Release cancellation
  handlers on every return path. Step limits do not bound memory or interrupt
  arbitrary synchronous Go calls.
- [x] Preserve the script filename, line and nested traceback for evaluation
  errors. Distinguish cancellation, budget exhaustion and lookup failures in Go.
- [x] Test both evaluation and invocation with pre-cancelled contexts, cancellation
  during execution and a small step budget. Use a host signal such as a print
  callback instead of timing sleeps. Test nested failure and separate print sinks.

**Acceptance:** exhaust a call's budget, then successfully call another function
in the same module. Confirm the second call has fresh execution state. Run
`go test -race ./...` where supported to check cancellation handling.

## Milestone 2 — Absolute lengths

### PR 3 — Introduce the immutable `Length` value

- [x] Confirm the proposed private `float64` CSS-pixel representation. In
  `internal/dimen/length.go`, centralise conversions using 1 inch = 96 px = 72 bp = 25.4 mm.
  Register `mm`, `cm`, `inch`, `bp` and `px` as constructors and expose the
  same names as read-only numeric attributes. Defer `pt`.
- [x] Accept finite signed integer and float inputs. Reject invalid arguments,
  oversized integers and non-finite conversion results. Do not narrow to
  `float32` here.
- [x] Implement the Starlark value operations, including display, truth,
  freezing, exact canonical equality, ordering and hashing. Document zero
  truth and ensure equal lengths hash alike, including positive and negative zero.
- [x] In `length_test.go`, cover each unit, fractions, negatives, attribute
  assignment failure, wrong argument types and cross-unit dictionary lookup.
  Use tolerances for conversion checks, not for equality or hashing.

**Acceptance:** `inch(1).bp` gives `72.0`, `bp(12).px` gives `16.0`, and a
Starlark dictionary keyed by `inch(1)` can be read with `px(96)`.

### PR 4 — Add dimensionally valid arithmetic

- [x] Implement unary negation, length addition and subtraction, scalar
  multiplication in both orders, scalar division and length ratios. Reuse
  PR 3's finite-value checks for results, including numerical ratios.
- [x] Test the operator table in `arithmetic_test.go` with integer and float
  scalars. Reject mixed addition, length products, scalar divided by length,
  zero divisors and overflow. Check errors through the runtime, not only Go helpers.
- [x] Add a runnable Go example that evaluates the following script and calls
  `measurements()` so the test needs no direct access to module globals.

```python
def measurements():
    column = (mm(210) - 2 * mm(20) - mm(5)) / 2
    ratio = inch(1) / bp(36)
    return column.mm, ratio
```

**Acceptance:** the example returns approximately 82.5 and exactly 2. A script
using `mm(1) + 1` fails at the offending line with a useful operand diagnostic.

## Milestone 3 — Finished boxes

### PR 5 — Bind empty boxes and spacers

- [x] Add `tyse-api/compose` and resolve its sibling dependencies using the
  development setup for these repositories. Go does not inherit dependency
  modules' `replace` directives. Document required checkouts in the README.
- [x] In `box.go`, wrap immutable `compose.Box`. Read `width`, `height` and
  `baseline` from `BoxInfo`. Expose lengths, or `None` for an absent baseline.
  Provide checked extraction of a native box from a script result.
- [x] Introduce the `compose` namespace with `empty_box`, `hspace` and `vspace`.
  Require lengths. Reject negative and out-of-range dimensions before narrowing
  to `float32` CSS pixels, including negatives that would round to zero.
  Delegate construction to Go and preserve errors with script call context.
- [x] In `box_test.go`, compare each constructor with its direct Go equivalent.
  Test read-only attributes, wrong result types, bare numbers, negative and
  oversized inputs. Use a native fixture for a present zero baseline; do not
  add a script constructor just for that test.

**Acceptance:** call a script returning `compose.hspace(inch(1))`, extract the
native box and check a 96 × 0 CSS-pixel allocation. Verify that absent and
present-zero baselines yield `None` and `px(0)` respectively.

### PR 6 — Pack boxes and demonstrate the complete binding

- [x] Bind variadic `compose.hbox` and `compose.vbox`. Preserve argument order,
  identify invalid child arguments and delegate packing and validation to
  `compose.HBox` and `compose.VBox`. Follow native behaviour for empty input.
- [x] Compare horizontal, vertical and nested groups with direct Go composition.
  Use unequal children to exercise alignment. Cover a non-box among valid
  arguments and verify that the traceback identifies the script call.
- [x] Put the design's `spaced_pair` and `example` functions in
  `testdata/spaced_pair.star`. In `example_test.go`, supply the fixture bytes,
  call `example()` and extract the native result. Reuse the fixture in a test
  comparing the result with direct Go composition at `float32` precision.
- [x] Link the fixture and runnable Go example from the README. List supported
  names, unit conventions and execution limits. Review the public surface for
  accidental dependencies on `tyse` or engine internals.

**Acceptance:** `go test ./... -run Example -v` demonstrates the complete round
trip. The result is approximately 55 × 15 mm. No script file access is needed:
the Go host supplies the bytes.

## After PR 6

No public API gaps were found for the five finished-box operations. The binding
uses `tyse-api/compose` without importing TySE or engine internals. For the next
design discussion, start with the paragraph measurement example in
`tyse-api/compose/example_test.go` to identify which preparation services the
host must supply. This does not require template or frame access.
