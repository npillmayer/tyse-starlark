package tysestar

import (
	_ "embed"
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

// Execution requires a complete container callback even for measurement trials.
type measurementOnly struct{ twoBlockFormatter }

func (measurementOnly) Compose(compose.ComposeRequest) (compose.Box, error) {
	panic("unexpected composition during measurement")
}

//go:embed testdata/stack.star
var stackScript string

func measurementTrial(t *testing.T, src string, cfg compose.ExecutionConfig) func(float32) (layout.IntrinsicWidths, error) {
	t.Helper()
	mod, err := NewRuntime(Config{MaxSteps: 1000}).Eval(t.Context(), "formatter.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var items []compose.Content
	for _, width := range []float32{76, 112} {
		box, err := compose.EmptyBox(width, 10)
		if err != nil {
			t.Fatal(err)
		}
		item, err := compose.NewBoxContent(box, compose.BlockOptions{})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	container, err := compose.NewContainer("labelled", items...)
	if err != nil {
		t.Fatal(err)
	}
	callback := measurementOnly{twoBlockFormatter{module: mod, gap: 12}}
	cfg.Formatters = []compose.FormatterBinding{{Container: container, Callback: callback}}
	exec, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := exec.Close(); err != nil {
			t.Error(err)
		}
	})
	return func(width float32) (layout.IntrinsicWidths, error) {
		return exec.Intrinsic(t.Context(), container, layout.ContainerRequest{Width: width})
	}
}

func TestStackMeasurementDispatch(t *testing.T) {
	trial := measurementTrial(t, stackScript, compose.ExecutionConfig{})
	want := layout.IntrinsicWidths{MinContent: 112, MaxContent: 112}
	if got, err := trial(360); err != nil || got != want {
		t.Fatalf("stack: got %+v, %v; want %+v", got, err, want)
	}
}

func TestMeasurementRetry(t *testing.T) {
	const src = `
def intrinsic(r):
    if r.width == px(200):
        return r.items[0]
    return compose.widths(r.params.gap, r.width)
`
	trial := measurementTrial(t, src, compose.ExecutionConfig{})
	for _, width := range []float32{360, 200, 220} {
		got, err := trial(width)
		if width == 200 {
			if got != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
				t.Fatalf("wrong result type: got %+v, %v", got, err)
			}
			continue
		}
		want := layout.IntrinsicWidths{MinContent: 12, MaxContent: width}
		if err != nil || got != want {
			t.Fatalf("offer %g: got %+v, %v; want %+v", width, got, err, want)
		}
	}
}

func TestMeasurementExportErrors(t *testing.T) {
	for _, src := range []string{"", "intrinsic = 42"} {
		trial := measurementTrial(t, src, compose.ExecutionConfig{})
		if _, err := trial(360); !errors.Is(err, ErrLookup) {
			t.Errorf("source %q: expected lookup error, got %v", src, err)
		}
	}
}

func TestMeasurementWorkLimit(t *testing.T) {
	trial := measurementTrial(t, stackScript, compose.ExecutionConfig{MaxWork: 2})
	got, err := trial(360)
	var eval *starlark.EvalError
	if got != (layout.IntrinsicWidths{}) || !errors.Is(err, layout.ErrWorkLimit) || !errors.As(err, &eval) {
		t.Fatalf("expected native work limit and traceback, got %+v, %v", got, err)
	}
}

func TestMeasurementRequestValidation(t *testing.T) {
	var f twoBlockFormatter
	if _, err := f.Intrinsic(compose.MeasureRequest{}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Errorf("missing items: %v", err)
	}
	r := compose.MeasureRequest{Context: t.Context(), Items: make([]compose.Content, 2)}
	if _, err := f.Intrinsic(r); !errors.Is(err, compose.ErrInvalidRequest) {
		t.Errorf("missing services: %v", err)
	}
}
