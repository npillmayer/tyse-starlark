package tysestar

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
)

// A twoBlockFormatter retains only the frozen module and occurrence parameters.
// Measurement offers and borrowed inputs belong to individual calls.
type twoBlockFormatter struct {
	module *Module
	gap    float32
}

var _ compose.IntrinsicFormatter = twoBlockFormatter{}

// Intrinsic measures the two supplied blocks at the current containing width.
func (f twoBlockFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	if len(r.Items) != 2 {
		return layout.IntrinsicWidths{}, fmt.Errorf("intrinsic requires two items, got %d: %w", len(r.Items), compose.ErrInvalidContent)
	}
	if r.Context == nil || r.Services == nil {
		return layout.IntrinsicWidths{}, fmt.Errorf("intrinsic requires a context and measurement services: %w", compose.ErrInvalidRequest)
	}
	scope, request, err := formatter.NewMeasureRequest(r, f.gap)
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	defer scope.Close()
	value, err := f.module.Call(r.Context, "intrinsic", request)
	if err := scope.CallError(err); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return formatter.UnwrapWidths(value)
}
