package formatter

import (
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// NewMeasureRequest opens a scope and a measurement view of its inputs. The gap
// belongs to the formatter occurrence, not the native measurement offer.
// On success defer [Scope.Close] and check [Scope.CallError] after invocation.
func NewMeasureRequest(r compose.MeasureRequest, gap float32) (*Scope, starlark.Value, error) {
	width, err := dimen.FromPixels(float64(r.Width))
	if err != nil || r.Width < 0 {
		return nil, nil, fmt.Errorf("invalid measurement width %g: %w", r.Width, compose.ErrInvalidRequest)
	}
	space, err := dimen.FromPixels(float64(gap))
	if err != nil || gap < 0 {
		return nil, nil, fmt.Errorf("invalid formatter gap %g: %w", gap, compose.ErrInvalidRequest)
	}
	scope, err := NewScope(r.Items)
	if err != nil {
		return nil, nil, err
	}
	scope.ctx = r.Context
	scope.services = r.Services
	params := starlarkstruct.FromStringDict(starlarkstruct.Default, starlark.StringDict{"gap": space})
	return scope, &measureRequest{scope: scope, width: width, params: params}, nil
}

type measureRequest struct {
	scope  *Scope
	width  dimen.Length
	params *starlarkstruct.Struct
}

var _ starlark.HasAttrs = (*measureRequest)(nil)

func (*measureRequest) Type() string          { return "MeasureRequest" }
func (*measureRequest) String() string        { return "<MeasureRequest>" }
func (*measureRequest) Freeze()               {}
func (*measureRequest) Truth() starlark.Bool  { return starlark.True }
func (*measureRequest) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: MeasureRequest") }

func (*measureRequest) AttrNames() []string { return []string{"intrinsic", "items", "params", "width"} }

func (r *measureRequest) Attr(name string) (starlark.Value, error) {
	if r.scope.owner == nil {
		return nil, ErrClosed
	}
	switch name {
	case "intrinsic":
		return starlark.NewBuiltin("MeasureRequest.intrinsic", r.intrinsic), nil
	case "items":
		return r.scope.Items(), nil
	case "params":
		return r.params, nil
	case "width":
		return r.width, nil
	}
	return nil, nil
}

// A saved method must consult the live scope, never capture its services.
func (r *measureRequest) intrinsic(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	s := r.scope
	if s.owner == nil {
		return nil, ErrClosed
	}
	if s.failure != nil {
		return nil, s.failure
	}
	// Thread cancellation is asynchronous. Do not start another measurement
	// while the interpreter is still processing the cancellation signal.
	if s.ctx != nil {
		if err := s.ctx.Err(); err != nil {
			s.failure = err
			return nil, err
		}
	}
	var item starlark.Value
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "item", &item); err != nil {
		return nil, err
	}
	input, err := s.Resolve(item)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fn.Name(), err)
	}
	if s.services == nil {
		return nil, fmt.Errorf("%s: missing measurement services: %w", fn.Name(), compose.ErrInvalidRequest)
	}
	bounds, err := s.services.Intrinsic(input, compose.IntrinsicRequest{Width: float32(r.width.Pixels())})
	if err == nil {
		var value starlark.Value
		value, err = WrapWidths(bounds)
		if err == nil {
			return value, nil
		}
	}
	s.failure = fmt.Errorf("%s: measure slot %d: %w", fn.Name(), item.(*content).slot, err)
	return nil, s.failure
}
