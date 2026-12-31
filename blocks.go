package tysestar

import (
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
)

// BlockFormatter checks a frozen inputs tuple and the intrinsic and compose_box
// exports. Evaluate the module with a positive [Config.MaxSteps] first.
// Missing exports and non-callable callbacks match [ErrLookup].
//
// Supply the returned factory to [extensions.Definition]. The service binds
// its signature for each occurrence. Both callbacks see the same inputs by
// name (r.args) and in source order (r.items), with fresh handles each time.
// If called directly with slots from a different signature, both callbacks
// return [compose.ErrInvalidContent] before invoking the script.
func (m *Module) BlockFormatter() (extensions.FormatterFactory, error) {
	if m.config.MaxSteps == 0 {
		return nil, fmt.Errorf("BlockFormatter requires a positive MaxSteps before module evaluation")
	}
	value, ok := m.globals["inputs"]
	if !ok {
		return nil, fmt.Errorf("%w: module has no global %q", ErrLookup, "inputs")
	}
	inputs, err := formatter.ParseInputs(value)
	if err != nil {
		return nil, err
	}
	if err := m.checkFormatterExports(); err != nil {
		return nil, err
	}
	return &blockFactory{m, inputs}, nil
}

type blockFactory struct {
	module *Module
	inputs formatter.Inputs
}

func (f *blockFactory) Signature() signature.Spec { return f.inputs.Spec }

func (f *blockFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	return blockFormatter{module: f.module, binding: f.inputs.WithSlots(slots)}
}
