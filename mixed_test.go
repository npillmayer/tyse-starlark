package tysestar

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
)

// A native formatter with a distinctive placement between two scripted hosts.
type insetFactory struct{ spec signature.Spec }

func (f insetFactory) Signature() signature.Spec { return f.spec }

func (f insetFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	start, _, _ := slots.Range("paragraph")
	return insetParagraph{start}
}

type insetParagraph struct{ index int }

const inset = 12

func (p insetParagraph) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	w, err := r.Services.Intrinsic(r.Items[p.index], compose.IntrinsicRequest{Width: max(0, r.Width-inset)})
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return layout.IntrinsicWidths{MinContent: inset + w.MinContent, MaxContent: inset + w.MaxContent}, nil
}

func (p insetParagraph) Compose(r compose.ComposeRequest) (compose.Box, error) {
	child, err := r.Services.Layout(r.Items[p.index], compose.LayoutRequest{Width: r.ContentWidth - inset})
	if err != nil {
		return compose.Box{}, err
	}
	info, _ := child.Info()
	return compose.Compose(compose.CompositionSpec{
		Width: r.ContentWidth, Height: info.Height,
		Children: []compose.Placement{{Box: child, X: inset}},
	})
}

func TestAuthoredMixedFormatters(t *testing.T) {
	const html = `<section data-layout="glossary"><p><strong>Leading</strong></p><p>Distance</p></section>
	<section data-layout="inset"><p>Indented</p></section>
	<section data-layout="note"><p>Body</p><p>Footnote</p></section>
	<section data-layout="entries"><p>One</p><p>Two</p><p>Three</p></section>`
	spec, err := signature.New(signature.One("paragraph"))
	requireSuccess(t, err)
	factories := map[string]extensions.FormatterFactory{
		"glossary": sectionFactory(t, "glossary.star", glossarySource),
		"inset":    insetFactory{spec},
		"note":     sectionFactory(t, "note.star", noteSource),
		"entries":  sectionFactory(t, "entries.star", entriesSource),
	}
	doc, calls, err := declareHosts(t, html, func(src content.SourceInfo) (extensions.Definition, error) {
		for _, attr := range src.Attributes {
			if attr.Key == "data-layout" {
				return extensions.Definition{Name: attr.Val, Formatter: factories[attr.Val]}, nil
			}
		}
		return extensions.Definition{}, errors.New("missing data-layout")
	})
	requireSuccess(t, err)
	s := bindSections(t, doc, calls)
	want := []string{"Leading", "Distance", "Indented", "Body", "Footnote", "One", "Two", "Three"}
	for _, trial := range []struct {
		frame         string
		width         float32
		glossaryParts int
	}{{"wide", 360, 3}, {"narrow", 160, 2}} {
		page := s.page(t, trial.frame)
		if w := s.measure(t, trial.width); w.MinContent <= 0 || w.MaxContent < w.MinContent {
			t.Fatalf("%s: invalid document bounds %+v", trial.frame, w)
		}
		sections := selectedSections(t, page, 4)
		for i, count := range []int{trial.glossaryParts, 1, 2, 3} {
			box := sections[i].Interior()
			info, ok := box.Info()
			parts := box.Children()
			if !ok || info.Width != trial.width || len(parts) != count {
				t.Fatalf("%s section %d: %g px, %d children, want %g px and %d", trial.frame, i+1, info.Width, len(parts), trial.width, count)
			}
			switch {
			case i == 1:
				child, _ := parts[0].Box.Info()
				if parts[0].X != inset || child.Width != trial.width-inset {
					t.Fatalf("%s: missing native inset", trial.frame)
				}
			case i == 0 && count == 3:
				if parts[2].X <= 0 || parts[2].Y != 0 {
					t.Fatal("expected a glossary row")
				}
			default:
				if parts[1].X != 0 || parts[1].Y <= 0 {
					t.Fatalf("%s section %d: expected a stack", trial.frame, i+1)
				}
			}
		}
		if got, _ := selectedText(t, page); !slices.Equal(got, want) {
			t.Fatalf("%s: got %q, want %q", trial.frame, got, want)
		}
	}
}
