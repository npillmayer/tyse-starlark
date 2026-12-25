package tysestar_test

import (
	"context"
	_ "embed"
	"fmt"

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
