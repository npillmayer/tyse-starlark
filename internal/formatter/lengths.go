package formatter

import (
	"fmt"

	"github.com/npillmayer/tyse-api/length"
	"github.com/npillmayer/tyse-starlark/internal/dimen"
	"go.starlark.net/starlark"
)

// ParamBuiltins supplies the declarations for the params namespace.
func ParamBuiltins() starlark.StringDict {
	return starlark.StringDict{"length": starlark.NewBuiltin("params.length", declareLength)}
}

type lengthParam struct {
	name     string
	fallback starlark.Value // nil means omitted. An explicit None is invalid.
}

func declareLength(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var p lengthParam
	if len(args) > 1 {
		return nil, fmt.Errorf("%s: supply the default by keyword", fn.Name())
	}
	if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "name", &p.name, "default?", &p.fallback); err != nil {
		return nil, err
	}
	return &p, nil
}

func (*lengthParam) Type() string          { return "LengthParam" }
func (p *lengthParam) String() string      { return fmt.Sprintf("<LengthParam %q>", p.name) }
func (*lengthParam) Truth() starlark.Bool  { return starlark.True }
func (*lengthParam) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: LengthParam") }
func (p *lengthParam) Freeze() {
	if p.fallback != nil {
		p.fallback.Freeze()
	}
}

// ParseLengths checks the optional frozen length_params export, including
// defaults that an occurrence might override. Pass nil for an absent export.
func ParseLengths(value starlark.Value) (length.Spec, error) {
	if value == nil {
		return length.Spec{}, nil
	}
	tuple, ok := value.(starlark.Tuple)
	if !ok {
		return length.Spec{}, fmt.Errorf("length_params must be a tuple of length declarations, got %s", value.Type())
	}
	params := make([]length.Parameter, len(tuple))
	for i, v := range tuple {
		p, ok := v.(*lengthParam)
		if !ok {
			return length.Spec{}, fmt.Errorf("length_params[%d]: expected a params.length declaration, got %s", i, v.Type())
		}
		if p.fallback == nil {
			params[i] = length.Required(p.name)
			continue
		}
		fallback, ok := p.fallback.(dimen.Length)
		if !ok {
			return length.Spec{}, fmt.Errorf("length_params[%d]: default for %q must be a Length, got %s", i, p.name, p.fallback.Type())
		}
		x, err := length.FromPixels(fallback.Pixels())
		if err != nil {
			return length.Spec{}, fmt.Errorf("length_params[%d]: default for %q: %w", i, p.name, err)
		}
		params[i] = length.Defaulted(p.name, x)
	}
	spec, err := length.New(params...)
	if err != nil {
		return length.Spec{}, fmt.Errorf("length_params: %w", err)
	}
	for _, name := range spec.Names() {
		if isKeyword(name) {
			return length.Spec{}, fmt.Errorf("length_params: parameter %q is a Starlark keyword", name)
		}
	}
	return spec, nil
}

// Parameters holds detached script lengths for one occurrence. Only the
// read-only view over these values needs to be renewed for each callback.
type Parameters struct {
	names  []string
	values starlark.StringDict
}

// BindLengths resolves overrides and defaults before any content is bound.
func BindLengths(spec length.Spec, args ...length.Argument) (Parameters, error) {
	bound, err := spec.Bind(args...)
	if err != nil {
		return Parameters{}, err
	}
	names := spec.Names()
	if len(names) == 0 {
		return Parameters{}, nil
	}
	values := make(starlark.StringDict, len(names))
	for _, name := range names {
		x, _ := bound.Lookup(name) // Bind supplies every declared length.
		values[name] = dimen.FromValue(x)
	}
	return Parameters{names, values}, nil
}
