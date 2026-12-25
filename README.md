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

From the module root, with Go 1.27.4 or newer:

```sh
go test ./... -run Example -v
go test ./...
go vet ./...
```
