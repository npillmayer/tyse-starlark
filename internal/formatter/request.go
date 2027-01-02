package formatter

import (
	"context"
	"fmt"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// request holds the capabilities common to measurement and composition. The
// concrete request validates its own offer and defines its Starlark type.
type request struct {
	scope  *Scope
	width  dimen.Length
	params starlark.HasAttrs
	args   *arguments
}

func (b Binding) newRequest(ctx context.Context, items []compose.Content, services compose.MeasurementServices, width dimen.Length) (request, error) {
	r := request{width: width}
	if b.roles == nil {
		space, err := dimen.FromPixels(float64(b.Gap))
		if err != nil || b.Gap < 0 {
			return request{}, fmt.Errorf("invalid formatter gap %g: %w", b.Gap, compose.ErrInvalidRequest)
		}
		r.params = starlarkstruct.FromStringDict(starlarkstruct.Default, starlark.StringDict{"gap": space})
	}
	scope, err := NewScope(items)
	if err != nil {
		return request{}, err
	}
	scope.ctx = ctx
	scope.services = services
	r.scope = scope
	if b.roles != nil {
		r.args, err = b.arguments(scope)
		if err != nil {
			scope.Close()
			return request{}, err
		}
		if len(b.params.names) > 0 {
			r.params = &arguments{kind: "LengthParameters", scope: scope, names: b.params.names, values: b.params.values}
		}
	}
	return r, nil
}

func (r *request) AttrNames() []string {
	return r.attrNames(false)
}

func (r *request) attrNames(layout bool) []string {
	names := make([]string, 0, 6)
	if r.args != nil {
		names = append(names, "args")
	}
	names = append(names, "intrinsic", "items")
	if layout {
		names = append(names, "layout_at")
	}
	if r.params != nil {
		names = append(names, "params")
	}
	return append(names, "width")
}

func (r *request) attr(kind, name string) (starlark.Value, error) {
	if r.scope.owner == nil {
		return nil, ErrClosed
	}
	switch name {
	case "args":
		if r.args != nil {
			return r.args, nil
		}
	case "intrinsic":
		return starlark.NewBuiltin(kind+".intrinsic", r.intrinsic), nil
	case "items":
		return r.scope.Items(), nil
	case "params":
		if r.params != nil {
			return r.params, nil
		}
	case "width":
		return r.width, nil
	}
	return nil, nil
}

// checkService guards every call through a borrowed service, including saved methods.
func (r *request) checkService() error {
	s := r.scope
	if s.owner == nil {
		return ErrClosed
	}
	if s.failure != nil {
		return s.failure
	}
	// Thread cancellation is asynchronous. Do not start another service call
	// while the interpreter is still processing the cancellation signal.
	if s.ctx != nil {
		if err := s.ctx.Err(); err != nil {
			s.failure = err
			return err
		}
	}
	return nil
}

// A saved method must consult the live scope, never capture its services.
func (r *request) intrinsic(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if err := r.checkService(); err != nil {
		return nil, err
	}
	s := r.scope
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
