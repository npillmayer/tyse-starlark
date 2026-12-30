package tysestar

import (
	_ "embed"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

//go:embed testdata/responsive.star
var responsiveScript string

// Measure at the containing width, but typeset at the selected track width.
func nativeResponsive(t *testing.T, service *compose.LayoutService, items []compose.Content, offer float32, row bool) (layout.IntrinsicWidths, compose.Box) {
	t.Helper()
	const gap = 12
	track := offer
	if row {
		track = (offer - gap) / 2
	}
	var widths layout.IntrinsicWidths
	var parts [3]compose.Box
	for i, item := range items {
		w, err := service.Intrinsic(t.Context(), item, compose.IntrinsicRequest{Width: offer})
		if err != nil {
			t.Fatal(err)
		}
		widths.MinContent = max(widths.MinContent, w.MinContent)
		widths.MaxContent = max(widths.MaxContent, w.MaxContent)
		selection, err := service.Layout(t.Context(), item, compose.LayoutRequest{Width: track})
		if err != nil {
			t.Fatal(err)
		}
		parts[2*i] = selection.Box()
	}
	space, pack := compose.VSpace, compose.VBox
	if row {
		space, pack = compose.HSpace, compose.HBox
		widths.MinContent = 2*widths.MinContent + gap
		widths.MaxContent = 2*widths.MaxContent + gap
	}
	var err error
	parts[1], err = space(gap)
	if err != nil {
		t.Fatal(err)
	}
	box, err := pack(parts[:]...)
	if err != nil {
		t.Fatal(err)
	}
	return widths, box
}

// Compare source owners and text bounds, not the identities of separate trials.
func checkResponsiveBox(t *testing.T, got, want compose.Box) float32 {
	t.Helper()
	info, ok := got.Info()
	expected, _ := want.Info()
	parts, reference := got.Children(), want.Children()
	if !ok || info != expected || len(parts) != 3 {
		t.Fatalf("assembly: %+v (%d parts), want %+v", info, len(parts), expected)
	}
	for i, p := range parts {
		q := reference[i]
		child, _ := p.Box.Info()
		native, _ := q.Box.Info()
		if p.X != q.X || p.Y != q.Y || child != native {
			t.Fatalf("part %d: %+v at (%g,%g), want %+v at (%g,%g)", i, child, p.X, p.Y, native, q.X, q.Y)
		}
		if i == 1 {
			continue
		}
		a, err := p.Box.Attachment()
		if err != nil {
			t.Fatal(err)
		}
		b, err := q.Box.Attachment()
		if err != nil {
			t.Fatal(err)
		}
		if a.Payload == nil || len(a.Paragraphs) != 1 || !slices.Equal(a.Paragraphs, b.Paragraphs) || !slices.Equal(a.Allocations, b.Allocations) {
			t.Fatalf("part %d: retained paragraphs %+v, want %+v", i, a.Paragraphs, b.Paragraphs)
		}
	}
	body, _ := parts[2].Box.Info()
	return body.Height
}

func TestResponsiveTypography(t *testing.T) {
	service := gentiumService(t)
	items := []compose.Content{
		prepareParagraph(t, service, "Requires", 700),
		prepareParagraph(t, service, fixtureDescription, 400),
	}
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}}
	exec, pair := bindFormatter(t, formatterModule(t, responsiveScript), cfg, items...)
	var heights []float32
	for _, trial := range []struct {
		offer float32
		row   bool
	}{{720, true}, {180, false}, {720, true}} {
		widths, box := nativeResponsive(t, service, items, trial.offer, trial.row)
		req := layout.ContainerRequest{Width: trial.offer}
		got, err := exec.Intrinsic(t.Context(), pair, req)
		if err != nil || got != widths {
			t.Fatalf("offer %g: widths %+v, %v; want %+v", trial.offer, got, err, widths)
		}
		result, err := exec.Compose(t.Context(), pair, req)
		if err != nil {
			t.Fatal(err)
		}
		heights = append(heights, checkResponsiveBox(t, result, box))
	}
	if heights[1] <= heights[0] || heights[2] != heights[0] {
		t.Fatalf("expected reflow then recovery, heights %v", heights)
	}
}

func TestResponsiveBreakpoint(t *testing.T) {
	exec, pair := formatterExecution(t, responsiveScript, compose.ExecutionConfig{})
	const threshold = 100 * 96 / 25.4
	below := float32(threshold)
	if float64(below) >= threshold {
		below = math.Nextafter32(below, 0)
	}
	// The adjacent offers straddle 100 mm. Both pack exactly with a 12 px gap.
	for _, tc := range []struct{ width, intrinsic, height float32 }{
		{below, 112, 32},
		{math.Nextafter32(below, 400), 236, 10},
	} {
		req := layout.ContainerRequest{Width: tc.width}
		w, err := exec.Intrinsic(t.Context(), pair, req)
		if err != nil || w.MinContent != tc.intrinsic || w.MaxContent != tc.intrinsic {
			t.Fatalf("offer %g: widths %+v, %v", tc.width, w, err)
		}
		box, err := exec.Compose(t.Context(), pair, req)
		if info, ok := box.Info(); err != nil || !ok || info.Width != tc.width || info.Height != tc.height {
			t.Fatalf("offer %g: %+v, %v", tc.width, info, err)
		}
	}
}

func TestResponsiveOverflow(t *testing.T) {
	exec, pair := formatterExecution(t, responsiveScript, compose.ExecutionConfig{})
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 80})
	info, ok := box.Info()
	if err != nil || !ok || info.Width != 80 || info.AllocationBounds.W != 112 {
		t.Fatalf("lost fixed child overflow: %+v, %v", info, err)
	}
}

func TestResponsiveRounding(t *testing.T) {
	exec, pair := formatterExecution(t, responsiveScript, compose.ExecutionConfig{})
	// The first track plus the gap crosses 256 px and rounds up half an ulp.
	offer := math.Nextafter32(500, 501)
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: offer})
	if box.Valid() || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
		t.Fatalf("inexact row: %v, %v", box, err)
	}
}

func TestInvalidTrack(t *testing.T) {
	const src = `
def compose_box(r):
    return r.layout_at(r.items[0], (r.width - r.params.gap) / 2)
`
	exec, pair := formatterExecution(t, src, compose.ExecutionConfig{})
	for _, width := range []float32{11, 12} {
		box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: width})
		var eval *starlark.EvalError
		if box.Valid() || !errors.Is(err, compose.ErrInvalidRequest) || !errors.As(err, &eval) {
			t.Fatalf("offer %g: %v, %v", width, box, err)
		}
	}
}
