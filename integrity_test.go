package tysestar

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/boxes"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

const layoutBoth = `
def compose_box(r):
    first, second = r.items
    a = r.layout_at(first, r.width)
    b = r.layout_at(second, r.width)
    return `

func rejectComposition(t *testing.T, exec *compose.Execution, pair compose.Container, want error) {
	t.Helper()
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 360})
	var ext *layout.ExtensionError
	if box.Valid() || !errors.Is(err, want) || !errors.As(err, &ext) || ext.Capability != pair.Capability() {
		t.Fatalf("got %v, %v; want no box and %v for this formatter", box, err, want)
	}
}

func TestCompositionIntegrity(t *testing.T) {
	// Both assigned boxes measure 360 × 10, but only b covers the second input.
	for _, tc := range []struct {
		name, result string
		want         error
	}{
		{"omitted", "a", content.ErrIncompleteComposition},
		{"same geometry", "compose.vbox(a, a)", content.ErrOverlappingContent},
		{"empty substitute", "compose.vbox(a, compose.empty_box(b.width, b.height))", content.ErrIncompleteComposition},
		{"wrong type", "(a, b)", compose.ErrInvalidExtensionOutput},
		{"wrong width", "compose.hbox(a, b)", compose.ErrInvalidExtensionOutput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, pair := formatterExecution(t, layoutBoth+tc.result, compose.ExecutionConfig{})
			rejectComposition(t, exec, pair, tc.want)
		})
	}
}

func TestCompositionDiscardedTrials(t *testing.T) {
	const src = `
def compose_box(r):
    first, second = r.items
    r.layout_at(first, r.width)
    a = r.layout_at(first, px(140))
    b = r.layout_at(second, px(208))
    r.layout_at(second, r.width)
    row = compose.hbox(a, compose.hspace(r.params.gap), b)
    return compose.vbox(compose.vspace(px(3)), row)
`
	exec, pair := formatterExecution(t, src, compose.ExecutionConfig{})
	box, err := exec.Compose(t.Context(), pair, layout.ContainerRequest{Width: 360})
	if info, ok := box.Info(); err != nil || !ok || info.Width != 360 || info.Height != 13 {
		t.Fatalf("nested row: %+v, %v", info, err)
	}
}

func TestCompositionUnissuedResults(t *testing.T) {
	service := gentiumService(t)
	paragraph := func() compose.Content { return prepareParagraph(t, service, "Same", 400) }
	first, second := paragraph(), paragraph()
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}}
	for _, tc := range []struct {
		name   string
		prior  compose.Content
		result string
	}{
		{"stale", second, "compose.vbox(a, prior)"},
		{"foreign", paragraph(), "compose.vbox(a, b, prior)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selection, err := service.Layout(t.Context(), tc.prior, compose.LayoutRequest{Width: 360})
			if err != nil {
				t.Fatal(err)
			}
			// Only the test environment can lend a previous result to a frozen script.
			env := predeclared()
			env["prior"], err = boxes.WrapAtWidth(selection.Box(), 360)
			if err != nil {
				t.Fatal(err)
			}
			globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, &starlark.Thread{}, "prior.star", layoutBoth+tc.result, env)
			if err != nil {
				t.Fatal(err)
			}
			exec, pair := bindFormatter(t, &Module{globals: globals}, cfg, first, second)
			rejectComposition(t, exec, pair, content.ErrIncompleteComposition)
		})
	}
}

func authoredChildren(t *testing.T, parent compose.Content, count int) []compose.Content {
	t.Helper()
	items, err := parent.Items()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != count {
		t.Fatalf("got %d children, want %d", len(items), count)
	}
	children := make([]compose.Content, len(items))
	for i, item := range items {
		children[i], err = item.Content()
		if err != nil {
			t.Fatal(err)
		}
	}
	return children
}

func authoredHost(t *testing.T) (*content.PreparedSnapshot, *content.PreparationSession, compose.Content) {
	t.Helper()
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none"><section><div>First</div><div></div></section></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, gentiumBackend(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	root := doc.Residual().Root
	whole, err := compose.NewContent(prepared, root)
	if err != nil {
		t.Fatal(err)
	}
	return prepared, session, authoredChildren(t, whole, 1)[0]
}

func TestCompositionAuthoredInterior(t *testing.T) {
	prepared, session, host := authoredHost(t)
	root := prepared.Document().Residual().Root
	items := authoredChildren(t, host, 2)
	reversed, err := compose.NewContainer("labelled", items[1], items[0])
	if err != nil {
		t.Fatal(err)
	}
	if in, err := reversed.BindInterior(host); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
		t.Fatalf("reordered authored children: %v", err)
	}

	for _, tc := range []struct {
		name, result string
		want         error
	}{
		{"omit empty", "a", content.ErrIncompleteComposition},
		{"replace empty", "compose.vbox(a, compose.empty_box(b.width, b.height))", content.ErrIncompleteComposition},
		{"duplicate", "compose.vbox(a, a, b)", content.ErrOverlappingContent},
		{"intact", "compose.vbox(a, b)", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The document fitter lends the ordered children; no standalone service.
			exec, pair := bindFormatter(t, formatterModule(t, layoutBoth+tc.result), compose.ExecutionConfig{}, items...)
			interior, err := pair.BindInterior(host)
			if err != nil {
				t.Fatal(err)
			}
			fitter, err := content.NewFitterWithInteriors(prepared, session, root, interior)
			if err != nil {
				t.Fatal(err)
			}
			req := content.FitRequest{Width: 360, Complete: true, Containers: exec}
			all, err := content.Fit(t.Context(), prepared, session, fitter, req, prep.FittingAdapter())
			if tc.want != nil {
				if len(all) != 0 || !errors.Is(err, tc.want) {
					t.Fatalf("got %d fits, %v; want %v", len(all), err, tc.want)
				}
			} else if err != nil || len(all) != 1 || !all[0].Complete() {
				t.Fatalf("expected complete fit, got %d fits, %v", len(all), err)
			}
		})
	}
}
