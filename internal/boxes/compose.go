package boxes

import (
	"fmt"
	"math"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// Builtins returns the finished-box operations for the compose namespace.
func Builtins() starlark.StringDict {
	return starlark.StringDict{
		"empty_box": starlark.NewBuiltin("compose.empty_box", emptyBox),
		"hspace":    spacer("compose.hspace", "width", compose.HSpace),
		"vspace":    spacer("compose.vspace", "height", compose.VSpace),
		"hbox":      packer("compose.hbox", compose.HBox),
		"vbox":      packer("compose.vbox", compose.VBox),
	}
}

// dimension validates the original length before converting to layout precision.
type dimension float32

func (d *dimension) Unpack(v starlark.Value) error {
	l, ok := v.(dimen.Length)
	if !ok {
		return fmt.Errorf("got %s, want Length", v.Type())
	}
	px := l.Pixels()
	if px < 0 || px > math.MaxFloat32 {
		return fmt.Errorf("expected a nonnegative dimension in float32 range, got %s", l)
	}
	*d = dimension(px)
	return nil
}

func emptyBox(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var width, height dimension
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "width", &width, "height", &height); err != nil {
		return nil, err
	}
	return wrap(compose.EmptyBox(float32(width), float32(height)))
}

func spacer(name, arg string, makeSpace func(float32) (compose.Box, error)) *starlark.Builtin {
	return starlark.NewBuiltin(name, func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var size dimension
		if err := starlark.UnpackArgs(name, args, kwargs, arg, &size); err != nil {
			return nil, err
		}
		return wrap(makeSpace(float32(size)))
	})
}

// packer leaves alignment, nesting and empty input semantics to the native API.
func packer(name string, pack func(...compose.Box) (compose.Box, error)) *starlark.Builtin {
	return starlark.NewBuiltin(name, func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if len(kwargs) != 0 {
			return nil, fmt.Errorf("%s: expected positional boxes, got keyword %s", name, kwargs[0][0])
		}
		children := make([]compose.Box, len(args))
		for i, arg := range args {
			child, err := Unwrap(arg)
			if err != nil {
				return nil, fmt.Errorf("%s: child %d: %w", name, i+1, err)
			}
			children[i] = child
		}
		return wrap(pack(children...))
	})
}

func wrap(native compose.Box, err error) (starlark.Value, error) {
	if err != nil {
		return nil, err
	}
	return box{native}, nil
}
