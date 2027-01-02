package tysestar

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/length"
)

type glossaryTrial struct {
	frame string
	width float32
	row   bool
}

func TestAuthoredGlossary(t *testing.T) {
	const html = `<section><p><strong>Leading</strong></p>
	<p>The distance between successive <strong>baselines</strong>.</p></section>`
	checkAuthoredGlossary(t, sectionFactory(t, "glossary.star", glossarySource), html, []glossaryTrial{
		{"wide", 360, true}, {"narrow", 160, false}, {"wide", 360, true},
	})
}

// Change only the default of the named formatter. Its row should match
// the original content-only glossary, down to the selected glyphs.
func glossaryLengthPlan(t *testing.T) BlockFormatterPlan {
	t.Helper()
	src := strings.Replace(labelledLengthsSource, "default=px(12)", "default=mm(3)", 1)
	return checkedPlan(t, formatterModule(t, src))
}

func gapArgument(t *testing.T, literal string) length.Argument {
	t.Helper()
	gap, err := length.Parse(literal)
	requireSuccess(t, err)
	return length.Argument{Name: "gap", Value: gap}
}

func TestGlossaryRoundedAdvance(t *testing.T) {
	// Adding the 3 mm gutter to this term rounds the next origin up.
	// Subtracting both unrounded advances would pack a 64.00001 px row.
	const html = `<section><p style="color:#903030">on</p><p><strong>A</strong></p></section>`
	plan := glossaryLengthPlan(t)
	for _, tc := range []struct {
		name    string
		factory extensions.FormatterFactory
	}{
		{"constant", sectionFactory(t, "glossary.star", glossarySource)},
		{"default", lengthFactory(t, plan)},
		{"override", lengthFactory(t, plan, gapArgument(t, "3mm"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkAuthoredGlossary(t, tc.factory, html, []glossaryTrial{{"compact", 64, true}})
		})
	}
}

func glossaryBlock(t *testing.T, width float32) compose.Content {
	t.Helper()
	box, err := compose.EmptyBox(width, 10)
	requireSuccess(t, err)
	item, err := compose.NewBoxContent(box, compose.BlockOptions{})
	requireSuccess(t, err)
	return item
}

// Fixed blocks isolate each cutoff. The short definition fits even below
// the one-third cutoff. The long one first fits well above that cutoff.
func TestGlossaryBoundaries(t *testing.T) {
	factory := checkedBlocks(t, formatterModule(t, glossarySource))
	const term = 21
	const gap float32 = 3 * 96 / 25.4
	x := roundUp(term + float64(gap))
	for _, tc := range []struct {
		name               string
		definition, cutoff float32
	}{
		{"one third", 10, 3 * term},
		{"minimum", 50, x + 50}, // exactly representable
	} {
		exec, host := bindBlocks(t, factory, compose.ExecutionConfig{}, glossaryBlock(t, term), glossaryBlock(t, tc.definition))
		for _, trial := range []struct {
			name  string
			width float32
			row   bool
		}{
			{"below", math.Nextafter32(tc.cutoff, 0), false},
			{"equal", tc.cutoff, true},
			{"above", math.Nextafter32(tc.cutoff, math.MaxFloat32), true},
		} {
			t.Run(tc.name+"/"+trial.name, func(t *testing.T) {
				req := layout.ContainerRequest{Width: trial.width}
				box, err := exec.Compose(t.Context(), host, req)
				requireSuccess(t, err)
				w, err := exec.Intrinsic(t.Context(), host, req)
				requireSuccess(t, err)
				bound, count := max(term, tc.definition), 2
				left, right := trial.width, trial.width
				if trial.row {
					bound, count = roundUp(float64(x)+float64(tc.definition)), 3
					left, right = term, -roundUp(float64(x)-float64(trial.width))
				}
				parts := box.Children()
				if w.MinContent != bound || w.MaxContent != bound || len(parts) != count {
					t.Fatalf("offer %g: bounds %+v and %d parts, want %g and %d", trial.width, w, len(parts), bound, count)
				}
				a, _ := parts[0].Box.Info()
				b, _ := parts[count-1].Box.Info()
				if a.Width != left || b.Width != right {
					t.Fatalf("offer %g: tracks %g and %g, want %g and %g", trial.width, a.Width, b.Width, left, right)
				}
			})
		}
	}
}

func TestGlossaryLengthBoundaries(t *testing.T) {
	// With the definition one step above 31 px, the unrounded sum fits
	// exactly one step below the first offer that can hold the packed row.
	const term = 21
	const gap float32 = 3 * 96 / 25.4
	definition := math.Nextafter32(31, math.MaxFloat32)
	advance := roundUp(term + float64(gap))
	cutoff := roundUp(float64(advance) + float64(definition))
	below := math.Nextafter32(cutoff, 0)
	if float64(below) != term+float64(gap)+float64(definition) {
		t.Fatal("fixture no longer distinguishes the rounded origin")
	}
	trials := []struct {
		name  string
		width float32
	}{
		{"below", below},
		{"equal", cutoff},
		{"above", math.Nextafter32(cutoff, math.MaxFloat32)},
	}
	plan := glossaryLengthPlan(t)
	items := []compose.Content{glossaryBlock(t, term), glossaryBlock(t, definition)}
	for _, tc := range []struct {
		name    string
		factory extensions.FormatterFactory
		gap     float32
		rows    [3]bool
	}{
		{"default", lengthFactory(t, plan), gap, [3]bool{false, true, true}},
		{"override", lengthFactory(t, plan, gapArgument(t, "3mm")), gap, [3]bool{false, true, true}},
		{"zero", lengthFactory(t, plan, gapArgument(t, "0")), 0, [3]bool{true, true, true}},
		{"wider", lengthFactory(t, plan, gapArgument(t, "80px")), 80, [3]bool{false, false, false}},
	} {
		exec, host := bindBlocks(t, tc.factory, compose.ExecutionConfig{}, items...)
		for i, trial := range trials {
			t.Run(tc.name+"/"+trial.name, func(t *testing.T) {
				offer := trial.width
				req := layout.ContainerRequest{Width: offer}
				box, err := exec.Compose(t.Context(), host, req)
				requireSuccess(t, err)
				w, err := exec.Intrinsic(t.Context(), host, req)
				requireSuccess(t, err)
				c := labelledCase{offer: offer, gap: tc.gap, row: tc.rows[i], tracks: [2]float32{offer, offer}}
				bound := definition
				x, y := float32(0), roundUp(10+float64(tc.gap))
				if c.row {
					x, y = roundUp(term+float64(tc.gap)), 0
					c.tracks = [2]float32{term, -roundUp(float64(x) - float64(offer))}
					bound = roundUp(float64(x) + float64(definition))
				}
				if w != labelledWidths(bound, bound) {
					t.Fatalf("offer %g: bounds %+v, want %g", offer, w, bound)
				}
				checkLabelledBox(t, box, c.referenceBox(t, items))
				second := box.Children()[2]
				info, _ := second.Box.Info()
				if second.X != x || second.Y != y || info.Width != c.tracks[1] {
					t.Fatalf("definition at (%g,%g), width %g, want (%g,%g), width %g", second.X, second.Y, info.Width, x, y, c.tracks[1])
				}
				t.Logf("offer %.12f: definition at (%.12f,%g), width %.12f", offer, second.X, second.Y, info.Width)
			})
		}
	}
}

func checkAuthoredGlossary(t *testing.T, factory extensions.FormatterFactory, html string, trials []glossaryTrial) {
	t.Helper()
	doc, calls, err := declareHosts(t, html, func(content.SourceInfo) (extensions.Definition, error) {
		return extensions.Definition{Name: "section", Formatter: factory}, nil
	})
	requireSuccess(t, err)
	s := bindSections(t, doc, calls)

	// The native control lays out the original paragraphs directly, outside
	// the extension service and with no formatter on the section.
	native, err := compose.NewLayoutService(s.cfg.Prepared, s.cfg.Session, s.cfg.Fitter)
	requireSuccess(t, err)
	t.Cleanup(func() { requireSuccess(t, native.Close()) })
	body, err := compose.NewContent(s.cfg.Prepared, doc.Residual().Root)
	requireSuccess(t, err)
	items := authoredChildren(t, authoredChildren(t, body, 1)[0], 2)

	type selection struct {
		page    *pagelayout.Page
		control compose.Box
		row     bool
	}
	var saved []selection
	for _, trial := range trials {
		// Start at the same cursor each time. Composition must work even
		// before the application asks for intrinsic bounds.
		page := s.page(t, trial.frame)
		got := s.measure(t, trial.width)
		want, control := nativeGlossary(t, native, items, trial.width, trial.row)
		if got != want {
			t.Fatalf("%s: measured %+v, want %+v", trial.frame, got, want)
		}
		saved = append(saved, selection{page, control, trial.row})
		t.Logf("%s: %g px, row=%t, bounds %+v", trial.frame, trial.width, trial.row, got)
	}
	requireSuccess(t, native.Close())
	requireSuccess(t, s.bindings.Close())
	requireSuccess(t, s.cfg.Session.Close())

	var first []pageGlyph
	for i, trial := range saved {
		box := selectedSections(t, trial.page, 1)[0].Interior()
		checkGlossaryPlacement(t, box, trial.control, trial.row)
		got := new(glyphRun)
		requireSuccess(t, paintty.WalkPage(t.Context(), trial.page, renderot.New(), sectionDecorations(), got.record))
		want := new(glyphRun)
		requireSuccess(t, paintty.WalkBox(t.Context(), trial.control, 0, 0, renderot.New(), sectionDecorations(), want.record))
		if len(got.glyphs) == 0 || len(got.glyphs) != len(want.glyphs) {
			t.Fatalf("trial %d: selected %d glyphs, native control has %d", i, len(got.glyphs), len(want.glyphs))
		}
		if len(got.faces) != 2 || got.glyphs[0].ink != (color.NRGBA{R: 0x90, G: 0x30, B: 0x30, A: 0xff}) {
			t.Fatalf("trial %d: expected two faces and a coloured term, got %d faces and %v", i, len(got.faces), got.glyphs[0].ink)
		}
		for j, glyph := range got.glyphs {
			if glyph != want.glyphs[j] {
				t.Fatalf("trial %d, glyph %d: got %+v, want %+v", i, j, glyph, want.glyphs[j])
			}
		}
		t.Logf("trial %d after cleanup: %d glyphs match the native control", i, len(got.glyphs))
		if i == 0 {
			first = got.glyphs
		} else if slices.Equal(got.glyphs, first) != trial.row {
			t.Fatalf("trial %d: expected only the wide trial to repeat the first placement", i)
		}
	}
}

// Use the fixture's expected tracks, independently of the script's branching
// and its geometry helpers. Explicit placement also avoids the script packers.
func nativeGlossary(t *testing.T, service *compose.LayoutService, items []compose.Content, offer float32, row bool) (layout.IntrinsicWidths, compose.Box) {
	t.Helper()
	measure := func(item compose.Content) layout.IntrinsicWidths {
		w, err := service.Intrinsic(t.Context(), item, compose.IntrinsicRequest{Width: offer})
		requireSuccess(t, err)
		return w
	}
	place := func(item compose.Content, width float32) compose.Box {
		selection, err := service.Layout(t.Context(), item, compose.LayoutRequest{Width: width})
		requireSuccess(t, err)
		return selection.Box()
	}
	a, b := measure(items[0]), measure(items[1])
	w := layout.IntrinsicWidths{MinContent: max(a.MinContent, b.MinContent), MaxContent: max(a.MaxContent, b.MaxContent)}
	left, right := offer, offer
	var x, y float32
	if row {
		const gap float32 = 3 * 96 / 25.4
		left = a.MaxContent
		x = roundUp(float64(left) + float64(gap))
		// The definition starts at the actual representable origin.
		right = -roundUp(float64(x) - float64(offer))
		w.MinContent = roundUp(float64(x) + float64(b.MinContent))
		w.MaxContent = roundUp(float64(x) + float64(b.MaxContent))
	}
	term, definition := place(items[0], left), place(items[1], right)
	top, _ := term.Info()
	bottom, _ := definition.Info()
	if !row {
		y = top.Height
	}
	box, err := compose.Compose(compose.CompositionSpec{
		Width: offer, Height: max(top.Height, y+bottom.Height),
		Children: []compose.Placement{{Box: term}, {Box: definition, X: x, Y: y}},
	})
	requireSuccess(t, err)
	return w, box
}

// Intrinsic bounds and published origins round outwards at layout precision.
func roundUp(px float64) float32 {
	n := float32(px)
	if float64(n) < px {
		return math.Nextafter32(n, float32(math.Inf(1)))
	}
	return n
}

func checkGlossaryPlacement(t *testing.T, box, control compose.Box, row bool) {
	t.Helper()
	size, ok := box.Info()
	want, _ := control.Info()
	parts := box.Children()
	if !ok || size.Width != want.Width || size.Height != want.Height || box.Fragmentation().Valid() {
		t.Fatalf("selected host %+v, want indivisible %g × %g", size, want.Width, want.Height)
	}
	if row {
		if len(parts) != 3 {
			t.Fatalf("expected a row with a gutter, got %d children", len(parts))
		}
		if gap, _ := parts[1].Box.Info(); gap.Width != float32(3*96/25.4) || gap.Height != 0 {
			t.Fatalf("expected a 3 mm gutter, got %+v", gap)
		}
		parts = []compose.Placement{parts[0], parts[2]}
	}
	if len(parts) != 2 {
		t.Fatalf("expected two paragraphs, got %d", len(parts))
	}
	for i, ref := range control.Children() {
		part := parts[i]
		a, _ := part.Box.Info()
		b, _ := ref.Box.Info()
		if part.X != ref.X || part.Y != ref.Y || a.Width != b.Width || a.Height != b.Height {
			t.Fatalf("paragraph %d at (%g,%g), %g × %g; want (%g,%g), %g × %g", i, part.X, part.Y, a.Width, a.Height, ref.X, ref.Y, b.Width, b.Height)
		}
	}
}

type pageGlyph struct {
	id          uint32
	face        string
	ink         color.NRGBA
	scale, x, y float64
}

type glyphRun struct {
	faces  map[*glyphot.Face]string
	glyphs []pageGlyph
}

// Match font resources across independent render results. Origins and glyph
// offsets are both in big points and already include the selected baselines.
func (g *glyphRun) record(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
	if g.faces == nil {
		g.faces = make(map[*glyphot.Face]string)
	}
	for i := span.Start; i < span.End; i++ {
		v, ok := r.Glyph(i)
		if !ok {
			return fmt.Errorf("missing glyph %d", i)
		}
		font, ok := r.Font(v.Font)
		if !ok {
			return fmt.Errorf("missing font for glyph %d", i)
		}
		face, ok := font.Instance.Face().(*glyphot.Face)
		if !ok {
			return fmt.Errorf("expected OpenType face for glyph %d", i)
		}
		if _, ok := g.faces[face]; !ok {
			g.faces[face] = face.Resource().SHA256()
		}
		g.glyphs = append(g.glyphs, pageGlyph{v.GlyphID, g.faces[face], v.Color, font.UnitsToBP, x + v.X, y + v.Y})
	}
	return nil
}
