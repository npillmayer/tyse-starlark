package tysestar

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/length"
	"github.com/npillmayer/tyse-api/signature"
)

//go:embed testdata/labelled_lengths.star
var labelledLengthsSource string

// The document reports the maximum of the two entries. Observe each script's
// own bounds so that a wrong measurement of the narrower entry is visible.
type measuredEntry struct {
	extensions.FormatterFactory
	source content.SourceRef
	offer  float32
	bounds layout.IntrinsicWidths
}

func (e *measuredEntry) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	return entryFormatter{e.FormatterFactory.NewFormatter(slots), e}
}

type entryFormatter struct {
	compose.ContainerFormatter
	entry *measuredEntry
}

func (f entryFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	bounds, err := f.ContainerFormatter.(compose.IntrinsicFormatter).Intrinsic(r)
	f.entry.offer, f.entry.bounds = r.Width, bounds
	return bounds, err
}

func TestAuthoredLabelledLengths(t *testing.T) {
	const children = `<p style="font-weight:700">Requires</p><p>DocumentationConfiguration</p>`
	const html = `<section>` + children + `</section><section data-size-gap="20px">` + children + `</section>`
	plan := checkedPlan(t, formatterModule(t, labelledLengthsSource))
	var entries []*measuredEntry
	doc, calls, err := declareHosts(t, html, func(src content.SourceInfo) (extensions.Definition, error) {
		// Use the native test client's private convention for this fixture.
		var args []length.Argument
		for _, attr := range src.Attributes {
			if attr.Key == "data-size-gap" {
				gap, err := length.Parse(attr.Val)
				if err != nil {
					return extensions.Definition{}, err
				}
				args = append(args, length.Argument{Name: "gap", Value: gap})
			}
		}
		factory, err := plan.BindLengths(args...)
		if err != nil {
			return extensions.Definition{}, err
		}
		entry := &measuredEntry{FormatterFactory: factory, source: src.Source, offer: -1}
		entries = append(entries, entry)
		return extensions.Definition{Name: "entry", Formatter: entry}, nil
	})
	requireSuccess(t, err)
	if len(entries) != 2 {
		t.Fatalf("declared %d entries, want 2", len(entries))
	}
	s := bindSections(t, doc, calls)

	// Extract the original children independently for native packing. Both
	// paths use the same preparation, so paragraph owners must agree.
	native, err := compose.NewLayoutService(s.cfg.Prepared, s.cfg.Session, s.cfg.Fitter)
	requireSuccess(t, err)
	t.Cleanup(func() { requireSuccess(t, native.Close()) })
	body, err := compose.NewContent(s.cfg.Prepared, doc.Residual().Root)
	requireSuccess(t, err)
	hosts := authoredChildren(t, body, 2)

	// Fixed measurements from tyse-api's TestLengthLayout. The native
	// control packs explicit tracks without running a layout policy.
	type expected struct {
		gap, bound, left, right, x, y float32
	}
	type pageTrial struct {
		frame   string
		width   float32
		entries [2]expected
	}
	narrow := pageTrial{"entry", 330, [2]expected{
		{12, 329.802734375, 76.640625, 241.359375, 88.640625, 0},
		{20, 241.162109375, 330, 330, 0, 49.296875},
	}}
	wide := pageTrial{"wide", 360, [2]expected{
		{12, 329.802734375, 76.640625, 271.359375, 88.640625, 0},
		{20, 337.802734375, 76.640625, 263.359375, 96.640625, 0},
	}}
	type selection struct {
		page    *pagelayout.Page
		control [2]compose.Box
	}
	var saved []selection
	previous := float32(-1) // No measurement before the first composition.
	for _, trial := range []pageTrial{narrow, wide, narrow} {
		// Compose first. Each subsequent page gets the opposite offer
		// from the preceding measurement, changing the second arrangement.
		result := selection{page: s.page(t, trial.frame)}
		sections := selectedSections(t, result.page, 2)
		for i, entry := range entries {
			if entry.offer != previous {
				t.Fatalf("entry %d: unexpected measurement at %g during composition at %g", i, entry.offer, trial.width)
			}
		}
		maximum := max(trial.entries[0].bound, trial.entries[1].bound)
		if got := s.measure(t, trial.width); got != labelledWidths(maximum, maximum) {
			t.Fatalf("document at %g: measured %+v, want %g", trial.width, got, maximum)
		}
		previous = trial.width
		for i, want := range trial.entries {
			entry := entries[i]
			if entry.offer != trial.width || entry.bounds != labelledWidths(want.bound, want.bound) {
				t.Fatalf("entry %d measured %+v at %g, want %g at %g", i, entry.bounds, entry.offer, want.bound, trial.width)
			}
			info, ok := sections[i].Box().Info()
			parts := sections[i].Interior().Children()
			if !ok || info.Source != entry.source || len(parts) != 3 || parts[2].X != want.x || parts[2].Y != want.y {
				t.Fatalf("%g px, entry %d: source %v, placements %+v", trial.width, i, info.Source, parts)
			}
			c := labelledCase{offer: trial.width, gap: want.gap, row: want.y == 0, tracks: [2]float32{want.left, want.right}}
			items := authoredChildren(t, hosts[i], 2)
			result.control[i] = c.referenceBox(t, items, native)
			t.Logf("%g px, gap %g, bounds [%.9f, %.9f], description at (%g,%g)", trial.width, want.gap,
				entry.bounds.MinContent, entry.bounds.MaxContent, parts[2].X, parts[2].Y)
		}
		saved = append(saved, result)
	}
	requireSuccess(t, native.Close())
	requireSuccess(t, s.bindings.Close())
	requireSuccess(t, s.cfg.Session.Close())

	// Revisit every selection after all retries and cleanup. Compare the
	// whole tree, including child placements, allocations and source owners.
	wantText := []string{"Requires", "DocumentationConfiguration", "Requires", "DocumentationConfiguration"}
	for i, result := range saved {
		for j, section := range selectedSections(t, result.page, 2) {
			checkLabelledBox(t, section.Interior(), result.control[j])
			checkLabelledParagraphs(t, section.Interior(), [2]int{1, 1})
		}
		if got, _ := selectedText(t, result.page); !slices.Equal(got, wantText) {
			t.Fatalf("trial %d after cleanup: selected %q, want %q", i, got, wantText)
		}
	}
}

func (c labelledCase) referenceBox(t *testing.T, items []compose.Content, services ...*compose.LayoutService) compose.Box {
	t.Helper()
	pair, err := compose.NewContainer("reference", items...)
	requireSuccess(t, err)
	binding := compose.FormatterBinding{Container: pair, Callback: compose.FormatterFunc(c.packReference)}
	exec := testExecution(t, compose.ExecutionConfig{Services: services, Formatters: []compose.FormatterBinding{binding}})
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: c.offer})
	requireSuccess(t, err)
	requireSuccess(t, exec.Close())
	return box
}
