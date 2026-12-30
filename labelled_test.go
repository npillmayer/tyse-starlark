package tysestar

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

//go:embed testdata/labelled.star
var labelledScript string

// Reference cases adapted from TySE's TestExtensionLabelledPolicy. The two cutoffs
// are independent: the short row needs 55 px but is admitted at 60 px;
// the long description first fits at an offer of 100 px.
type labelledCase struct {
	name               string
	offer, gap         float32
	label, description layout.IntrinsicWidths
	bounds             layout.IntrinsicWidths
	row                bool
	tracks             [2]float32
}

func labelledWidths(lo, hi float32) layout.IntrinsicWidths {
	return layout.IntrinsicWidths{MinContent: lo, MaxContent: hi}
}

func labelledCases() []labelledCase {
	widths := labelledWidths
	label, short, long := widths(5, 20), widths(25, 75), widths(70, 120)
	return []labelledCase{
		{"third-below", 59, 10, label, short, short, false, [2]float32{59, 59}},
		{"third-equal", 60, 10, label, short, widths(55, 105), true, [2]float32{20, 30}},
		{"third-above", 61, 10, label, short, widths(55, 105), true, [2]float32{20, 31}},
		{"minimum-below", 99, 10, label, long, long, false, [2]float32{99, 99}},
		{"minimum-equal", 100, 10, label, long, widths(100, 150), true, [2]float32{20, 70}},
		{"minimum-above", 101, 10, label, long, widths(100, 150), true, [2]float32{20, 71}},
		{"stack-endpoints", 40, 10, widths(12, 14), widths(4, 25), widths(12, 25), false, [2]float32{40, 40}},
		{"zero-gap", 60, 0, label, short, widths(45, 95), true, [2]float32{20, 40}},
	}
}

type labelledCall struct {
	item  compose.Content
	width float32
}

// Supply controlled measurements while leaving actual layout and validation
// to the execution. Only input identities and widths survive each callback.
type labelledProbeFormatter struct {
	compose.ContainerFormatter
	inputs            [2]compose.Content
	widths            [2]layout.IntrinsicWidths
	measured, laidOut []labelledCall
}

type labelledMeasurements struct {
	compose.MeasurementServices
	probe *labelledProbeFormatter
}

func (s labelledMeasurements) Intrinsic(item compose.Content, q compose.IntrinsicRequest) (layout.IntrinsicWidths, error) {
	p := s.probe
	p.measured = append(p.measured, labelledCall{item, q.Width})
	for i, input := range p.inputs {
		if item == input {
			return p.widths[i], nil
		}
	}
	return layout.IntrinsicWidths{}, compose.ErrUnadmittedContent
}

type labelledLayouts struct {
	compose.LayoutServices
	probe *labelledProbeFormatter
}

func (s labelledLayouts) Intrinsic(item compose.Content, q compose.IntrinsicRequest) (layout.IntrinsicWidths, error) {
	return labelledMeasurements{s.LayoutServices, s.probe}.Intrinsic(item, q)
}

func (s labelledLayouts) Layout(item compose.Content, q compose.LayoutRequest) (compose.Box, error) {
	s.probe.laidOut = append(s.probe.laidOut, labelledCall{item, q.Width})
	return s.LayoutServices.Layout(item, q)
}

func (p *labelledProbeFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	r.Services = labelledMeasurements{r.Services, p}
	return p.ContainerFormatter.(compose.IntrinsicFormatter).Intrinsic(r)
}

func (p *labelledProbeFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	r.Services = labelledLayouts{r.Services, p}
	return p.ContainerFormatter.Compose(r)
}

func (c labelledCase) bind(t *testing.T, mod *Module) (*compose.Execution, compose.Container, *labelledProbeFormatter) {
	t.Helper()
	factory, err := mod.TwoBlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	p := &labelledProbeFormatter{ContainerFormatter: factory(c.gap), widths: [2]layout.IntrinsicWidths{c.label, c.description}}
	for i, w := range p.widths {
		spec := compose.CompositionSpec{Width: w.MinContent}
		if w != (layout.IntrinsicWidths{}) {
			spec.Height = 10
			spec.Baseline = compose.OptionalBaseline{Present: true, Y: 8}
		}
		box, err := compose.Compose(spec)
		if err != nil {
			t.Fatal(err)
		}
		p.inputs[i], err = compose.NewBoxContent(box, compose.BlockOptions{})
		if err != nil {
			t.Fatal(err)
		}
	}
	pair, err := compose.NewContainer("labelled", p.inputs[:]...)
	if err != nil {
		t.Fatal(err)
	}
	binding := compose.FormatterBinding{Container: pair, Callback: p}
	exec := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{binding}})
	return exec, pair, p
}

func (p *labelledProbeFormatter) checkIntrinsic(t *testing.T, exec *compose.Execution, pair compose.Container, offer float32, want layout.IntrinsicWidths) {
	t.Helper()
	got, err := exec.Intrinsic(t.Context(), pair, layout.ContainerRequest{Width: offer})
	if err != nil || got != want {
		t.Fatalf("offer %g: got %+v, %v; want %+v", offer, got, err, want)
	}
	measured := []labelledCall{{p.inputs[0], offer}, {p.inputs[1], offer}}
	if !slices.Equal(p.measured, measured) || len(p.laidOut) != 0 {
		t.Fatalf("measured %v, laid out %v; want only %v", p.measured, p.laidOut, measured)
	}
}

func TestLabelledIntrinsic(t *testing.T) {
	mod := formatterModule(t, labelledScript)
	for _, c := range append(labelledCases(), labelledBoundaries()...) {
		t.Run(c.name, func(t *testing.T) {
			exec, pair, p := c.bind(t, mod)
			p.checkIntrinsic(t, exec, pair, c.offer, c.bounds)
		})
	}
	// Zero is a valid containing width, but not a composition offer.
	t.Run("zero-width", func(t *testing.T) {
		c := labelledCase{
			label:       layout.IntrinsicWidths{MinContent: 5, MaxContent: 20},
			description: layout.IntrinsicWidths{MinContent: 25, MaxContent: 75},
		}
		exec, pair, p := c.bind(t, mod)
		p.checkIntrinsic(t, exec, pair, 0, c.description)
	})
}

// Check the harness with a known stack.
func TestLabelledHarness(t *testing.T) {
	mod := formatterModule(t, stackScript)
	for _, c := range labelledCases() {
		if c.row {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			exec, pair, p := c.bind(t, mod)
			req := layout.ContainerRequest{Width: c.offer}
			p.checkIntrinsic(t, exec, pair, c.offer, c.bounds)
			p.measured = nil
			box, err := exec.Compose(t.Context(), pair, req)
			layouts := []labelledCall{{p.inputs[0], c.tracks[0]}, {p.inputs[1], c.tracks[1]}}
			if err != nil || len(p.measured) != 0 || !slices.Equal(p.laidOut, layouts) {
				t.Fatalf("composition: %v; calls %v, %v", err, p.measured, p.laidOut)
			}
			info, ok := box.Info()
			parts := box.Children()
			if !ok || info.Width != c.offer || info.Height != 20+c.gap || len(parts) != 3 || parts[2].Y != 10+c.gap {
				t.Fatalf("stack: %+v, %v", info, parts)
			}
		})
	}
}

// Both offers leave room for the description, but the 76 px label exceeds
// one third of the narrower offer.
func TestLabelledShowcase(t *testing.T) {
	factory, err := formatterModule(t, labelledScript).TwoBlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	pair, err := compose.NewContainer("labelled", fixedItems(t)...)
	if err != nil {
		t.Fatal(err)
	}
	binding := compose.FormatterBinding{Container: pair, Callback: factory(12)}
	exec := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{binding}})
	for _, tc := range []struct{ offer, minimum, height float32 }{
		{360, 200, 10}, // row
		{220, 112, 32}, // stack
	} {
		req := layout.ContainerRequest{Width: tc.offer}
		widths, err := exec.Intrinsic(t.Context(), pair, req)
		if err != nil || widths.MinContent != tc.minimum {
			t.Fatalf("offer %g: widths %+v, %v", tc.offer, widths, err)
		}
		box, err := exec.Compose(t.Context(), pair, req)
		if info, ok := box.Info(); err != nil || !ok || info.Width != tc.offer || info.Height != tc.height {
			t.Fatalf("offer %g: box %+v, %v", tc.offer, info, err)
		}
	}
}
