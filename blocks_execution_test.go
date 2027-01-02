package tysestar

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

const entriesScript = `
inputs = (blocks.one_or_more("entries"),)
def intrinsic(r):
    bounds = [r.intrinsic(item) for item in r.args.entries]
    return compose.widths(max([w.min_content for w in bounds]),
                          max([w.max_content for w in bounds]))
def compose_box(r):
    return compose.vbox(*[r.layout_at(item, r.width) for item in r.args.entries])
`

func TestBlockFormatterConcurrentExecutions(t *testing.T) {
	factory := checkedBlocks(t, formatterModule(t, entriesScript))
	for _, tc := range []struct {
		name           string
		count          int
		offer, natural float32
	}{{"one", 1, 200, 76}, {"two", 2, 360, 112}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			exec, host := bindBlocks(t, factory, compose.ExecutionConfig{}, fixedItems(t)[:tc.count]...)
			for range 10 {
				q := layout.ContainerRequest{Width: tc.offer}
				box, err := exec.Compose(t.Context(), host, q)
				if info, ok := box.Info(); err != nil || !ok || info.Width != tc.offer || info.Height != 10*float32(tc.count) {
					t.Fatalf("composition: %+v, %v", info, err)
				}
				w, err := exec.Intrinsic(t.Context(), host, q)
				if err != nil || w.MinContent != tc.natural || w.MaxContent != tc.natural {
					t.Fatalf("measurement: %+v, %v", w, err)
				}
			}
		})
	}
}

func TestBlockFormatterIntegrity(t *testing.T) {
	const script = `
inputs = (blocks.one("body"), blocks.optional("note"))
def intrinsic(r): return r.intrinsic(r.args.body)
def compose_box(r):
    if r.args.note == None or r.args.note != r.items[1]:
        fail("lost the empty note")
    a = r.layout_at(r.args.body, r.width)
    b = r.layout_at(r.args.note, r.width)
    return `
	service := gentiumService(t)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}}
	body := prepareParagraph(t, service, "Body", 400)
	note := prepareParagraph(t, service, "", 400)
	for _, tc := range []struct {
		name, result string
		want         error
	}{
		{"omitted empty", "a", content.ErrIncompleteComposition},
		{"duplicate", "compose.vbox(a, a, b)", content.ErrOverlappingContent},
		{"wrong width", "compose.hbox(a, b)", compose.ErrInvalidExtensionOutput},
		{"wrong type", "(a, b)", compose.ErrInvalidExtensionOutput},
		{"intact", "compose.vbox(a, b)", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := checkedBlocks(t, formatterModule(t, script+tc.result))
			exec, host := bindBlocks(t, factory, cfg, body, note)
			if tc.want != nil {
				rejectComposition(t, exec, host, tc.want)
				return
			}
			box, err := exec.Compose(t.Context(), host, layout.ContainerRequest{Width: 360})
			if err != nil || len(box.Children()) != 2 {
				t.Fatalf("expected both blocks: %v, %v", box, err)
			}
		})
	}
}

func TestBlockFormatterLifetime(t *testing.T) {
	// Only the test environment can lend a frozen script a previous trial's
	// view, tuple, service method or result.
	const src = `
inputs = (blocks.one_or_more("entries"),)
length_params = (params.length("gap", default=px(12)),)
def intrinsic(r):
    retain(r.params, r.params.gap)
    if saved() == None:
        save(r.args, r.args.entries, r.intrinsic)
        return r.intrinsic(r.args.entries[0])
    if r.width == px(1):
        save(r.args, r.args.entries, r.intrinsic)
        fail("abort measurement")
    return r.intrinsic(saved()[1][0])
def compose_box(r):
    retain(r.params, r.params.gap)
    if r.width == px(2):
        return r.layout_at(saved()[1][0], r.width)
    box = r.layout_at(r.args.entries[0], r.width)
    if saved() != None and len(saved()) == 4:
        return saved()[3]
    save(r.args, r.args.entries, r.layout_at, box)
    return box
`
	var saved starlark.Value = starlark.None
	env := predeclared()
	var params starlark.HasAttrs
	var gap starlark.HasAttrs
	env["retain"] = starlark.NewBuiltin("retain", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		if params == args[0] {
			t.Error("reused a previous request's parameter view")
		}
		params = args[0].(starlark.HasAttrs)
		gap = args[1].(starlark.HasAttrs)
		return starlark.None, nil
	})
	env["save"] = starlark.NewBuiltin("save", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		saved = args
		return starlark.None, nil
	})
	env["saved"] = starlark.NewBuiltin("saved", func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
		return saved, nil
	})
	cfg := Config{MaxSteps: 1000}
	globals, err := run(t.Context(), cfg, "lifetime", func(thread *starlark.Thread) (starlark.StringDict, error) {
		return starlark.ExecFileOptions(&syntax.FileOptions{}, thread, "lifetime.star", src, env)
	})
	if err != nil {
		t.Fatal(err)
	}
	factory := lengthFactory(t, checkedPlan(t, &Module{config: cfg, globals: globals}))
	service := gentiumService(t)
	exec, host := bindBlocks(t, factory, compose.ExecutionConfig{Services: []*compose.LayoutService{service}}, prepareParagraph(t, service, "Same", 400))
	checkExpired := func() {
		t.Helper()
		if _, err := params.Attr("gap"); !errors.Is(err, formatter.ErrClosed) || len(params.AttrNames()) != 0 {
			t.Errorf("saved parameter view: %v, %v", params.AttrNames(), err)
		}
		if px, err := gap.Attr("px"); err != nil || px != starlark.Float(12) {
			t.Errorf("detached length: %v, %v", px, err)
		}
		values := saved.(starlark.Tuple)
		if _, err := values[0].(starlark.HasAttrs).Attr("entries"); !errors.Is(err, formatter.ErrClosed) {
			t.Errorf("saved view: %v", err)
		}
		if _, err := starlark.Call(&starlark.Thread{}, values[2], nil, nil); !errors.Is(err, formatter.ErrClosed) {
			t.Errorf("saved method: %v", err)
		}
	}
	q := layout.ContainerRequest{Width: 360}
	if _, err := exec.Intrinsic(t.Context(), host, q); err != nil {
		t.Fatal(err)
	}
	checkExpired()
	if _, err := exec.Intrinsic(t.Context(), host, layout.ContainerRequest{Width: 1}); err == nil || !strings.Contains(err.Error(), "abort measurement") {
		t.Fatalf("expected failed measurement, got %v", err)
	}
	checkExpired()
	if _, err := exec.Compose(t.Context(), host, layout.ContainerRequest{Width: 2}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("layout accepted a handle from a failed measurement: %v", err)
	}
	checkExpired()
	if _, err := exec.Compose(t.Context(), host, q); err != nil {
		t.Fatal(err)
	}
	checkExpired()
	if _, err := exec.Intrinsic(t.Context(), host, q); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("measurement accepted a handle from composition: %v", err)
	}
	checkExpired()
	rejectComposition(t, exec, host, content.ErrIncompleteComposition)
}

func TestBlockFormatterWorkLimit(t *testing.T) {
	factory := checkedBlocks(t, formatterModule(t, entriesScript))
	exec, host := bindBlocks(t, factory, compose.ExecutionConfig{MaxWork: 2}, fixedItems(t)...)
	q := layout.ContainerRequest{Width: 360}
	w, measureErr := exec.Intrinsic(t.Context(), host, q)
	box, composeErr := exec.Compose(t.Context(), host, q)
	if w != (layout.IntrinsicWidths{}) || box.Valid() {
		t.Fatal("published partial result after service failure")
	}
	for _, err := range []error{measureErr, composeErr} {
		var eval *starlark.EvalError
		if !errors.Is(err, layout.ErrWorkLimit) || !errors.As(err, &eval) || !strings.Contains(err.Error(), "formatter.star:") {
			t.Fatalf("expected native cause and script traceback, got %v", err)
		}
	}
}

func TestBlockFormatterInterruption(t *testing.T) {
	const src = `
inputs = (blocks.one("body"),)
length_params = (params.length("threshold", default=px(100)),)
def intrinsic(r):
    for i in range(10000):
        pass
    return r.intrinsic(r.args.body)
def compose_box(r):
    if r.width == r.params.threshold:
        print("cancel")
    return r.layout_at(r.args.body, r.width)
`
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rt := NewRuntime(Config{MaxSteps: 500, Print: func(string) { cancel() }})
	m, err := rt.Eval(t.Context(), "interrupt.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	exec, host := bindBlocks(t, lengthFactory(t, checkedPlan(t, m)), compose.ExecutionConfig{}, fixedItems(t)[0])
	q := layout.ContainerRequest{Width: 100}
	_, measureErr := exec.Intrinsic(ctx, host, q)
	_, composeErr := exec.Compose(ctx, host, q)
	for want, err := range map[error]error{ErrStepLimit: measureErr, context.Canceled: composeErr} {
		var eval *starlark.EvalError
		if !errors.Is(err, want) || !errors.As(err, &eval) || !strings.Contains(err.Error(), "interrupt.star:") {
			t.Fatalf("expected %v and script traceback, got %v", want, err)
		}
	}
	if _, err := exec.Compose(t.Context(), host, layout.ContainerRequest{Width: 200}); err != nil {
		t.Fatalf("fresh trial after interruption: %v", err)
	}
}
