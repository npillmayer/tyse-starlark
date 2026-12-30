package tysestar_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

func layoutLifetimeModule(t *testing.T, cancel context.CancelFunc) *tysestar.Module {
	t.Helper()
	const src = `
def save(r): return r.layout_at
def invoke(method, item): return method(item, px(100))
def use(r, item): return r.layout_at(item, r.width)
def layout(r): return use(r, r.items[0])
def measure(r): return r.intrinsic(r.items[0])
def stack(r):
    return compose.vbox(layout(r), use(r, r.items[1]))
def interrupt(r):
    layout(r)
    print("cancel")
    return layout(r)
def exhaust(r):
    layout(r)
    for i in range(10000):
        pass
`
	cfg := tysestar.Config{MaxSteps: 500}
	if cancel != nil {
		cfg.Print = func(string) { cancel() }
	}
	mod, err := tysestar.NewRuntime(cfg).Eval(t.Context(), "layout_lifetime.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func layoutTrial(t *testing.T, ctx context.Context, items []compose.Content, width float32) (*recordingLayout, *formatter.Scope, starlark.Value) {
	t.Helper()
	service := &recordingLayout{issued: make(map[compose.Content]compose.Box)}
	for _, item := range items {
		box, err := compose.EmptyBox(width, 10)
		if err != nil {
			t.Fatal(err)
		}
		service.issued[item] = box
	}
	scope, r, err := formatter.NewComposeRequest(compose.ComposeRequest{
		Context: ctx, ContentWidth: width, Items: items, Services: service,
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scope.Close)
	return service, scope, r
}

func TestLayoutExpiry(t *testing.T) {
	mod := layoutLifetimeModule(t, nil)
	items := formatterInputs(t)
	service, scope, request := layoutTrial(t, t.Context(), items, 100)
	old := scope.Items()[0]
	method, err := mod.Call(t.Context(), "save", request)
	if err != nil {
		t.Fatal(err)
	}
	scope.Close()
	retry, next, fresh := layoutTrial(t, t.Context(), items, 100)
	for _, tc := range []struct {
		name      string
		arg, item starlark.Value
		want      string
	}{
		{"invoke", method, old, formatter.ErrClosed.Error()},
		{"invoke", method, next.Items()[0], formatter.ErrClosed.Error()},
		{"use", request, old, formatter.ErrClosed.Error()},
		{"use", fresh, old, "another callback"},
	} {
		if _, err := mod.Call(t.Context(), tc.name, tc.arg, tc.item); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: expected %q, got %v", tc.name, tc.want, err)
		}
	}
	if len(service.layouts)+len(retry.layouts) != 0 {
		t.Fatal("expired capability reached a layout service")
	}
}

func TestLayoutSharedFailure(t *testing.T) {
	mod := layoutLifetimeModule(t, nil)
	failure := errors.New("native service failed")
	for _, op := range []string{"layout", "measure"} {
		t.Run(op, func(t *testing.T) {
			service, scope, r := layoutTrial(t, t.Context(), formatterInputs(t), 100)
			if op == "layout" {
				service.layoutErr = failure
			} else {
				service.err = failure
			}
			// Neither service may run after the first native failure.
			for _, name := range []string{op, "measure", "layout"} {
				v, err := mod.Call(t.Context(), name, r)
				var eval *starlark.EvalError
				if v != nil || !errors.Is(scope.CallError(err), failure) || !errors.As(err, &eval) {
					t.Fatalf("%s: expected native failure and traceback, got %v, %v", name, v, err)
				}
			}
			cause := scope.CallError(nil)
			scope.Close()
			if !errors.Is(cause, failure) || len(service.calls)+len(service.layouts) != 1 {
				t.Fatalf("first failure: %v, measurements %d, layouts %d", cause, len(service.calls), len(service.layouts))
			}
		})
	}
}

func TestLayoutInterruption(t *testing.T) {
	for name, want := range map[string]error{"interrupt": context.Canceled, "exhaust": tysestar.ErrStepLimit} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			mod := layoutLifetimeModule(t, cancel)
			service, scope, r := layoutTrial(t, ctx, formatterInputs(t), 100)
			v, err := mod.Call(ctx, name, r)
			err = scope.CallError(err)
			scope.Close()
			var eval *starlark.EvalError
			if v != nil || !errors.Is(err, want) || !errors.As(err, &eval) || len(service.layouts) != 1 {
				t.Fatalf("expected %v after one layout, got %v, %v, calls %d", want, v, err, len(service.layouts))
			}
			if _, err := r.(starlark.HasAttrs).Attr("layout_at"); !errors.Is(err, formatter.ErrClosed) {
				t.Fatalf("layout capability after close: %v", err)
			}
		})
	}
}

func TestConcurrentLayoutScopes(t *testing.T) {
	mod := layoutLifetimeModule(t, nil)
	items := formatterInputs(t)
	for name, width := range map[string]float32{"narrow": 100, "wide": 300} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			service, scope, r := layoutTrial(t, t.Context(), items, width)
			v, err := mod.Call(t.Context(), "stack", r)
			err = scope.CallError(err)
			scope.Close()
			if err != nil {
				t.Fatal(err)
			}
			stack, err := tysestar.AsBox(v)
			if err != nil {
				t.Fatal(err)
			}
			parts := stack.Children()
			info, ok := stack.Info()
			if !ok || info.Width != width || info.Height != 20 || len(parts) != len(items) {
				t.Fatalf("unexpected stack after close: %+v", info)
			}
			for i, item := range items {
				if parts[i].Box != service.issued[item] {
					t.Errorf("slot %d lost its issued box", i)
				}
			}
		})
	}
}
