package tysestar_test

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-starlark"
)

//go:embed testdata/entries.star
var entries []byte

// The host supplies one trusted module. The service binds its repeated
// entries role separately for each section of the document.
func ExampleModule_BlockFormatter() {
	ctx := context.Background()
	rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
	mod, err := rt.Eval(ctx, "entries.star", entries)
	check(err)
	factory, err := mod.BlockFormatter()
	check(err)

	const html = `<body>
	<section><p>Birch</p></section>
	<section><p>Alder</p><p>Willow</p></section></body>`
	var seen extensions.Observations
	doc, err := content.Load(strings.NewReader(html), content.LoadOptions{
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			if src.Name == "section" {
				seen.Hosts = append(seen.Hosts, src.Source)
			}
			return layout.Box{}, false, nil
		},
	})
	check(err)
	seen.Document = doc.SourceID()
	calls, err := seen.Declare(ctx, doc, func(content.SourceInfo) (extensions.Definition, error) {
		return extensions.Definition{Name: "stack", Formatter: factory}, nil
	})
	check(err)

	backend := exampleLines{} // One 20 px line per word in this example.
	p, session, err := content.PrepareWithPrefixes(doc, backend, calls.Prefixes()...)
	check(calls.PreparationError(err))
	defer func() { check(session.Close()) }()
	b, err := calls.Bind(ctx, p, session, backend)
	check(err)
	defer func() { check(b.Close()) }()

	fitter, err := content.NewFitterWithInteriors(p, session, doc.Residual().Root, b.Interiors...)
	check(err)
	fits, err := content.Fit(ctx, p, session, fitter, content.FitRequest{
		Width: 240, Complete: true, Containers: b.Containers(),
	}, backend)
	check(b.TrialError(err))
	if len(fits) != 1 || !fits[0].Complete() {
		panic("expected a complete document")
	}
	for i, section := range fits[0].Fragment().SelectedRoot().Children() {
		stack := section.Interior()
		info, _ := stack.Info()
		fmt.Printf("Stack %d measures %g × %g px\n", i+1, info.Width, info.Height)
	}
	// Output:
	// Stack 1 measures 240 × 20 px
	// Stack 2 measures 240 × 40 px
}

// This example only lays out short, single-word paragraphs. The authored
// page tests use the typography backend with real shaping and line breaking.
type exampleLines struct{}
type exampleWord string

func (*exampleWord) Release() error            { return nil }
func (w exampleWord) Clone() layout.FitPayload { return w }

func (exampleLines) Preflight([]content.GroupInput) error { return nil }
func (exampleLines) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	word := exampleWord(g.Text)
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &word}, nil
}

func (exampleLines) MeasureGroup(_ context.Context, h content.GroupHandle, _ content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	width := 10 * float32(len(*h.(*exampleWord)))
	return layout.IntrinsicWidths{MinContent: width, MaxContent: width}, nil
}

func (exampleLines) FitGroup(_ context.Context, h content.GroupHandle, _ content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	word := *h.(*exampleWord)
	if !yield(layout.ParagraphAlternative{
		End: layout.ParagraphPosition{Offset: uint64(len(word))}, Complete: true,
		Extent: layout.InlineExtent{W: 10 * float32(len(word)), H: 20}, Output: word,
	}) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
