package tysestar

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/length"
	"github.com/npillmayer/tyse-api/signature"
	"go.starlark.net/starlark"
)

func checkedPlan(t *testing.T, m *Module) BlockFormatterPlan {
	t.Helper()
	p, err := m.BlockFormatterPlan()
	requireSuccess(t, err)
	return p
}

func lengthFactory(t *testing.T, p BlockFormatterPlan, args ...length.Argument) extensions.FormatterFactory {
	t.Helper()
	f, err := p.BindLengths(args...)
	requireSuccess(t, err)
	return f
}

func TestBlockFormatterLengthDeclarations(t *testing.T) {
	const inputs = "inputs = (blocks.one('body'),)\n"
	for _, tc := range []struct {
		expr, want string
		cause      error
	}{
		{"None", "tuple", nil},
		{"[params.length('gap')]", "tuple", nil},
		{"params.length('gap')", "tuple", nil},
		{"(blocks.one('gap'),)", "length_params[0]", nil},
		{"(params.length('gap'), px(1))", "length_params[1]", nil},
		{"(params.length('row-gap'),)", "row-gap", length.ErrInvalidName},
		{"(params.length('gap'), params.length('gap', default=px(1)))", "gap", length.ErrDuplicate},
		{"(params.length('for'),)", "keyword", nil},
		{"(params.length('class'),)", "keyword", nil},
		{"(params.length('gap', default=None),)", "Length", nil},
		{"(params.length('gap', default=0),)", "Length", nil},
		{"(params.length('gap', default=1.5),)", "Length", nil},
		{"(params.length('gap', default='12px'),)", "Length", nil},
		{"(params.length('gap', default=px(1)-px(2)),)", "gap", strconv.ErrRange},
		{"(params.length('gap', default=px(1e-50)),)", "gap", strconv.ErrRange},
		{"(params.length('gap', default=px(1e40)),)", "gap", strconv.ErrRange},
	} {
		// Selection checks every default before a caller can supply overrides.
		m := formatterModule(t, inputs+"length_params = "+tc.expr+"\n"+blockExports)
		p, err := m.BlockFormatterPlan()
		if p != nil || err == nil || !strings.Contains(err.Error(), "length_params") || !strings.Contains(err.Error(), tc.want) ||
			(tc.cause != nil && !errors.Is(err, tc.cause)) {
			t.Errorf("%s: expected %q, got %v", tc.expr, tc.want, err)
		}
	}
	rt := NewRuntime(Config{MaxSteps: 1000})
	for _, args := range []string{"", "1", "'gap', px(2)", "'gap', value=px(2)"} {
		_, err := rt.Eval(t.Context(), "invalid.star", []byte("p = params.length("+args+")"))
		var eval *starlark.EvalError
		if !errors.As(err, &eval) || !strings.Contains(err.Error(), "invalid.star:1:") {
			t.Errorf("params.length(%s): expected constructor traceback, got %v", args, err)
		}
	}
}

const lengthParams = `
length_params = (params.length("indent"), params.length("gap", default=px(12)))
`

func TestBlockFormatterLengthBinding(t *testing.T) {
	for _, decl := range []string{lengthParams, "length_params = (params.length('gap', default=px(12)),)\n"} {
		m := formatterModule(t, decl+entriesScript)
		if f, err := m.BlockFormatter(); f != nil || err == nil || !strings.Contains(err.Error(), "BlockFormatterPlan") {
			t.Errorf("expected explicit binding guidance, got %v", err)
		}
	}
	p := checkedPlan(t, formatterModule(t, lengthParams+entriesScript))
	if got := p.Lengths().Names(); !slices.Equal(got, []string{"indent", "gap"}) {
		t.Fatalf("lengths: %v", got)
	}
	for _, tc := range []struct {
		args []length.Argument
		name string
		want error
	}{
		{nil, "indent", length.ErrMissing},
		{[]length.Argument{{Name: "gap"}}, "indent", length.ErrMissing},
		{[]length.Argument{{Name: "extra"}}, "extra", length.ErrUnknown},
		{[]length.Argument{{Name: "gap"}, {Name: "gap"}}, "gap", length.ErrDuplicate},
	} {
		f, err := p.BindLengths(tc.args...)
		var pe *length.ParameterError
		if f != nil || !errors.As(err, &pe) || pe.Name != tc.name || !errors.Is(err, tc.want) {
			t.Errorf("%v: expected %v for %q, got %v", tc.args, tc.want, tc.name, err)
		}
	}
}

func TestBlockFormatterEmptyLengths(t *testing.T) {
	const src = `
inputs = (blocks.one("body"),)
def intrinsic(r):
    if dir(r) != ["args","intrinsic","items","width"] or hasattr(r, "params"):
        fail(dir(r))
    return r.intrinsic(r.args.body)
def compose_box(r):
    if dir(r) != ["args","intrinsic","items","layout_at","width"] or hasattr(r, "params"):
        fail(dir(r))
    return r.layout_at(r.args.body, r.width)
`
	for _, decl := range []string{"", "length_params = ()\n"} {
		m := formatterModule(t, decl+src)
		p := checkedPlan(t, m)
		if f, err := p.BindLengths(length.Argument{Name: "gap"}); f != nil || !errors.Is(err, length.ErrUnknown) {
			t.Fatalf("unexpected extra length: %v", err)
		}
		for _, f := range []extensions.FormatterFactory{checkedBlocks(t, m), lengthFactory(t, p)} {
			exec, host := bindBlocks(t, f, compose.ExecutionConfig{}, fixedItems(t)[0])
			q := layout.ContainerRequest{Width: 200}
			_, err := exec.Intrinsic(t.Context(), host, q)
			requireSuccess(t, err)
			_, err = exec.Compose(t.Context(), host, q)
			requireSuccess(t, err)
		}
	}
}

func TestBlockFormatterLengthSlots(t *testing.T) {
	p := checkedPlan(t, formatterModule(t, lengthParams+entriesScript))
	f := lengthFactory(t, p, length.Argument{Name: "indent"})
	foreign, err := signature.New(signature.One("entries"))
	requireSuccess(t, err)
	slots, err := foreign.Bind(1)
	requireSuccess(t, err)
	callback := f.NewFormatter(slots)
	items := fixedItems(t)[:1]
	// Invalid slots must fail even before the callbacks check for services.
	_, measureErr := callback.(compose.IntrinsicFormatter).Intrinsic(compose.MeasureRequest{Items: items})
	_, composeErr := callback.Compose(compose.ComposeRequest{Items: items})
	if !errors.Is(measureErr, compose.ErrInvalidContent) || !errors.Is(composeErr, compose.ErrInvalidContent) {
		t.Fatalf("foreign slots: %v, %v", measureErr, composeErr)
	}
}

func TestTwoBlockFormatterIgnoresLengthDeclarations(t *testing.T) {
	const src = lengthParams + `
inputs = (blocks.one("only"),)
def intrinsic(r):
    if dir(r) != ["intrinsic","items","params","width"] or dir(r.params) != ["gap"]:
        fail(dir(r))
    return compose.widths(r.params.gap, r.params.gap)
def compose_box(r):
    if dir(r) != ["intrinsic","items","layout_at","params","width"] or dir(r.params) != ["gap"]:
        fail(dir(r))
    a, b = r.items
    return compose.vbox(r.layout_at(a, r.width), compose.vspace(r.params.gap), r.layout_at(b, r.width))
`
	m, err := NewRuntime(Config{}).Eval(t.Context(), "pair.star", []byte(src))
	requireSuccess(t, err)
	if p, err := m.BlockFormatterPlan(); p != nil || err == nil || !strings.Contains(err.Error(), "MaxSteps") {
		t.Errorf("unlimited plan accepted: %v", err)
	}
	pair, err := m.TwoBlockFormatter()
	requireSuccess(t, err)
	for _, gap := range []float32{7, -1} {
		host, err := compose.NewContainer("pair", fixedItems(t)...)
		requireSuccess(t, err)
		exec := testExecution(t, compose.ExecutionConfig{Formatters: []compose.FormatterBinding{{Container: host, Callback: pair(gap)}}})
		q := layout.ContainerRequest{Width: 200}
		w, measureErr := exec.Intrinsic(t.Context(), host, q)
		box, composeErr := exec.Compose(t.Context(), host, q)
		if gap < 0 {
			if !errors.Is(measureErr, compose.ErrInvalidRequest) || !errors.Is(composeErr, compose.ErrInvalidRequest) {
				t.Fatalf("expected gap errors at invocation: %v, %v", measureErr, composeErr)
			}
			continue
		}
		requireSuccess(t, measureErr)
		requireSuccess(t, composeErr)
		if info, ok := box.Info(); !ok || info.Height != 20+gap || w.MinContent != gap || w.MaxContent != gap {
			t.Errorf("host supplied gap %g: %+v, %+v", gap, w, info)
		}
	}
}

func TestBlockFormatterLengthsConcurrent(t *testing.T) {
	const src = lengthParams + `
inputs = (blocks.one("gap"), blocks.%s("tail"))
def check(r, names):
    if dir(r) != names or dir(r.params) != ["gap","indent"]:
        fail("request attributes", dir(r), dir(r.params))
    tail = %s
    if (r.args.gap,) + tail != r.items or r.params.indent != px(4):
        fail("content or indent changed")
    return r.params.indent + r.params.gap
def intrinsic(r):
    space = check(r, ["args","intrinsic","items","params","width"])
    return compose.widths(space, space)
def compose_box(r):
    space = check(r, ["args","intrinsic","items","layout_at","params","width"])
    return compose.vbox(compose.vspace(space), *[r.layout_at(item, r.width) for item in r.items])
`
	indent, err := length.FromPixels(4)
	requireSuccess(t, err)
	gap, err := length.Parse("20px")
	requireSuccess(t, err)
	i, g := length.Argument{Name: "indent", Value: indent}, length.Argument{Name: "gap", Value: gap}
	for _, role := range []struct {
		name, tail string
		count      int
	}{
		{"optional", "() if r.args.tail == None else (r.args.tail,)", 2},
		{"zero_or_more", "r.args.tail", 3},
	} {
		p := checkedPlan(t, formatterModule(t, fmt.Sprintf(src, role.name, role.tail)))
		for _, tc := range []struct {
			name  string
			count int
			args  []length.Argument
			space float32
		}{
			{"default", 1, []length.Argument{i}, 16},
			{"zero", 2, []length.Argument{i, {Name: "gap"}}, 4},
			{"forward", role.count, []length.Argument{i, g}, 24},
			{"reverse", role.count, []length.Argument{g, i}, 24},
		} {
			t.Run(role.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				f := lengthFactory(t, p, tc.args...)
				slots, err := p.Signature().Bind(tc.count)
				requireSuccess(t, err)
				if !slots.Matches(f.Signature()) || slots.Count() != tc.count {
					t.Fatal("binding lengths changed the content signature")
				}
				items := append(fixedItems(t), fixedItems(t)[0])
				exec, host := bindBlocks(t, f, compose.ExecutionConfig{}, items[:tc.count]...)
				for _, width := range []float32{200, 320, 200} {
					q := layout.ContainerRequest{Width: width}
					w, err := exec.Intrinsic(t.Context(), host, q)
					if err != nil || w.MinContent != tc.space || w.MaxContent != tc.space {
						t.Fatalf("measurement: %+v, %v, want %g", w, err, tc.space)
					}
					box, err := exec.Compose(t.Context(), host, q)
					want := 10*float32(tc.count) + tc.space
					if info, ok := box.Info(); err != nil || !ok || info.Width != width || info.Height != want {
						t.Fatalf("composition: %+v, %v, want height %g", info, err, want)
					}
				}
			})
		}
	}
}

func TestBlockFormatterLengthPrecision(t *testing.T) {
	const src = `
inputs = (blocks.one("body"),)
expected = %s
length_params = (params.length("gap", default=expected),)
def check(r):
    if r.params.gap != expected:
        fail("lost precision", r.params.gap, expected)
def intrinsic(r):
    check(r)
    return r.intrinsic(r.args.body)
def compose_box(r):
    check(r)
    return r.layout_at(r.args.body, r.width)
`
	for _, tc := range []struct {
		literal, expr string
		pixels        float64
	}{
		{"0", "px(2) - px(2)", 0},
		{"96px", "px(96)", 96},
		{"25.4mm", "mm(25.4)", 96},
		{"2.54cm", "cm(2.54)", 96},
		{"72pt", "bp(72)", 96},
		{"1in", "inch(1)", 96},
		{"6pt", "bp(6)", 8},
		{"3mm", "mm(3)", 11.338582677165354},
		{"1.1pt", "bp(1.1)", 1.4666666666666668},
	} {
		t.Run(tc.literal, func(t *testing.T) {
			p := checkedPlan(t, formatterModule(t, fmt.Sprintf(src, tc.expr)))
			defaults, err := p.Lengths().Bind()
			requireSuccess(t, err)
			literal, err := length.Parse(tc.literal)
			requireSuccess(t, err)
			native, err := length.FromPixels(tc.pixels)
			requireSuccess(t, err)
			if d, ok := defaults.Lookup("gap"); !ok || d != native || literal != native {
				t.Fatalf("default %g, literal %g, native %g", d.Pixels(), literal.Pixels(), native.Pixels())
			}
			for _, args := range [][]length.Argument{nil, {{Name: "gap", Value: literal}}, {{Name: "gap", Value: native}}} {
				exec, host := bindBlocks(t, lengthFactory(t, p, args...), compose.ExecutionConfig{}, fixedItems(t)[0])
				q := layout.ContainerRequest{Width: 200}
				_, err := exec.Intrinsic(t.Context(), host, q)
				requireSuccess(t, err)
				_, err = exec.Compose(t.Context(), host, q)
				requireSuccess(t, err)
			}
		})
	}
}

func TestBlockFormatterParameterErrors(t *testing.T) {
	const src = `
inputs = (blocks.one("body"),)
length_params = (params.length("gap", default=px(12)),)
def intrinsic(r): %s
def compose_box(r): %s
`
	for _, stmt := range []string{"return r.params.unknown", "r.params.gap = px(2)"} {
		p := checkedPlan(t, formatterModule(t, fmt.Sprintf(src, stmt, stmt)))
		exec, host := bindBlocks(t, lengthFactory(t, p), compose.ExecutionConfig{}, fixedItems(t)[0])
		q := layout.ContainerRequest{Width: 200}
		_, measureErr := exec.Intrinsic(t.Context(), host, q)
		_, composeErr := exec.Compose(t.Context(), host, q)
		for name, err := range map[string]error{"intrinsic": measureErr, "compose_box": composeErr} {
			var eval *starlark.EvalError
			if !errors.As(err, &eval) || !strings.Contains(err.Error(), "formatter.star:") || !strings.Contains(err.Error(), name) {
				t.Errorf("%s: expected %s traceback, got %v", stmt, name, err)
			}
		}
	}
}
