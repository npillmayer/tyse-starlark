package tysestar

import (
	"errors"
	"os"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	dom "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// The same Gentium Plus faces and 20 px size as tyse-api's labelled example.
func gentiumBackend(t *testing.T) *prep.Backend {
	t.Helper()
	fonts := glyphot.Services{}
	load := func(path string) glyphing.FaceEntry {
		t.Helper()
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			t.Skipf("missing Gentium Plus fixture: %s", path)
		}
		face, err := fonts.Load(t.Context(), path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return face
	}
	regular := load("../opentype/testdata/fonts/GentiumPlus-R.ttf")
	bold := load("../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf")
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: regular.Resource.ID(), Size: 15 * dimen.BP,
		Faces: []glyphing.FaceEntry{regular, bold},
		Rules: []glyphing.SelectedRule{{Weight: 700, ResourceID: bold.Resource.ID()}},
	}, fonts)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) {
		return glyphot.NewStream(32)
	}})
	if err != nil {
		t.Fatal(err)
	}
	return backend
}

func gentiumService(t *testing.T) *compose.LayoutService {
	t.Helper()
	service, err := compose.NewTextService(gentiumBackend(t), prep.FittingAdapter())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	return service
}

func prepareParagraph(t *testing.T, service *compose.LayoutService, text string, weight int) compose.Content {
	t.Helper()
	style := textstyle.Initial()
	style.FontSize, style.Weight, style.Hyphens = 20*dom.PX, weight, "none"
	item, err := service.PrepareText(t.Context(), compose.TextRequest{
		Text: text, Style: style, Origin: compose.GeneratedOrigin{Name: "labelled"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

// Use layout-precision geometry for both the decision and the row bounds.
const labelledProbe = `
def intrinsic(r):
    label, description = r.items
    a = r.intrinsic(label)
    b = r.intrinsic(description)
    natural = a.max_content
    available = compose.remaining(r.width, natural, r.params.gap)
    row = (natural > px(0) and 3 * natural <= r.width and
           available > px(0) and available >= b.min_content)
    return `

// Each probe returns a real width pair through the same formatter contract.
// The decision probe returns the selected arrangement's intrinsic widths.
func probeWidths(t *testing.T, service *compose.LayoutService, pair compose.Container, offer float32, expression string) layout.IntrinsicWidths {
	t.Helper()
	mod, err := NewRuntime(Config{MaxSteps: 1000}).Eval(t.Context(), "labelled.star", []byte(labelledProbe+expression))
	if err != nil {
		t.Fatal(err)
	}
	callback := twoBlockFormatter{module: mod, gap: 12}
	exec, err := compose.NewExecution(compose.ExecutionConfig{
		Services:   []*compose.LayoutService{service},
		Formatters: []compose.FormatterBinding{{Container: pair, Callback: callback}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := exec.Intrinsic(t.Context(), pair, layout.ContainerRequest{Width: offer})
	if err := errors.Join(err, exec.Close()); err != nil {
		t.Fatal(err)
	}
	return got
}

const fixtureDescription = "A working installation of Go and access to the application's configuration directory."

func TestLabelledTypography(t *testing.T) {
	service := gentiumService(t)
	body := prepareParagraph(t, service, fixtureDescription, 400)
	for _, tc := range []struct {
		label          string
		weight         int
		offer, natural float32
		row            bool
	}{
		{"Requires", 700, 360, 76.640625, true},
		{"Operating system", 700, 360, 152.6171875, false},
		{"Requires", 400, 220, 71.357421875, true},
		{"Requires", 700, 220, 76.640625, false},
	} {
		label := prepareParagraph(t, service, tc.label, tc.weight)
		pair, err := compose.NewContainer("labelled", label, body)
		if err != nil {
			t.Fatal(err)
		}
		measure := func(item compose.Content, expr string) layout.IntrinsicWidths {
			t.Helper()
			want, err := service.Intrinsic(t.Context(), item, compose.IntrinsicRequest{Width: tc.offer})
			if err != nil {
				t.Fatal(err)
			}
			if got := probeWidths(t, service, pair, tc.offer, expr); got != want {
				t.Fatalf("%s: Starlark %+v, native %+v", expr, got, want)
			}
			return want
		}
		a, b := measure(label, "a"), measure(body, "b")
		if a.MaxContent != tc.natural || b.MinContent != 112.12890625 {
			t.Fatalf("%q weight %d: unexpected fixture measurements %+v, %+v", tc.label, tc.weight, a, b)
		}
		checkArrangement(t, service, pair, tc.offer, a, b, tc.row)
		t.Logf("%q weight %d at %g px: natural=%g, description minimum=%g, row=%t", tc.label, tc.weight, tc.offer, a.MaxContent, b.MinContent, tc.row)
	}
}

func checkArrangement(t *testing.T, service *compose.LayoutService, pair compose.Container, offer float32, a, b layout.IntrinsicWidths, row bool) {
	t.Helper()
	const decision = `(compose.widths(compose.extent(natural, r.params.gap, b.min_content),
                           compose.extent(natural, r.params.gap, b.max_content))
            if row else compose.widths(max(a.min_content, b.min_content), max(a.max_content, b.max_content)))`
	want := layout.IntrinsicWidths{MinContent: max(a.MinContent, b.MinContent), MaxContent: max(a.MaxContent, b.MaxContent)}
	if row {
		want = layout.IntrinsicWidths{MinContent: a.MaxContent + 12 + b.MinContent, MaxContent: a.MaxContent + 12 + b.MaxContent}
	}
	if got := probeWidths(t, service, pair, offer, decision); got != want {
		t.Fatalf("offer %g: got %+v, want %+v (row=%t)", offer, got, want, row)
	}
}
