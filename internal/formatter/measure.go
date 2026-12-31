package formatter

import (
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// NewMeasureRequest opens a scope and a measurement view of its inputs. The gap
// belongs to the formatter occurrence, not the native measurement offer.
// On success defer [Scope.Close] and check [Scope.CallError] after invocation.
func NewMeasureRequest(r compose.MeasureRequest, gap float32) (*Scope, starlark.Value, error) {
	return Binding{Gap: gap}.MeasureRequest(r)
}

// MeasureRequest opens a fresh scope with this occurrence's request attributes.
func (b Binding) MeasureRequest(r compose.MeasureRequest) (*Scope, starlark.Value, error) {
	width, err := dimen.FromPixels(float64(r.Width))
	if err != nil || r.Width < 0 {
		return nil, nil, fmt.Errorf("invalid measurement width %g: %w", r.Width, compose.ErrInvalidRequest)
	}
	common, err := b.newRequest(r.Context, r.Items, r.Services, width)
	if err != nil {
		return nil, nil, err
	}
	return common.scope, &measureRequest{common}, nil
}

type measureRequest struct{ request }

var _ starlark.HasAttrs = (*measureRequest)(nil)

func (*measureRequest) Type() string          { return "MeasureRequest" }
func (*measureRequest) String() string        { return "<MeasureRequest>" }
func (*measureRequest) Freeze()               {}
func (*measureRequest) Truth() starlark.Bool  { return starlark.True }
func (*measureRequest) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: MeasureRequest") }

func (r *measureRequest) Attr(name string) (starlark.Value, error) {
	return r.attr(r.Type(), name)
}
