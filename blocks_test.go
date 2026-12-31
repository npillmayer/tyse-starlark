package tysestar

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
	"go.starlark.net/starlark"
)

const blockExports = "def intrinsic(r): return None\ndef compose_box(r): return None\n"

func checkedBlocks(t *testing.T, m *Module) extensions.FormatterFactory {
	t.Helper()
	factory, err := m.BlockFormatter()
	if err != nil {
		t.Fatal(err)
	}
	return factory
}

func bindBlocks(t *testing.T, factory extensions.FormatterFactory, cfg compose.ExecutionConfig, items ...compose.Content) (*compose.Execution, compose.Container) {
	t.Helper()
	slots, err := factory.Signature().Bind(len(items))
	if err != nil {
		t.Fatal(err)
	}
	host, err := compose.NewContainer("blocks", items...)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Formatters = []compose.FormatterBinding{{Container: host, Callback: factory.NewFormatter(slots)}}
	return testExecution(t, cfg), host
}

func TestBlockFormatterExports(t *testing.T) {
	const inputs = "inputs = (blocks.one('body'),)\n"
	for _, tc := range []struct{ src, name string }{
		{blockExports, "inputs"},
		{inputs + "compose_box = len", "intrinsic"},
		{inputs + "intrinsic = None", "intrinsic"},
		{inputs + "intrinsic = len", "compose_box"},
		{inputs + "intrinsic = len\ncompose_box = 42", "compose_box"},
	} {
		factory, err := formatterModule(t, tc.src).BlockFormatter()
		if factory != nil || !errors.Is(err, ErrLookup) || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("%q: expected lookup error for %s, got %v", tc.src, tc.name, err)
		}
	}
}

func TestBlockFormatterDeclarations(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"[blocks.one('a')]", "tuple"},
		{"blocks.one('a')", "tuple"},
		{"()", "at least one"},
		{"('name',)", "inputs[0]"},
		{"(blocks.one('a'), None)", "inputs[1]"},
		{"(blocks.one('A'),)", "invalid role name"},
		{"(blocks.one('a'), blocks.optional('a'))", "duplicate"},
		{"(blocks.optional('a'), blocks.one('b'))", "must come last"},
		{"(blocks.one_or_more('a'), blocks.zero_or_more('b'))", "must come last"},
		{"(blocks.one('for'),)", "keyword"},
		{"(blocks.zero_or_more('class'),)", "keyword"},
	} {
		m := formatterModule(t, "inputs = "+tc.expr+"\n"+blockExports)
		if factory, err := m.BlockFormatter(); factory != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: expected %q, got %v", tc.expr, tc.want, err)
		}
	}
	rt := NewRuntime(Config{MaxSteps: 1000})
	for _, expr := range []string{"blocks.one(1)", "blocks.optional()", "blocks.one_or_more('a','b')", "blocks.zero_or_more(x='b')"} {
		_, err := rt.Eval(t.Context(), "invalid.star", []byte("inputs = ("+expr+",)"))
		var eval *starlark.EvalError
		if !errors.As(err, &eval) || !strings.Contains(err.Error(), "invalid.star:1:") {
			t.Errorf("%s: expected constructor error with traceback, got %v", expr, err)
		}
	}
}

func TestBlockFormatterBudget(t *testing.T) {
	const src = "inputs = (blocks.one('a'), blocks.one('b'))\n" + blockExports
	m, err := NewRuntime(Config{}).Eval(t.Context(), "unlimited.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if factory, err := m.BlockFormatter(); factory != nil || err == nil || !strings.Contains(err.Error(), "MaxSteps") {
		t.Fatalf("unlimited module accepted: %v", err)
	}
	if _, err := m.TwoBlockFormatter(); err != nil {
		t.Fatalf("two-block compatibility: %v", err)
	}
	if _, err := NewRuntime(Config{MaxSteps: 1}).Eval(t.Context(), "limited.star", []byte(src)); !errors.Is(err, ErrStepLimit) {
		t.Fatalf("expected a step limit during evaluation, got %v", err)
	}
}

func TestBlockFormatterRoles(t *testing.T) {
	const script = `
inputs = (%s,)
def ordered(r):
    if hasattr(r, "params") or dir(r.args) != %s:
        fail("unexpected surface", dir(r), dir(r.args))
    items = %s
    if items != r.items:
        fail("different handles", items, r.items)
    return items

def intrinsic(r):
    return r.intrinsic(ordered(r)[-1])

def compose_box(r):
    return compose.vbox(*[r.layout_at(item, r.width) for item in ordered(r)])
`
	const optional = "blocks.one('body'), blocks.optional('note')"
	const repeated = "blocks.one('title'), blocks.zero_or_more('entries')"
	for _, tc := range []struct {
		name, inputs, names, ordered string
		count                        int
	}{
		{"pair", "blocks.one('term'), blocks.one('definition')", "['definition','term']", "(r.args.term, r.args.definition)", 2},
		{"absent", optional, "['body','note']", "(r.args.body,) if r.args.note == None else ()", 1},
		{"present", optional, "['body','note']", "(r.args.body, r.args.note)", 2},
		{"empty tuple", repeated, "['entries','title']", "(r.args.title,) + r.args.entries", 1},
		{"singleton tuple", repeated, "['entries','title']", "(r.args.title,) + r.args.entries", 2},
		{"one", "blocks.one_or_more('entries')", "['entries']", "r.args.entries", 1},
		{"many", "blocks.one_or_more('entries')", "['entries']", "r.args.entries", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := checkedBlocks(t, formatterModule(t, fmt.Sprintf(script, tc.inputs, tc.names, tc.ordered)))
			exec, host := bindBlocks(t, factory, compose.ExecutionConfig{}, fixedItems(t)[:tc.count]...)
			want := []float32{76, 112}[tc.count-1]
			if w, err := exec.Intrinsic(t.Context(), host, layout.ContainerRequest{}); err != nil || w.MinContent != want || w.MaxContent != want {
				t.Fatalf("last input at zero offer: %+v, %v", w, err)
			}
			box, err := exec.Compose(t.Context(), host, layout.ContainerRequest{Width: 240})
			if info, ok := box.Info(); err != nil || !ok || info.Width != 240 || info.Height != 10*float32(tc.count) {
				t.Fatalf("stack: %+v, %v", info, err)
			}
		})
	}
}

func TestBlockFormatterRequest(t *testing.T) {
	factory := checkedBlocks(t, formatterModule(t, "inputs = (blocks.one_or_more('entries'),)\n"+blockExports))
	var arity *signature.ArityError
	if _, err := factory.Signature().Bind(0); !errors.As(err, &arity) || arity.Role != "entries" || arity.Slot != 0 {
		t.Fatalf("expected first missing entry, got %v", err)
	}
	slots, err := factory.Signature().Bind(1)
	if err != nil {
		t.Fatal(err)
	}
	f := factory.NewFormatter(slots)
	items := fixedItems(t)
	// Two items fit the signature, but not this occurrence.
	if _, err := f.(compose.IntrinsicFormatter).Intrinsic(compose.MeasureRequest{Items: items}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Errorf("measurement count: %v", err)
	}
	if _, err := f.Compose(compose.ComposeRequest{Items: items}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Errorf("composition count: %v", err)
	}
	for _, width := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), 0} {
		var services struct{ compose.LayoutServices }
		if width != 0 {
			_, err := f.(compose.IntrinsicFormatter).Intrinsic(compose.MeasureRequest{Context: t.Context(), Services: services, Items: items[:1], Width: width})
			if !errors.Is(err, compose.ErrInvalidRequest) {
				t.Errorf("measurement width %g: %v", width, err)
			}
		}
		_, err := f.Compose(compose.ComposeRequest{Context: t.Context(), Services: services, Items: items[:1], ContentWidth: width})
		if !errors.Is(err, compose.ErrInvalidRequest) {
			t.Errorf("composition width %g: %v", width, err)
		}
	}
}

func TestBlockFormatterRestrictions(t *testing.T) {
	for _, tc := range []struct{ stmt, want string }{
		{"return r.args.unknown", "unknown"},
		{"return r.layout_at(r.args.body, r.width)", "layout_at"},
		{"return r.params.gap", "params"},
		{"r.args.body = None", "body"},
	} {
		src := "inputs = (blocks.one('body'),)\ndef compose_box(r): return None\ndef intrinsic(r): " + tc.stmt
		factory := checkedBlocks(t, formatterModule(t, src))
		exec, host := bindBlocks(t, factory, compose.ExecutionConfig{}, fixedItems(t)[0])
		_, err := exec.Intrinsic(t.Context(), host, layout.ContainerRequest{Width: 100})
		var eval *starlark.EvalError
		if !errors.As(err, &eval) || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "formatter.star:3:") {
			t.Errorf("%s: expected script failure with %q, got %v", tc.stmt, tc.want, err)
		}
	}
}

func TestBlockFormatterForeignMapping(t *testing.T) {
	bind := func(n int, roles ...signature.Role) signature.Slots {
		t.Helper()
		spec, err := signature.New(roles...)
		requireSuccess(t, err)
		slots, err := spec.Bind(n)
		requireSuccess(t, err)
		return slots
	}
	body, tail := signature.One("body"), signature.One("tail")
	for _, tc := range []struct {
		name, required string
		slots          signature.Slots
	}{
		{"unbound", "one", signature.Slots{}},
		{"renamed", "one", bind(2, body, signature.One("title"))},
		{"reversed", "one", bind(2, tail, body)},
		{"missing required block", "one", bind(1, body, signature.Optional("tail"))},
		{"empty required sequence", "one_or_more", bind(1, body, signature.ZeroOrMore("tail"))},
		{"same ranges different roles", "one", bind(2, body, signature.OneOrMore("tail"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := fmt.Sprintf("inputs = (blocks.one('body'), blocks.%s('tail'))\n", tc.required) + blockExports
			factory := checkedBlocks(t, formatterModule(t, script))
			f := factory.NewFormatter(tc.slots)
			items := fixedItems(t)[:tc.slots.Count()]
			var services struct{ compose.LayoutServices }
			w, err := f.(compose.IntrinsicFormatter).Intrinsic(compose.MeasureRequest{
				Context: t.Context(), Services: services, Items: items, Width: 240,
			})
			if w != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidContent) {
				t.Errorf("expected incompatible slots before intrinsic, got %+v, %v", w, err)
			}
			box, err := f.Compose(compose.ComposeRequest{
				Context: t.Context(), Services: services, Items: items, ContentWidth: 240,
			})
			if box.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
				t.Errorf("expected incompatible slots before compose_box, got %v, %v", box, err)
			}
		})
	}
}
