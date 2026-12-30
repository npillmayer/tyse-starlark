package tysestar_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

// The same native service supplies measurements to both kinds of request.
type compositionProbe struct{ recordingMeasurements }

func (*compositionProbe) Layout(compose.Content, compose.LayoutRequest) (compose.Box, error) {
	panic("unexpected child layout")
}

func (*compositionProbe) Compose(compose.Container, layout.ContainerRequest) (compose.Box, error) {
	panic("unexpected nested composition")
}

func TestSharedRequestPolicy(t *testing.T) {
	const src = `
def fits(r):
    label, body = r.items
    natural = r.intrinsic(label).max_content
    minimum = r.intrinsic(body).min_content
    return 3 * natural <= r.width and r.width - natural - r.params.gap >= minimum
`
	mod, err := tysestar.NewRuntime(tysestar.Config{}).Eval(t.Context(), "policy.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	items := formatterInputs(t)
	service := new(compositionProbe)
	service.bounds = map[compose.Content]layout.IntrinsicWidths{
		items[0]: {MinContent: 76, MaxContent: 76},
		items[1]: {MinContent: 112, MaxContent: 420},
	}
	m, measure, err := formatter.NewMeasureRequest(compose.MeasureRequest{
		Context: t.Context(), Items: items, Width: 360, Services: service,
	}, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	c, trial, err := formatter.NewComposeRequest(compose.ComposeRequest{
		Context: t.Context(), Items: items, ContentWidth: 220, Services: service,
	}, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got, err := mod.Call(t.Context(), "fits", measure); err != nil || got != starlark.True {
		t.Fatalf("measurement offer: %v, %v", got, err)
	}
	if _, err := c.Resolve(m.Items()[0]); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("measurement handle in composition: %v", err)
	}
	m.Close()
	if got, err := mod.Call(t.Context(), "fits", trial); err != nil || got != starlark.False {
		t.Fatalf("resolved offer: %v, %v", got, err)
	}
	want := []measurementCall{{items[0], 360}, {items[1], 360}, {items[0], 220}, {items[1], 220}}
	if !slices.Equal(service.calls, want) {
		t.Errorf("measurements: got %v, want %v", service.calls, want)
	}
}

func TestComposeRequestSurface(t *testing.T) {
	mod, err := tysestar.NewRuntime(tysestar.Config{}).Eval(t.Context(), "compose.star", []byte(measureScript))
	if err != nil {
		t.Fatal(err)
	}
	scope, r, err := formatter.NewComposeRequest(compose.ComposeRequest{
		Context: t.Context(), Items: formatterInputs(t), ContentWidth: 360.5, Services: new(compositionProbe),
	}, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	if r.Type() != "ComposeRequest" {
		t.Fatalf("unexpected type %s", r.Type())
	}
	for _, name := range []string{"change_width", "change_items", "change_slot", "change_params", "change_gap"} {
		if _, err := mod.Call(t.Context(), name, r); err == nil {
			t.Errorf("%s succeeded", name)
		}
	}
	scope.Close()
	if _, err := r.(starlark.HasAttrs).Attr("intrinsic"); !errors.Is(err, formatter.ErrClosed) {
		t.Errorf("expired composition request: %v", err)
	}
}

func TestInvalidCompositionWidth(t *testing.T) {
	for _, width := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		scope, r, err := formatter.NewComposeRequest(compose.ComposeRequest{ContentWidth: width}, 0)
		if scope != nil || r != nil || !errors.Is(err, compose.ErrInvalidRequest) {
			t.Errorf("width %g: expected invalid request, got %v", width, err)
		}
	}
}
