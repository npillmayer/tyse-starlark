package tysestar_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

func lifetimeModule(t *testing.T, cancel context.CancelFunc) *tysestar.Module {
	t.Helper()
	const src = `
def save_method(r): return r.intrinsic
def invoke(method, item): return method(item)
def measure(r, item): return r.intrinsic(item)
def first(r): return r.intrinsic(r.items[0])
def cancel_after_measurement(r):
    first(r)
    print("cancel")
    return first(r)
def exhaust(r):
    first(r)
    for i in range(10000):
        pass
`
	cfg := tysestar.Config{MaxSteps: 500}
	if cancel != nil {
		cfg.Print = func(string) { cancel() }
	}
	mod, err := tysestar.NewRuntime(cfg).Eval(t.Context(), "lifetime.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func TestSavedMeasurementMethod(t *testing.T) {
	mod := lifetimeModule(t, nil)
	service := new(recordingMeasurements)
	input := compose.MeasureRequest{Items: formatterInputs(t), Services: service}
	scope, r, err := formatter.NewMeasureRequest(input, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	item := scope.Items()[0]
	method, err := mod.Call(t.Context(), "save_method", r)
	if err != nil {
		t.Fatal(err)
	}
	scope.Close()
	retry, next, err := formatter.NewMeasureRequest(input, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer retry.Close()
	for _, tc := range []struct {
		name string
		arg  starlark.Value
		want string
	}{
		{"invoke", method, formatter.ErrClosed.Error()},
		{"measure", r, formatter.ErrClosed.Error()},
		{"measure", next, "another callback"},
	} {
		if _, err := mod.Call(t.Context(), tc.name, tc.arg, item); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: expected %q, got %v", tc.name, tc.want, err)
		}
	}
	if len(service.calls) != 0 {
		t.Fatal("expired request, method or handle reached native service")
	}
}

// Run one invocation with the same cleanup protocol on every return path.
func runMeasurement(t *testing.T, mod *tysestar.Module, name string, input compose.MeasureRequest) (starlark.Value, error) {
	t.Helper()
	scope, r, err := formatter.NewMeasureRequest(input, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	t.Cleanup(func() {
		if _, err := r.(starlark.HasAttrs).Attr("intrinsic"); !errors.Is(err, formatter.ErrClosed) {
			t.Errorf("%s: request still active: %v", name, err)
		}
	})
	value, err := mod.Call(input.Context, name, r)
	if err := scope.CallError(err); err != nil {
		return nil, err
	}
	return value, nil
}

func TestMeasurementFailureDiagnostics(t *testing.T) {
	failure := errors.New("native work limit")
	for _, tc := range []struct {
		name string
		want error
	}{
		{"first", failure},
		{"cancel_after_measurement", context.Canceled},
		{"exhaust", tysestar.ErrStepLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			mod := lifetimeModule(t, cancel)
			service := new(recordingMeasurements)
			if tc.want == failure {
				service.err = failure
			}
			input := compose.MeasureRequest{Context: ctx, Items: formatterInputs(t), Services: service}
			value, err := runMeasurement(t, mod, tc.name, input)
			if value != nil || !errors.Is(err, tc.want) || len(service.calls) != 1 {
				t.Fatalf("result %v, error %v, calls %d", value, err, len(service.calls))
			}
			var eval *starlark.EvalError
			if !errors.As(err, &eval) || !strings.Contains(err.Error(), "lifetime.star:") {
				t.Errorf("missing script traceback: %v", err)
			}
		})
	}
}

func TestConcurrentMeasurementScopes(t *testing.T) {
	mod := lifetimeModule(t, nil)
	inputs := formatterInputs(t)
	for i, name := range []string{"narrow", "wide"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			width := float32(100 + i*200)
			want := layout.IntrinsicWidths{MaxContent: width}
			service := &recordingMeasurements{bounds: map[compose.Content]layout.IntrinsicWidths{inputs[0]: want}}
			input := compose.MeasureRequest{Context: t.Context(), Items: inputs, Width: width, Services: service}
			v, err := runMeasurement(t, mod, "first", input)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := formatter.UnwrapWidths(v); err != nil || got != want {
				t.Errorf("after close: got %v, %v; want %v", got, err, want)
			}
			if len(service.calls) != 1 || service.calls[0].width != width {
				t.Errorf("unexpected measurements: %v", service.calls)
			}
		})
	}
}
