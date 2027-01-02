package tysestar

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
	"go.starlark.net/starlark"
)

//go:embed testdata/glossary.star
var glossarySource string

//go:embed testdata/entries.star
var entriesSource string

//go:embed testdata/note.star
var noteSource string

func requireSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sectionFactory(t *testing.T, filename, script string) extensions.FormatterFactory {
	t.Helper()
	m, err := NewRuntime(Config{MaxSteps: 100_000}).Eval(t.Context(), filename, []byte(script))
	requireSuccess(t, err)
	return checkedBlocks(t, m)
}

// The application supplies one script for all sections. An aside inside a
// section is a Go producer, admitted only in a direct child position.
func declareSections(t *testing.T, body, filename, script string, producer compose.ContentProducer) (*content.Document, extensions.Declarations, error) {
	t.Helper()
	factory := sectionFactory(t, filename, script)
	return declareHosts(t, body, func(src content.SourceInfo) (extensions.Definition, error) {
		if src.Name == "aside" {
			heading := content.TextRequest{Text: "Notice", Style: src.TextStyle, Origin: content.GeneratedOrigin{Name: "heading"}}
			return extensions.Definition{Name: "notice", Prefix: &heading, Producer: producer}, nil
		}
		return extensions.Definition{Name: "section", Formatter: factory, DirectChild: "notice"}, nil
	})
}

func declareHosts(t *testing.T, body string, resolve func(content.SourceInfo) (extensions.Definition, error)) (*content.Document, extensions.Declarations, error) {
	t.Helper()
	const style = `<style>body,section,aside,p {margin:0; font-size:20px; hyphens:none}
	strong {font-weight:700; color:#903030}</style><body>`
	var seen extensions.Observations
	doc, err := content.Load(strings.NewReader(style+body+"</body>"), content.LoadOptions{
		SourceName: "sections.html",
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			if src.Name == "section" || src.Name == "aside" {
				seen.Hosts = append(seen.Hosts, src.Source)
			}
			return layout.Box{}, false, nil
		},
	})
	requireSuccess(t, err)
	seen.Document = doc.SourceID()
	calls, err := seen.Declare(t.Context(), doc, resolve)
	return doc, calls, err
}

const sectionFrames = `<style>
.sheet {width:400px; height:520px}
.frame {position:fixed; flow-from:main; left:0; top:0; height:500px}
</style><body>
<template id="wide" data-type="page"><div class="sheet">
    <div class="frame" style="width:360px"></div></div></template>
<template id="entry" data-type="page"><div class="sheet">
    <div class="frame" style="width:330px"></div></div></template>
<template id="narrow" data-type="page"><div class="sheet">
    <div class="frame" style="width:160px"></div></div></template>
<template id="compact" data-type="page"><div class="sheet">
    <div class="frame" style="width:64px"></div></div></template>
</body>`

func prepareSections(t *testing.T, doc *content.Document, calls extensions.Declarations) pagelayout.PaginationConfig {
	t.Helper()
	plan, err := pagelayout.Plan(doc)
	requireSuccess(t, err)
	catalog, err := template.Load(strings.NewReader(sectionFrames), template.LoadOptions{})
	requireSuccess(t, err)
	p, session, err := content.PrepareWithPrefixes(doc, gentiumBackend(t), calls.Prefixes()...)
	requireSuccess(t, calls.PreparationError(err))
	t.Cleanup(func() { requireSuccess(t, session.Close()) })
	return pagelayout.PaginationConfig{
		Plan: plan, Catalog: catalog, Prepared: p, Session: session, Fitter: prep.FittingAdapter(),
	}
}

type sectionTrials struct {
	cfg      pagelayout.PaginationConfig
	bindings extensions.Bindings
	run      *pagelayout.Pagination
}

func bindSections(t *testing.T, doc *content.Document, calls extensions.Declarations) sectionTrials {
	t.Helper()
	cfg := prepareSections(t, doc, calls)
	b, err := calls.Bind(t.Context(), cfg.Prepared, cfg.Session, cfg.Fitter)
	requireSuccess(t, err)
	t.Cleanup(func() { requireSuccess(t, b.Close()) })
	cfg.Interiors, cfg.Containers = b.Interiors, b.Containers()
	run, err := pagelayout.NewPagination(cfg)
	requireSuccess(t, calls.SetupError(doc, err))
	return sectionTrials{cfg, b, run}
}

func (s sectionTrials) page(t *testing.T, frame string) *pagelayout.Page {
	t.Helper()
	result, err := s.run.PageAttempt(t.Context(), s.run.InitialState(), frame)
	requireSuccess(t, s.bindings.TrialError(err))
	c := result.Candidate()
	if c == nil || !c.Successor().DocumentComplete() {
		t.Fatalf("%s: expected one complete page", frame)
	}
	return c.Page()
}

func (s sectionTrials) measure(t *testing.T, width float32) layout.IntrinsicWidths {
	t.Helper()
	cfg := s.cfg
	root := cfg.Prepared.Document().Residual().Root
	fitter, err := content.NewFitterWithInteriors(cfg.Prepared, cfg.Session, root, cfg.Interiors...)
	requireSuccess(t, err)
	w, err := fitter.MeasureIntrinsic(t.Context(), cfg.Prepared, cfg.Session,
		content.IntrinsicRequest{Width: width, Containers: cfg.Containers}, cfg.Fitter.(content.GroupMeasurer))
	requireSuccess(t, s.bindings.TrialError(err))
	return w
}

func selectedSections(t *testing.T, page *pagelayout.Page, count int) []content.SelectedBox {
	t.Helper()
	frames := page.Frames()
	if len(frames) != 1 || len(frames[0].Fragments()) != 1 {
		t.Fatal("expected one main-flow fragment")
	}
	sections := frames[0].Fragments()[0].SelectedRoot().Children()
	if len(sections) != count {
		t.Fatalf("selected %d sections, want %d", len(sections), count)
	}
	return sections
}

func sectionDecorations() paint.Decorations {
	return paint.Decorations{
		Page:  func(template.PageInfo) error { return nil },
		Frame: func(template.FrameInfo) error { return nil },
		Box:   func(content.FitContainer, layout.Rect) error { return nil },
	}
}

// The prefix belongs to the sequence in the aside's slot. It does not
// consume a separate argument in the enclosing script.
func notice(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		Prefix() (compose.Content, error)
		Keep(...compose.Content) (compose.Content, error)
		Sequence(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) != 1 {
		return compose.Content{}, errors.New("expected a notice with one paragraph")
	}
	heading, err := s.Prefix()
	if err != nil {
		return compose.Content{}, err
	}
	pair, err := s.Keep(heading, r.Inputs[0])
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(pair)
}

func TestAuthoredRoles(t *testing.T) {
	const single = `<section><p>First</p><p style="display:none">Hidden</p></section>`
	for _, tc := range []struct {
		name, file, script, second string
		count                      int
		texts                      []string
		prefixes                   int
	}{
		{"repeated", "entries.star", entriesSource,
			`<section><p>Second</p><aside><p>Inside</p></aside><p>Last</p></section>`,
			3, []string{"First", "Second", "Notice", "Inside", "Last"}, 1},
		{"optional", "note.star", noteSource,
			`<section><p>Second</p><p></p></section>`,
			2, []string{"First", "Second", ""}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			produced := 0
			producer := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
				produced++
				return notice(r)
			})
			doc, calls, err := declareSections(t, single+tc.second, tc.file, tc.script, producer)
			requireSuccess(t, err)
			if len(calls.Prefixes()) != tc.prefixes {
				t.Fatalf("expected %d prefixes", tc.prefixes)
			}
			s := bindSections(t, doc, calls)
			if len(s.bindings.Interiors) != 2 {
				t.Fatal("only the two sections should have document interiors")
			}
			for _, trial := range []struct {
				frame string
				width float32
			}{{"wide", 360}, {"narrow", 160}} {
				page := s.page(t, trial.frame)
				if w := s.measure(t, trial.width); w.MinContent <= 0 || w.MaxContent < w.MinContent {
					t.Fatalf("unexpected stack bounds %+v", w)
				}
				sections := selectedSections(t, page, 2)
				for i, count := range []int{1, tc.count} {
					stack := sections[i].Interior()
					info, ok := stack.Info()
					if !ok || info.Width != trial.width || len(stack.Children()) != count {
						t.Fatalf("section %d: %g px, %d children, want %g px and %d", i+1, info.Width, len(stack.Children()), trial.width, count)
					}
				}
				texts, headings := selectedText(t, page)
				if headings != tc.prefixes || !slices.Equal(texts, tc.texts) {
					t.Fatalf("%s: selected %q with %d generated headings, want %q with %d", trial.frame, texts, headings, tc.texts, tc.prefixes)
				}
			}
			if produced != tc.prefixes {
				t.Fatalf("producer ran %d times, want %d", produced, tc.prefixes)
			}
		})
	}
}

// A selected interior carries its own immutable paragraph records. Resolve
// the occurrence against that fragment, including any generated heading.
func selectedText(t *testing.T, page *pagelayout.Page) ([]string, int) {
	t.Helper()
	var texts []string
	headings := 0
	err := paint.WalkPage(t.Context(), page, sectionDecorations(), func(p paint.Paragraph, _ func(content.Box) error) error {
		fragment, err := prep.InspectFragment(p.Fragment)
		if err != nil {
			return err
		}
		group, ok := fragment.Group(p.Info.ID)
		if !ok || !p.Info.Complete {
			t.Fatal("expected a complete prepared paragraph")
		}
		input := group.Input
		if input.Generated.Valid() {
			if input.Generated.Name != "heading" || input.Text != "Notice" {
				t.Fatalf("unexpected generated content %+v", input.Generated)
			}
			headings++
		}
		texts = append(texts, input.Text)
		return nil
	})
	requireSuccess(t, err)
	return texts, headings
}

func checkSecondSection(t *testing.T, err error, op string, slot int) {
	t.Helper()
	var at *extensions.CallError
	if !errors.As(err, &at) || at.Op != op || at.Slot != slot || at.Name != "section" ||
		at.Source.Name != "sections.html" || at.Source.Path != "/html[1]/body[1]/section[2]" {
		t.Fatalf("expected %s failure at second section, slot %d, got %v", op, slot, err)
	}
}

const trialScript = `
inputs = (blocks.one_or_more("entries"),)
def intrinsic(r):
    return r.intrinsic(r.args.entries[0])
def compose_box(r):
    parts = []
    for i, item in enumerate(r.args.entries):
        width = px(0) if i == 1 and r.width == px(160) else r.width
        parts.append(r.layout_at(item, width))
    return compose.vbox(*parts)
`

func checkTrialFailure(t *testing.T, err error) {
	t.Helper()
	checkSecondSection(t, err, "compose", -1)
	var eval *starlark.EvalError
	if !errors.Is(err, compose.ErrInvalidRequest) || !errors.As(err, &eval) || !strings.Contains(eval.Backtrace(), "trial.star:") {
		t.Fatalf("expected invalid width and script traceback, got %v", err)
	}
}

func TestAuthoredLaterFailure(t *testing.T) {
	const first = `<section><p>First</p><aside><p>Inside</p></aside></section>`
	t.Run("declare", func(t *testing.T) {
		const second = `<section><p>Missing definition</p></section>`
		_, calls, err := declareSections(t, first+second, "glossary.star", glossarySource, compose.ProducerFunc(notice))
		checkSecondSection(t, err, "declare", 1)
		var count *signature.ArityError
		if !calls.Empty() || len(calls.Prefixes()) != 0 || !errors.As(err, &count) || count.Role != "definition" || count.Slot != 1 {
			t.Fatalf("expected missing definition and no declarations or prefixes, got %v", err)
		}
	})
	t.Run("extract", func(t *testing.T) {
		const second = `<section><p>Two</p>Direct text<p>Three</p></section>`
		producer := compose.ProducerFunc(func(compose.ProduceRequest) (compose.Content, error) {
			t.Fatal("ran the first producer before checking the second section")
			return compose.Content{}, nil
		})
		doc, calls, err := declareSections(t, first+second, "entries.star", entriesSource, producer)
		requireSuccess(t, err)
		cfg := prepareSections(t, doc, calls)
		b, err := calls.Bind(t.Context(), cfg.Prepared, cfg.Session, cfg.Fitter)
		defer func() { requireSuccess(t, b.Close()) }()
		checkSecondSection(t, err, "extract", 1)
		if !errors.Is(err, layout.ErrUnsupportedCapability) || b.Interiors != nil || b.Containers() != nil {
			t.Fatalf("expected unsupported anonymous block and no bindings, got %v", err)
		}
		requireSuccess(t, cfg.Session.Check(cfg.Prepared))
	})
	t.Run("compose", func(t *testing.T) {
		const html = `<section><p>First</p></section><section><p>Two</p><p>Three</p></section>`
		doc, calls, err := declareSections(t, html, "trial.star", trialScript, nil)
		requireSuccess(t, err)
		s := bindSections(t, doc, calls)
		result, err := s.run.PageAttempt(t.Context(), s.run.InitialState(), "narrow")
		checkTrialFailure(t, s.bindings.TrialError(err))
		if result.Candidate() != nil {
			t.Fatal("failed attempt returned a candidate")
		}
		selectedSections(t, s.page(t, "wide"), 2)
	})
}

func TestAuthoredLaterSpanFailure(t *testing.T) {
	const html = `<section><p>First</p></section>
	<section style="break-before:page"><p>Two</p><p>Three</p></section>`
	doc, calls, err := declareSections(t, html, "trial.star", trialScript, nil)
	requireSuccess(t, err)
	s := bindSections(t, doc, calls)

	// Each search uses a single template. The application holds all spans
	// until the entire document succeeds and its live resources close.
	var delivered []*pagelayout.Page
	paginate := func(frame string) (*pagelayout.Pagination, pagelayout.DocumentResult, error) {
		t.Helper()
		cfg := s.cfg
		cfg.Eligible = func(_ pagelayout.State, tmpl *template.Template) (bool, error) {
			return tmpl.ID() == frame, nil
		}
		run, err := pagelayout.NewPagination(cfg)
		requireSuccess(t, err)
		result, err := run.Paginate(t.Context(), run.InitialState())
		if err != nil || !result.Complete() {
			return run, result, s.bindings.TrialError(err)
		}
		requireSuccess(t, s.bindings.Close())
		requireSuccess(t, cfg.Session.Close())
		for _, span := range result.Spans() {
			_, err := span.Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
				delivered = append(delivered, page)
				return nil
			})
			requireSuccess(t, err)
		}
		return run, result, nil
	}

	run, failed, err := paginate("narrow")
	checkTrialFailure(t, err)
	state := failed.State().Info()
	if failed.Complete() || len(delivered) != 0 || state.Span != 2 || state.NextPage != 2 ||
		failed.LastSearch().Selected() != nil || failed.LastSearch().Outcome() != pagelayout.SearchFailed {
		t.Fatalf("failed document: complete=%t delivered=%d state=%+v outcome=%v", failed.Complete(), len(delivered), state, failed.LastSearch().Outcome())
	}
	spans := failed.Spans()
	if len(spans) != 1 || spans[0].Selected() == nil || len(spans[0].Selected().Pages()) != 1 {
		t.Fatal("expected exactly one retained selection for the first span")
	}
	first := spans[0].Selected().Pages()[0].Page()
	if text, _ := selectedText(t, first); first.Number() != 1 || !slices.Equal(text, []string{"First"}) {
		t.Fatalf("retained page %d: %q", first.Number(), text)
	}

	// An explicit attempt can use the retry state with another template.
	retry, err := run.PageAttempt(t.Context(), failed.State(), "wide")
	requireSuccess(t, s.bindings.TrialError(err))
	if c := retry.Candidate(); c == nil || !c.Successor().DocumentComplete() || c.Page().Number() != 2 {
		t.Fatal("wide retry did not complete the second page")
	}
	if text, _ := selectedText(t, retry.Candidate().Page()); !slices.Equal(text, []string{"Two", "Three"}) {
		t.Fatalf("retried second page: %q", text)
	}

	_, complete, err := paginate("wide")
	requireSuccess(t, err)
	if !complete.Complete() || len(delivered) != 2 || delivered[0].Number() != 1 || delivered[1].Number() != 2 {
		t.Fatalf("expected two pages in order after the successful run, delivered %d", len(delivered))
	}
}
