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
// Occurrences share the frozen module. Each callback gets fresh handles.
// This entry point ignores inputs and length_params and permits a zero step
// limit. For declared roles and lengths, use [Module.BlockFormatterPlan].
func (m *Module) TwoBlockFormatter() (func(gap float32) compose.ContainerFormatter, error) {
	if err := m.checkFormatterExports(); err != nil {
		return nil, err
	}
	return m.twoBlocks, nil
}

func (m *Module) twoBlocks(gap float32) compose.ContainerFormatter {
	return blockFormatter{module: m, binding: formatter.Binding{Gap: gap}}
}

func (m *Module) checkFormatterExports() error {
	for _, name := range []string{"intrinsic", "compose_box"} {
		if _, err := m.lookup(name); err != nil {
			return err
		}
	}
	return nil
}

// A blockFormatter retains only the frozen module and occurrence binding.
// Width offers and borrowed inputs belong to individual calls.
type blockFormatter struct {
	module  *Module
	binding formatter.Binding
}

var (
	_ compose.IntrinsicFormatter = blockFormatter{}
	_ compose.ContainerFormatter = blockFormatter{}
)

// Intrinsic measures the supplied blocks at the current containing width.
func (f blockFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	if err := f.binding.CheckCount("intrinsic", len(r.Items)); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	if r.Context == nil || r.Services == nil {
		return layout.IntrinsicWidths{}, fmt.Errorf("intrinsic requires a context and measurement services: %w", compose.ErrInvalidRequest)
	}
	scope, request, err := f.binding.MeasureRequest(r)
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

// Compose assembles the inputs at the resolved content width for this trial.
// Execution validates the issued children in the returned native tree.
func (f blockFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	if err := f.binding.CheckCount("compose_box", len(r.Items)); err != nil {
		return compose.Box{}, err
	}
	if r.Context == nil || r.Services == nil {
		return compose.Box{}, fmt.Errorf("compose_box requires a context and layout services: %w", compose.ErrInvalidRequest)
	}
	scope, request, err := f.binding.ComposeRequest(r)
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
