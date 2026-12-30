package tysestar_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

type measurementCall struct {
	item  compose.Content
	width float32
}

// Only Intrinsic is available to the script. Unexpected service calls fail the test.
type recordingMeasurements struct {
	compose.MeasurementServices
	calls  []measurementCall
	bounds map[compose.Content]layout.IntrinsicWidths
	err    error
}

func (m *recordingMeasurements) Intrinsic(item compose.Content, r compose.IntrinsicRequest) (layout.IntrinsicWidths, error) {
	m.calls = append(m.calls, measurementCall{item, r.Width})
	return m.bounds[item], m.err
}

func measurementModule(t *testing.T) *tysestar.Module {
	t.Helper()
	const src = `
def intrinsic(r):
    label, description = r.items
    a = r.intrinsic(label)
    b = r.intrinsic(description)
    return compose.widths(max(a.min_content, b.min_content),
                          max(a.max_content, b.max_content))

def measure(r, value): return r.intrinsic(item=value)
def override(r): return r.intrinsic(r.items[0], px(100))
`
	mod, err := tysestar.NewRuntime(tysestar.Config{}).Eval(t.Context(), "measurement.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func TestIntrinsicMeasurement(t *testing.T) {
	mod := measurementModule(t)
	inputs := formatterInputs(t)
	service := &recordingMeasurements{bounds: map[compose.Content]layout.IntrinsicWidths{
		inputs[0]: {MinContent: 76, MaxContent: 76},
		inputs[1]: {MinContent: 112, MaxContent: 420},
	}}
	const offer = 360.5
	scope, r, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: inputs, Width: offer, Services: service}, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	result, err := mod.Call(t.Context(), "intrinsic", r)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := mod.Call(t.Context(), "measure", r, scope.Items()[0])
	if err != nil {
		t.Fatal(err)
	}
	scope.Close()
	want := []measurementCall{{inputs[0], offer}, {inputs[1], offer}, {inputs[0], offer}}
	if !slices.Equal(service.calls, want) {
		t.Errorf("measurement calls: got %v, want %v", service.calls, want)
	}
	if got, err := formatter.UnwrapWidths(result); err != nil || got != service.bounds[inputs[1]] {
		t.Errorf("stacked widths: %v, %v", got, err)
	}
	if got, err := formatter.UnwrapWidths(repeated); err != nil || got != service.bounds[inputs[0]] {
		t.Errorf("repeated measurement: %v, %v", got, err)
	}
}

func TestIntrinsicRejectsInvalidCalls(t *testing.T) {
	mod := measurementModule(t)
	inputs := formatterInputs(t)
	service := new(recordingMeasurements)
	scope, r, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: inputs, Services: service}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	foreign, err := formatter.NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Close()
	for _, v := range []starlark.Value{starlark.None, foreign.Items()[0]} {
		if _, err := mod.Call(t.Context(), "measure", r, v); err == nil {
			t.Errorf("accepted %v", v)
		}
	}
	if _, err := mod.Call(t.Context(), "override", r); err == nil {
		t.Error("accepted width override")
	}
	if len(service.calls) != 0 {
		t.Fatal("invalid arguments reached measurement service")
	}
}

func TestIntrinsicStopsAfterFailure(t *testing.T) {
	mod := measurementModule(t)
	inputs := formatterInputs(t)
	for name, service := range map[string]*recordingMeasurements{
		"service": {err: errors.New("measurement failed")},
		"bounds":  {bounds: map[compose.Content]layout.IntrinsicWidths{inputs[0]: {MinContent: 1, MaxContent: 0}}},
	} {
		t.Run(name, func(t *testing.T) {
			scope, r, err := formatter.NewMeasureRequest(compose.MeasureRequest{Items: inputs, Services: service}, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer scope.Close()
			for _, item := range scope.Items() {
				if _, err := mod.Call(t.Context(), "measure", r, item); err == nil {
					t.Fatal("expected measurement failure")
				}
			}
			if len(service.calls) != 1 {
				t.Errorf("got %d calls, want 1", len(service.calls))
			}
		})
	}
}
