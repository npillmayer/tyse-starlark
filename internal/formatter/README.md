# Binding a formatter callback

Applications use [`Module.BlockFormatter`](../../README.md#named-block-formatters)
or [`Module.BlockFormatterPlan`](../../README.md#named-length-parameters)
to obtain a factory for the extension service. Inside `tyse-starlark`,
use `formatter` to bind a declaration to one occurrence and lend its
inputs to one callback at a time.

## Bind named inputs

Install `BlockBuiltins()` under `blocks`. The following declaration accepts
one or two blocks.

```python
inputs = (blocks.one("body"), blocks.optional("note"))
```

Check that the frozen module contains `inputs` and pass that value to
`ParseInputs`. Install `ParamBuiltins()` under `params` and pass the optional
`length_params` export to `ParseLengths`. For each occurrence, resolve the
overrides and defaults with `BindLengths`. The extension service normally
supplies slots from `inputs.Spec.Bind(count)`. Pair the two results with
`inputs.WithSlots(slots, params)`. An absent note becomes `None`. A present
but empty paragraph has its own handle.

The two-item API uses `formatter.Binding{Gap: 12}` instead. The script
gets `r.params.gap` in CSS pixels and reads the two handles from `r.items`.

## Measure one occurrence

This helper takes a binding, a native measurement request and the caller's
function for invoking `intrinsic`. The [runtime adapter](../../formatter.go)
also checks that the request has a context and services before calling
the script.

```go
package example

import (
    "github.com/npillmayer/css-box-layout/layout"
    "github.com/npillmayer/tyse-api/compose"
    "github.com/npillmayer/tyse-starlark/internal/formatter"
    "go.starlark.net/starlark"
)

func measure(b formatter.Binding, r compose.MeasureRequest,
    intrinsic func(starlark.Value) (starlark.Value, error)) (layout.IntrinsicWidths, error) {
    if err := b.CheckCount("intrinsic", len(r.Items)); err != nil {
        return layout.IntrinsicWidths{}, err
    }
    scope, request, err := b.MeasureRequest(r)
    if err != nil {
        return layout.IntrinsicWidths{}, err
    }
    defer scope.Close()
    result, err := intrinsic(request)
    if err := scope.CallError(err); err != nil {
        return layout.IntrinsicWidths{}, err
    }
    return formatter.UnwrapWidths(result)
}
```

`CheckCount` catches a signature mismatch even when two declarations
accept the same number of items. `CallError` preserves the first native
service failure alongside any script error. Check it before closing the
scope or accepting a result.

## Compose at the offered width

Use `CheckCount("compose_box", len(r.Items))` and `ComposeRequest` for
a fresh trial. Only composition exposes `r.layout_at`. The content width
must be positive. Recover the result with [`boxes.Unwrap`](../boxes/README.md)
and check that its width matches the offer. The execution checks that
the tree contains one intact issued layout for every input.

Within one callback, `r.args.body` and `r.items[0]` refer to the same
handle. Closing the scope invalidates requests, handles, named views and
saved methods. Lengths read from `r.params` retain their values.
Keep finished boxes and width pairs across calls only as values. A box
from an earlier trial cannot satisfy a new trial's coverage check.

From the module root, exercise [scope expiry](scope_test.go) and the
[named formatter integration](../../blocks_test.go) with
`go test ./internal/formatter . -run '^Test(Scope|BlockFormatter)' -count=1`.
