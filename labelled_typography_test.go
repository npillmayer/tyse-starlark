package tysestar

import (
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// Gentium Plus controls from TySE's TestExtensionLabelledFormatter. The
// reference tracks are explicit so only the script chooses the arrangement.
func TestLabelledScriptTypography(t *testing.T) {
	service := gentiumService(t)
	factory, err := formatterModule(t, labelledScript).TwoBlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	stack := labelledWidths(112.12890625, 681.982421875)
	for _, tc := range []struct {
		name, label, body string
		weight            int
		offer             float32
		bounds            layout.IntrinsicWidths
		tracks            [2]float32
		lines             [2]int
		row               bool
	}{
		{"bold-row", "Requires", fixtureDescription, 700, 360, labelledWidths(200.76953125, 770.623046875),
			[2]float32{76.640625, 271.359375}, [2]int{1, 3}, true},
		{"long-stack", "Operating system", fixtureDescription, 700, 360, stack,
			[2]float32{360, 360}, [2]int{1, 2}, false},
		{"regular-row", "Requires", fixtureDescription, 400, 220, labelledWidths(195.486328125, 765.33984375),
			[2]float32{71.357421875, 136.642578125}, [2]int{1, 6}, true},
		{"bold-stack", "Requires", fixtureDescription, 700, 220, stack,
			[2]float32{220, 220}, [2]int{1, 4}, false},
		{"wrapped-label", "Operating system", fixtureDescription, 700, 144, stack,
			[2]float32{144, 144}, [2]int{2, 6}, false},
		{"overflow", "Requires", "DocumentationConfiguration", 700, 220, labelledWidths(241.162109375, 241.162109375),
			[2]float32{220, 220}, [2]int{1, 1}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			label := prepareParagraph(t, service, tc.label, tc.weight)
			body := prepareParagraph(t, service, tc.body, 400)
			c := labelledCase{offer: tc.offer, gap: 12, bounds: tc.bounds, row: tc.row, tracks: tc.tracks}
			box := c.compareTypography(t, service, factory(c.gap), label, body)
			checkLabelledParagraphs(t, box, tc.lines)
		})
	}
}

func (c labelledCase) compareTypography(t *testing.T, service *compose.LayoutService, script compose.ContainerFormatter, label, body compose.Content) compose.Box {
	t.Helper()
	pair, err := compose.NewContainer("labelled", label, body)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := compose.NewContainer("reference", label, body)
	if err != nil {
		t.Fatal(err)
	}
	exec := testExecution(t, compose.ExecutionConfig{
		Services: []*compose.LayoutService{service},
		Formatters: []compose.FormatterBinding{
			{Container: pair, Callback: script},
			{Container: reference, Callback: compose.FormatterFunc(c.packReference)},
		},
	})
	req := layout.ContainerRequest{Width: c.offer}
	widths, err := exec.Intrinsic(t.Context(), pair, req)
	if err != nil || widths != c.bounds {
		t.Fatalf("widths %+v, %v; want %+v", widths, err, c.bounds)
	}
	got, err := exec.Compose(t.Context(), pair, req)
	if err != nil {
		t.Fatal(err)
	}
	want, err := exec.Compose(t.Context(), reference, req)
	if err != nil {
		t.Fatal(err)
	}
	checkLabelledBox(t, got, want)
	info, _ := got.Info()
	occupied := max(c.offer, c.bounds.MinContent)
	if info.Width != c.offer || info.AllocationBounds.W != occupied || info.ContentBounds.W != occupied || got.Fragmentation().Valid() {
		t.Fatalf("expected indivisible %g px block occupying %g px, got %+v", c.offer, occupied, info)
	}
	if fits, err := layout.BoxFits(got, c.offer, info.Height); err != nil || fits != (occupied == c.offer) {
		t.Fatalf("fit: %t, %v", fits, err)
	}
	return got
}

func checkLabelledParagraphs(t *testing.T, box compose.Box, lines [2]int) {
	t.Helper()
	const lineHeight = 29.296875
	parts := box.Children()
	if len(parts) != 3 {
		t.Fatalf("got %d placements, want two paragraphs and a spacer", len(parts))
	}
	for i, count := range lines {
		child := parts[2*i].Box
		info, _ := child.Info()
		if info.Height != float32(count)*lineHeight {
			t.Fatalf("slot %d: height %g, want %d lines", i, info.Height, count)
		}
		// An overflowing paragraph can sit inside an assigned-width wrapper.
		retained := 0
		err := layout.WalkBox(child, func(v layout.BoxVisit) error {
			a, err := v.Box.Attachment()
			if err != nil {
				return err
			}
			for _, p := range a.Paragraphs {
				if !p.Owner.Valid() || a.Payload == nil {
					t.Fatalf("slot %d: lost paragraph owner or payload", i)
				}
				retained++
			}
			return nil
		})
		if err != nil || retained != 1 {
			t.Fatalf("slot %d: retained %d paragraphs, %v", i, retained, err)
		}
	}
}
