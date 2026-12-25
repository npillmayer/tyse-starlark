package tysestar_test

import (
	"context"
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
