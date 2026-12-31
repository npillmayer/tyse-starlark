package formatter

import (
	"fmt"
	"math"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/boxes"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// NewComposeRequest opens a scope at the host's resolved content width.
// Unlike a measurement offer, this width must be positive. On success defer
// [Scope.Close] and check [Scope.CallError] after invocation.
func NewComposeRequest(r compose.ComposeRequest, gap float32) (*Scope, starlark.Value, error) {
	return Binding{Gap: gap}.ComposeRequest(r)
}

// ComposeRequest opens a fresh scope with this occurrence's request attributes.
func (b Binding) ComposeRequest(r compose.ComposeRequest) (*Scope, starlark.Value, error) {
	width, err := dimen.FromPixels(float64(r.ContentWidth))
	if err != nil || r.ContentWidth <= 0 {
		return nil, nil, fmt.Errorf("invalid composition width %g: %w", r.ContentWidth, compose.ErrInvalidRequest)
	}
	common, err := b.newRequest(r.Context, r.Items, r.Services, width)
	if err != nil {
		return nil, nil, err
	}
	common.scope.layout = r.Services
	return common.scope, &composeRequest{common}, nil
}

type composeRequest struct{ request }

var _ starlark.HasAttrs = (*composeRequest)(nil)

func (*composeRequest) Type() string          { return "ComposeRequest" }
func (*composeRequest) String() string        { return "<ComposeRequest>" }
func (*composeRequest) Freeze()               {}
func (*composeRequest) Truth() starlark.Bool  { return starlark.True }
func (*composeRequest) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: ComposeRequest") }

func (r *composeRequest) AttrNames() []string {
	if r.args != nil {
		return []string{"args", "intrinsic", "items", "layout_at", "width"}
	}
	return []string{"intrinsic", "items", "layout_at", "params", "width"}
}

func (r *composeRequest) Attr(name string) (starlark.Value, error) {
	if name == "layout_at" {
		if r.scope.owner == nil {
			return nil, ErrClosed
		}
		return starlark.NewBuiltin("ComposeRequest.layout_at", r.layoutAt), nil
	}
	return r.attr(r.Type(), name)
}

// layoutAt requests a complete child and preserves its assigned advance even
// when the native allocation overflows. A saved method borrows only the scope.
func (r *composeRequest) layoutAt(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := r.checkService(); err != nil {
		return nil, err
	}
	var item starlark.Value
	var width dimen.Length
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "item", &item, "width", &width); err != nil {
		return nil, err
	}
	// A positive Length can still round to zero at layout precision.
	px := width.Pixels()
	if !(px > 0 && px <= math.MaxFloat32 && float32(px) > 0) {
		return nil, fmt.Errorf("%s: expected a positive layout width, got %s: %w", fn.Name(), width, compose.ErrInvalidRequest)
	}
	s := r.scope
	input, err := s.Resolve(item)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fn.Name(), err)
	}
	if s.layout == nil {
		return nil, fmt.Errorf("%s: missing layout services: %w", fn.Name(), compose.ErrInvalidRequest)
	}
	assigned := float32(px)
	child, err := s.layout.Layout(input, compose.LayoutRequest{Width: assigned})
	var value starlark.Value
	if err == nil {
		value, err = boxes.WrapAtWidth(child, assigned)
	}
	if err != nil {
		s.failure = fmt.Errorf("%s: layout slot %d: %w", fn.Name(), item.(*content).slot, err)
		return nil, s.failure
	}
	return value, nil
}
