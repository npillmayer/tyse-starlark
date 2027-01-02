package tysestar

import (
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/length"
	"github.com/npillmayer/tyse-api/signature"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
)

// BlockFormatterPlan is a checked definition shared across occurrences.
// Lengths consume no content slots. Each BindLengths call returns a factory
// with its own immutable values, or a [length.ParameterError] on failure.
type BlockFormatterPlan interface {
	Signature() signature.Spec
	Lengths() length.Spec
	BindLengths(...length.Argument) (extensions.FormatterFactory, error)
}

// BlockFormatter checks a module with no length parameters. For any nonempty
// length_params tuple, use [Module.BlockFormatterPlan] and bind explicitly.
func (m *Module) BlockFormatter() (extensions.FormatterFactory, error) {
	plan, err := m.BlockFormatterPlan()
	if err != nil {
		return nil, err
	}
	if len(plan.Lengths().Names()) != 0 {
		return nil, fmt.Errorf("module declares length_params: use BlockFormatterPlan and BindLengths")
	}
	return plan.BindLengths()
}

// BlockFormatterPlan checks the frozen inputs and optional length_params
// tuples and the intrinsic and compose_box exports. Evaluate the module with
// a positive [Config.MaxSteps] first. Missing required exports and
// non-callable callbacks match [ErrLookup].
//
// Call BindLengths with the overrides for one occurrence, or no arguments
// to request all defaults. Supply its factory to [extensions.Definition].
// The service binds the content signature for each occurrence. Both callbacks
// see declared lengths in r.params and fresh handles by name (r.args) and
// in source order (r.items). The views expire when each callback returns.
// If called directly with slots from a different signature, both callbacks
// return [compose.ErrInvalidContent] before invoking the script.
func (m *Module) BlockFormatterPlan() (BlockFormatterPlan, error) {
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
	lengths, err := formatter.ParseLengths(m.globals["length_params"])
	if err != nil {
		return nil, err
	}
	if err := m.checkFormatterExports(); err != nil {
		return nil, err
	}
	return &blockPlan{m, inputs, lengths}, nil
}

type blockPlan struct {
	module  *Module
	inputs  formatter.Inputs
	lengths length.Spec
}

func (p *blockPlan) Signature() signature.Spec { return p.inputs.Spec }
func (p *blockPlan) Lengths() length.Spec      { return p.lengths }

func (p *blockPlan) BindLengths(args ...length.Argument) (extensions.FormatterFactory, error) {
	params, err := formatter.BindLengths(p.lengths, args...)
	if err != nil {
		return nil, err
	}
	return &blockFactory{p, params}, nil
}

type blockFactory struct {
	plan   *blockPlan
	params formatter.Parameters
}

func (f *blockFactory) Signature() signature.Spec { return f.plan.Signature() }

func (f *blockFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	return blockFormatter{module: f.plan.module, binding: f.plan.inputs.WithSlots(slots, f.params)}
}
