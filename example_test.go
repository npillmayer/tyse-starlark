package tysestar_test

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"go.starlark.net/starlark"
)

func ExampleRuntime_Eval_measurements() {
	const src = `
def measurements():
    column = (mm(210) - 2 * mm(20) - mm(5)) / 2
    ratio = inch(1) / bp(36)
    return column.mm, ratio
`
	ctx := context.Background()
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(ctx, "columns.star", []byte(src))
	if err != nil {
		panic(err)
	}
	result, err := mod.Call(ctx, "measurements")
	if err != nil {
		panic(err)
	}
	values := result.(starlark.Tuple)
	fmt.Printf("Column: %.1f mm\n", float64(values[0].(starlark.Float)))
	fmt.Println("Ratio:", values[1])
	// Output:
	// Column: 82.5 mm
	// Ratio: 2.0
}

//go:embed testdata/spaced_pair.star
var spacedPair []byte

func ExampleAsBox() {
	ctx := context.Background()
	rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
	mod, err := rt.Eval(ctx, "spaced_pair.star", spacedPair)
	if err != nil {
		panic(err)
	}
	result, err := mod.Call(ctx, "example")
	if err != nil {
		panic(err)
	}
	box, err := tysestar.AsBox(result)
	if err != nil {
		panic(err)
	}
	info, _ := box.Info()
	const mmPerPixel = 25.4 / 96
	fmt.Printf("%.1f × %.1f mm\n", float64(info.Width)*mmPerPixel, float64(info.Height)*mmPerPixel)
	// Output:
	// 55.0 × 15.0 mm
}

//go:embed testdata/stack.star
var stack []byte

//go:embed testdata/responsive.star
var responsive []byte

//go:embed testdata/labelled.star
var labelled []byte

func exampleBlock(width float32) compose.Content {
	box, err := compose.EmptyBox(width, 10)
	if err != nil {
		panic(err)
	}
	item, err := compose.NewBoxContent(box, compose.BlockOptions{})
	if err != nil {
		panic(err)
	}
	return item
}

func runFormatter(name string, src []byte, offers ...float32) {
	ctx := context.Background()
	rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
	mod, err := rt.Eval(ctx, name, src)
	if err != nil {
		panic(err)
	}
	factory, err := mod.TwoBlockFormatter()
	if err != nil {
		panic(err)
	}
	pair, err := compose.NewContainer("pair", exampleBlock(76), exampleBlock(112))
	if err != nil {
		panic(err)
	}
	binding := compose.FormatterBinding{Container: pair, Callback: factory(12)}
	exec, err := compose.NewExecution(compose.ExecutionConfig{Formatters: []compose.FormatterBinding{binding}})
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := exec.Close(); err != nil {
			panic(err)
		}
	}()
	for _, width := range offers {
		req := layout.ContainerRequest{Width: width}
		widths, err := exec.Intrinsic(ctx, pair, req)
		if err != nil {
			panic(err)
		}
		box, err := exec.Compose(ctx, pair, req)
		if err != nil {
			panic(err)
		}
		info, _ := box.Info()
		fmt.Printf("%s: minimum %g px, box %g × %g px\n", name, widths.MinContent, info.Width, info.Height)
	}
}

func ExampleModule_TwoBlockFormatter_stack() {
	runFormatter("stack.star", stack, 360, 480)
	// Output:
	// stack.star: minimum 112 px, box 360 × 32 px
	// stack.star: minimum 112 px, box 480 × 32 px
}

func ExampleModule_TwoBlockFormatter_responsive() {
	runFormatter("responsive.star", responsive, 360, 480)
	// Output:
	// responsive.star: minimum 112 px, box 360 × 32 px
	// responsive.star: minimum 236 px, box 480 × 10 px
}

func ExampleModule_TwoBlockFormatter_labelled() {
	// The 76 px label first fits the one-third limit at 228 px.
	runFormatter("labelled.star", labelled, 220, 228)
	// Output:
	// labelled.star: minimum 112 px, box 220 × 32 px
	// labelled.star: minimum 200 px, box 228 × 10 px
}
