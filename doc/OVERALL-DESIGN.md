# Overall design of the TySE Starlark binding

Status: adopted package structure for the initial binding. This decision
supersedes the single-package guidance in the [initial design](INITIAL-DESIGN.md)
and [implementation plan](INITIAL-DESIGN-PLAN.md). Their functional scope and
acceptance tests remain unchanged.

## Two audiences, two interfaces

The Go host uses the root package, `tysestar`, to evaluate scripts and call
extension functions. Extension authors use Starlark values, functions and
namespaces. Neither audience needs to know how the binding divides its work
among Go packages.

Keep domain bindings under `internal/`. This gives them explicit, independently
testable boundaries without committing to a third public API for Go clients
building their own interpreters. Reconsider public packages only when there is
a concrete need for independent reuse.

## Package responsibilities

Organise packages by domain, not by milestone. Introduce a package when its
first operation is implemented, not as a placeholder.

| Go package | Owns | Direct dependencies within this module |
| --- | --- | --- |
| `tysestar` (root) | Evaluation, invocation, execution controls, diagnostics and assembly of the script environment | `internal/dimen`, `internal/boxes` as introduced |
| `internal/dimen` | Absolute lengths, constructors, unit conversions, comparisons and arithmetic | None |
| `internal/boxes` | Finished box values, inspection, spacers, packing and checked extraction of native boxes | `internal/dimen` |

All three packages use the Go Starlark library. Only `internal/boxes` needs
`tyse-api/compose` for the initial binding. It delegates layout and validation to
that API rather than reproducing them in Starlark. Neither `tyse-api` nor the
underlying engines acquire an interpreter dependency.

Domain packages never import the root package. The root assembles their
contributions explicitly; it is not a service locator. `tyse-starlark` does not
import the `tyse` application. The application owns the job, trusted source
selection and resource policy.

## Assembling the script environment

Each domain package supplies its own built-ins, for example through a
`Builtins() starlark.StringDict` function. The root chooses their script names
and groups them into namespaces. The following illustrates the environment after
box composition is available:

```go
func predeclared() starlark.StringDict {
    env := dimen.Builtins() // A fresh dictionary for this evaluation.
    env["compose"] = &starlarkstruct.Module{
        Name:    "compose",
        Members: boxes.Builtins(),
    }
    return env
}
```

Keep mutable dictionaries local to each evaluation. Do not rely on `init()`,
process-wide registration or a plugin registry. If several packages later
contribute to one namespace, reject duplicate names during assembly rather than
silently replacing a built-in.

The Go import tree does not dictate the Starlark vocabulary. For example:

```python
def row(left, right):
    return compose.hbox(left, compose.hspace(mm(5)), right)
```

Here `mm` comes from `internal/dimen` and the `compose` members come from
`internal/boxes`. A future content package could contribute to `compose` without
adding another script namespace or changing this example.

## Values across package boundaries

Expose only the Go operations that another binding package needs. For example,
`dimen` can expose a `Length` with private storage, a checked constructor from
CSS pixels and a numeric pixel accessor. `boxes` can then convert native box
measurements to lengths without knowing how lengths are stored. It checks the
range and sign required by composition before narrowing to `float32`.

The host must not need to import an internal package. Provide checked extraction
of a native `compose.Box` through the root package, delegating to `boxes`.
Do not require the host to type-assert an internal wrapper or parse its display
string.

Keep domain tests beside their implementation. Exercise script names, isolation
and the complete script-to-native-box round trip through the public root API.
This tests both the domain operations and the way they are made available.

## Implementation sequence

| PR | Package work |
| --- | --- |
| 1 | Keep evaluation and named calls in the root. No restructuring required. |
| 2 | Add execution controls and diagnostics in the root. |
| 3 | Introduce `internal/dimen` and assemble its constructors in the root. |
| 4 | Extend `internal/dimen` with arithmetic. |
| 5 | Introduce `internal/boxes`, the `compose` namespace and host extraction. |
| 6 | Add packing in `internal/boxes` and the end-to-end example in the root. |

## Decisions deferred

- **Content:** consider `internal/content` when reusable content and text
  preparation services have a concrete binding. A finished box is not a recipe
  for composing content again at a different width.
- **Callbacks:** keep general function invocation in the runtime and domain
  adapters near the operations they implement. Create a separate package only
  if several adapters share a distinct responsibility. Settle lifetime and
  repeated-layout semantics in the Go extension contract first.
- **Advanced layout:** choose a name after identifying the operations. If they
  bind `tyse-api/flow`, `internal/flow` may be clearer than `internal/layout`.
  This decision does not imply access to templates or frames.
