package tysestar

import (
	_ "embed"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

//go:embed testdata/stack.star
var stackScript string

func formatterModule(t *testing.T, src string) *Module {
	t.Helper()
	mod, err := NewRuntime(Config{MaxSteps: 1000}).Eval(t.Context(), "formatter.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func formatterExecution(t *testing.T, src string, cfg compose.ExecutionConfig) (*compose.Execution, compose.Container) {
	t.Helper()
	return bindFormatter(t, formatterModule(t, src), cfg, fixedItems(t)...)
}

func fixedItems(t *testing.T) []compose.Content {
	t.Helper()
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
	return items
}

func bindFormatter(t *testing.T, mod *Module, cfg compose.ExecutionConfig, items ...compose.Content) (*compose.Execution, compose.Container) {
	t.Helper()
	container, err := compose.NewContainer("labelled", items...)
	if err != nil {
		t.Fatal(err)
	}
	callback := twoBlockFormatter{module: mod, gap: 12}
	cfg.Formatters = []compose.FormatterBinding{{Container: container, Callback: callback}}
	return testExecution(t, cfg), container
}

func testExecution(t *testing.T, cfg compose.ExecutionConfig) *compose.Execution {
	t.Helper()
	exec, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := exec.Close(); err != nil {
			t.Error(err)
		}
	})
	return exec
}

func measurementTrial(t *testing.T, src string, cfg compose.ExecutionConfig) func(float32) (layout.IntrinsicWidths, error) {
	t.Helper()
	exec, container := formatterExecution(t, src, cfg)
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

func TestStackCompositionDispatch(t *testing.T) {
	exec, container := formatterExecution(t, stackScript, compose.ExecutionConfig{})
	box, err := exec.Compose(t.Context(), container, layout.ContainerRequest{Width: 360})
	if err != nil {
		t.Fatal(err)
	}
	info, ok := box.Info()
	parts := box.Children()
	if !ok || info.Width != 360 || info.Height != 32 || len(parts) != 3 {
		t.Fatalf("expected 360 × 32 stack with three parts, got %+v, %v", info, parts)
	}
	for i, want := range []struct{ width, height, y float32 }{{360, 10, 0}, {0, 12, 10}, {360, 10, 22}} {
		part := parts[i]
		child, ok := part.Box.Info()
		if !ok || child.Width != want.width || child.Height != want.height || part.X != 0 || part.Y != want.y {
			t.Errorf("part %d: got %+v at (%g, %g), want %+v", i, child, part.X, part.Y, want)
		}
	}
}

func TestCompositionRetry(t *testing.T) {
	const src = `
def compose_box(r):
    first, second = r.items
    width = px(180) if r.width == px(200) else r.width
    return compose.vbox(r.layout_at(first, width), r.layout_at(second, width))
`
	exec, container := formatterExecution(t, src, compose.ExecutionConfig{})
	box, err := exec.Compose(t.Context(), container, layout.ContainerRequest{Width: 200})
	if box.Valid() || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
		t.Fatalf("wrong host width: got %v, %v", box, err)
	}
	box, err = exec.Compose(t.Context(), container, layout.ContainerRequest{Width: 220})
	if info, ok := box.Info(); err != nil || !ok || info.Width != 220 || info.Height != 20 {
		t.Fatalf("retry: got %+v, %v", info, err)
	}
}

func TestCompositionWorkLimit(t *testing.T) {
	exec, container := formatterExecution(t, stackScript, compose.ExecutionConfig{MaxWork: 2})
	box, err := exec.Compose(t.Context(), container, layout.ContainerRequest{Width: 360})
	var eval *starlark.EvalError
	if box.Valid() || !errors.Is(err, layout.ErrWorkLimit) || !errors.As(err, &eval) {
		t.Fatalf("expected native work limit and traceback, got %v, %v", box, err)
	}
}

func TestCompositionRequestValidation(t *testing.T) {
	var f twoBlockFormatter
	if _, err := f.Compose(compose.ComposeRequest{}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Errorf("missing items: %v", err)
	}
	r := compose.ComposeRequest{Context: t.Context(), ContentWidth: 360, Items: make([]compose.Content, 2)}
	if _, err := f.Compose(r); !errors.Is(err, compose.ErrInvalidRequest) {
		t.Errorf("missing services: %v", err)
	}
}

func TestTwoBlockFormatterExports(t *testing.T) {
	const measure = "def intrinsic(r): return None\n"
	const layoutBox = "def compose_box(r): return None\n"
	for _, tc := range []struct{ src, name string }{
		{layoutBox, "intrinsic"}, {layoutBox + "intrinsic = None", "intrinsic"},
		{measure, "compose_box"}, {measure + "compose_box = 42", "compose_box"},
	} {
		factory, err := formatterModule(t, tc.src).TwoBlockFormatter()
		if factory != nil || !errors.Is(err, ErrLookup) || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("expected lookup failure for %s, got %v", tc.name, err)
		}
	}
}

func TestTwoBlockFormatterSignatures(t *testing.T) {
	const src = `
def intrinsic(): return None
def compose_box(r, extra): return None
`
	factory, err := formatterModule(t, src).TwoBlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	pair, err := compose.NewContainer("signature", fixedItems(t)...)
	if err != nil {
		t.Fatal(err)
	}
	exec := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{{Container: pair, Callback: factory(12)}}})
	req := layout.ContainerRequest{Width: 360}
	_, measureErr := exec.Intrinsic(t.Context(), pair, req)
	_, composeErr := exec.Compose(t.Context(), pair, req)
	for name, err := range map[string]error{"intrinsic": measureErr, "compose_box": composeErr} {
		var eval *starlark.EvalError
		if !errors.As(err, &eval) || !strings.Contains(err.Error(), name) {
			t.Errorf("expected %s argument error, got %v", name, err)
		}
	}
}

func TestTwoBlockFormatterOccurrences(t *testing.T) {
	factory, err := formatterModule(t, responsiveScript).TwoBlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	var bindings []compose.FormatterBinding
	for _, gap := range []float32{0, 24} {
		pair, err := compose.NewContainer("pair", fixedItems(t)...)
		if err != nil {
			t.Fatal(err)
		}
		bindings = append(bindings, compose.FormatterBinding{Container: pair, Callback: factory(gap)})
	}
	exec := testExecution(t, compose.ExecutionConfig{Formatters: bindings})
	for _, tc := range []struct {
		index int
		gap   float32
	}{{0, 0}, {1, 24}, {0, 0}} {
		pair := bindings[tc.index].Container
		widths, err := exec.Intrinsic(t.Context(), pair, layout.ContainerRequest{Width: 480})
		if err != nil || widths.MinContent != 224+tc.gap || widths.MaxContent != 224+tc.gap {
			t.Fatalf("gap %g: widths %+v, %v", tc.gap, widths, err)
		}
		box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 360})
		if info, ok := box.Info(); err != nil || !ok || info.Height != 20+tc.gap {
			t.Fatalf("gap %g: stack %+v, %v", tc.gap, info, err)
		}
	}
}
