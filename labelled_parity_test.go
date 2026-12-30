package tysestar

import (
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// Pack the reference tracks directly, without measuring or deciding the policy.
func (c labelledCase) packReference(r compose.ComposeRequest) (compose.Box, error) {
	var children [2]compose.Box
	for i, width := range c.tracks {
		child, err := r.Services.Layout(r.Items[i], compose.LayoutRequest{Width: width})
		if err != nil {
			return compose.Box{}, err
		}
		info, _ := child.Info()
		if info.Width != width {
			child, err = compose.Compose(compose.CompositionSpec{
				Width: width, Height: info.Height, Children: []compose.Placement{{Box: child}},
			})
			if err != nil {
				return compose.Box{}, err
			}
		}
		children[i] = child
	}
	space, pack := compose.VSpace, compose.VBox
	if c.row {
		space, pack = compose.HSpace, compose.HBox
	}
	gap, err := space(c.gap)
	if err != nil {
		return compose.Box{}, err
	}
	return pack(children[0], gap, children[1])
}

// Compare geometry and retained sources through the entire tree. The two
// executions issue distinct boxes even when they lay out the same input.
func checkLabelledBox(t *testing.T, got, want compose.Box) {
	t.Helper()
	info, ok := got.Info()
	expected, _ := want.Info()
	if !ok || info != expected {
		t.Fatalf("box: got %+v, want %+v", info, expected)
	}
	a, err := got.Attachment()
	if err != nil {
		t.Fatal(err)
	}
	b, err := want.Attachment()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Allocations, b.Allocations) || !slices.Equal(a.Paragraphs, b.Paragraphs) || (a.Payload == nil) != (b.Payload == nil) {
		t.Fatalf("retained material differs at %+v", info)
	}
	parts, reference := got.Children(), want.Children()
	if len(parts) != len(reference) {
		t.Fatalf("got %d children, want %d", len(parts), len(reference))
	}
	for i, p := range parts {
		q := reference[i]
		if p.X != q.X || p.Y != q.Y {
			t.Fatalf("child %d at (%g,%g), want (%g,%g)", i, p.X, p.Y, q.X, q.Y)
		}
		checkLabelledBox(t, p.Box, q.Box)
	}
}

func TestLabelledComposition(t *testing.T) {
	mod := formatterModule(t, labelledScript)
	short := layout.IntrinsicWidths{MinContent: 25, MaxContent: 75}
	cases := append(labelledCases(),
		labelledCase{name: "empty-label", offer: 60, gap: 10, description: short, tracks: [2]float32{60, 60}},
		labelledCase{
			name: "overflow", offer: 20, gap: 10,
			label:       layout.IntrinsicWidths{MinContent: 5, MaxContent: 20},
			description: short, tracks: [2]float32{20, 20},
		},
	)
	for _, c := range append(cases, labelledBoundaries()...) {
		t.Run(c.name, func(t *testing.T) {
			exec, pair, p := c.bind(t, mod)
			req := layout.ContainerRequest{Width: c.offer}
			got, err := exec.Compose(t.Context(), pair, req)
			if err != nil {
				t.Fatal(err)
			}
			measured := []labelledCall{{p.inputs[0], c.offer}, {p.inputs[1], c.offer}}
			layouts := []labelledCall{{p.inputs[0], c.tracks[0]}, {p.inputs[1], c.tracks[1]}}
			if !slices.Equal(p.measured, measured) || !slices.Equal(p.laidOut, layouts) {
				t.Fatalf("measured %v, laid out %v; want %v, %v", p.measured, p.laidOut, measured, layouts)
			}
			binding := compose.FormatterBinding{Container: pair, Callback: compose.FormatterFunc(c.packReference)}
			native := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{binding}})
			want, err := native.Compose(t.Context(), pair, req)
			if err != nil {
				t.Fatal(err)
			}
			checkLabelledBox(t, got, want)
			info, _ := got.Info()
			if info.Width != c.offer || info.AllocationBounds.W < c.description.MinContent {
				t.Fatalf("offer %g: %+v", c.offer, info)
			}
		})
	}
}
