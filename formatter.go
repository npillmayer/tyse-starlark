package tysestar

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
)

// TwoBlockFormatter checks that intrinsic and compose_box are callable and
// returns a factory for two ordered blocks. Missing or non-callable exports
// match [ErrLookup]. Signatures and results are checked at invocation.
//
// Each call to the factory binds a gap in CSS pixels. A negative or non-finite
// gap fails at invocation with [compose.ErrInvalidRequest].
// The returned formatter also implements [compose.IntrinsicFormatter].
// Occurrences share the frozen module, not their requests or layout results.
func (m *Module) TwoBlockFormatter() (func(gap float32) compose.ContainerFormatter, error) {
	for _, name := range []string{"intrinsic", "compose_box"} {
		if _, err := m.lookup(name); err != nil {
			return nil, err
		}
	}
	return func(gap float32) compose.ContainerFormatter {
		return twoBlockFormatter{module: m, gap: gap}
	}, nil
}

// A twoBlockFormatter retains only the frozen module and occurrence parameters.
// Width offers and borrowed inputs belong to individual calls.
type twoBlockFormatter struct {
	module *Module
	gap    float32
}

var (
	_ compose.IntrinsicFormatter = twoBlockFormatter{}
	_ compose.ContainerFormatter = twoBlockFormatter{}
)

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

// Compose assembles both inputs at the resolved content width for this trial.
// Execution validates the issued children in the returned native tree.
func (f twoBlockFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	if len(r.Items) != 2 {
		return compose.Box{}, fmt.Errorf("compose_box requires two items, got %d: %w", len(r.Items), compose.ErrInvalidContent)
	}
	if r.Context == nil || r.Services == nil {
		return compose.Box{}, fmt.Errorf("compose_box requires a context and layout services: %w", compose.ErrInvalidRequest)
	}
	scope, request, err := formatter.NewComposeRequest(r, f.gap)
	if err != nil {
		return compose.Box{}, err
	}
	defer scope.Close()
	value, err := f.module.Call(r.Context, "compose_box", request)
	if err := scope.CallError(err); err != nil {
		return compose.Box{}, err
	}
	box, err := AsBox(value)
	if err != nil {
		return compose.Box{}, fmt.Errorf("compose_box: %v: %w", err, compose.ErrInvalidExtensionOutput)
	}
	if info, _ := box.Info(); info.Width != r.ContentWidth {
		return compose.Box{}, fmt.Errorf("compose_box returned %g px, offered %g px: %w", info.Width, r.ContentWidth, compose.ErrInvalidExtensionOutput)
	}
	return box, nil
}
