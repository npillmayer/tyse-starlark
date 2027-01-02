package formatter

import (
	"fmt"
	"slices"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// BlockBuiltins supplies the immutable role declarations for the blocks namespace.
func BlockBuiltins() starlark.StringDict {
	return starlark.StringDict{
		"one":          constructor("one", signature.One, false),
		"optional":     constructor("optional", signature.Optional, false),
		"one_or_more":  constructor("one_or_more", signature.OneOrMore, true),
		"zero_or_more": constructor("zero_or_more", signature.ZeroOrMore, true),
	}
}

// A range of one item alone cannot distinguish a tuple from a single handle.
type blockRole struct {
	name     string
	rule     signature.Role
	repeated bool
}

func constructor(name string, rule func(string) signature.Role, repeated bool) *starlark.Builtin {
	return starlark.NewBuiltin("blocks."+name, func(_ *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var role string
		if err := starlark.UnpackArgs(fn.Name(), args, kwargs, "name", &role); err != nil {
			return nil, err
		}
		return blockRole{role, rule(role), repeated}, nil
	})
}

func (blockRole) Type() string          { return "BlockRole" }
func (r blockRole) String() string      { return fmt.Sprintf("<BlockRole %q>", r.name) }
func (blockRole) Freeze()               {}
func (blockRole) Truth() starlark.Bool  { return starlark.True }
func (blockRole) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: BlockRole") }

// Inputs keeps the shared signature and its Starlark representation in order.
type Inputs struct {
	Spec  signature.Spec
	roles []blockRole
}

// ParseInputs validates a nonempty tuple of role declarations from [BlockBuiltins].
// Check that the module exported inputs before passing its value here.
func ParseInputs(value starlark.Value) (Inputs, error) {
	tuple, ok := value.(starlark.Tuple)
	if !ok {
		return Inputs{}, fmt.Errorf("inputs must be a tuple of block declarations, got %s", value.Type())
	}
	roles := make([]blockRole, len(tuple))
	rules := make([]signature.Role, len(tuple))
	for i, v := range tuple {
		role, ok := v.(blockRole)
		if !ok {
			return Inputs{}, fmt.Errorf("inputs[%d]: expected a blocks declaration, got %s", i, v.Type())
		}
		roles[i], rules[i] = role, role.rule
	}
	spec, err := signature.New(rules...)
	if err != nil {
		return Inputs{}, fmt.Errorf("inputs: %w", err)
	}
	for _, role := range roles {
		if isKeyword(role.name) {
			return Inputs{}, fmt.Errorf("inputs: role %q is a Starlark keyword", role.name)
		}
	}
	return Inputs{spec, roles}, nil
}

// The API has already checked the spelling of role and parameter names.
// Let the interpreter decide which words are reserved in attribute position.
func isKeyword(name string) bool {
	_, err := (&syntax.FileOptions{}).ParseExpr("attribute", "r."+name, 0)
	return err != nil
}

// Binding describes one occurrence. The zero value binds two ordered items
// with a zero gap. Set Gap in CSS pixels or use [Inputs.WithSlots] for named
// roles. Neither form holds any borrowed handles or services.
type Binding struct {
	Gap          float32
	params       Parameters
	roles        []blockRole
	slots        signature.Slots
	invalidSlots bool
}

// WithSlots pairs content slots with the occurrence's lengths. Use [Binding.CheckCount]
// before opening each callback request. It reports a mismatched signature
// even if the slot ranges happen to agree.
func (in Inputs) WithSlots(slots signature.Slots, params Parameters) Binding {
	return Binding{roles: in.roles, slots: slots, params: params, invalidSlots: !slots.Matches(in.Spec)}
}

// CheckCount checks the signature and actual item count for the named callback.
// A mismatch returns an error matching [compose.ErrInvalidContent].
func (b Binding) CheckCount(export string, count int) error {
	if b.roles == nil {
		if count != 2 {
			return fmt.Errorf("%s requires two items, got %d: %w", export, count, compose.ErrInvalidContent)
		}
	} else if b.invalidSlots {
		return fmt.Errorf("%s: slots do not match inputs: %w", export, compose.ErrInvalidContent)
	} else if count != b.slots.Count() {
		return fmt.Errorf("%s requires %d items, got %d: %w", export, b.slots.Count(), count, compose.ErrInvalidContent)
	}
	return nil
}

// arguments provides a read-only view of either content or lengths for one callback.
type arguments struct {
	kind   string
	scope  *Scope
	names  []string
	values starlark.StringDict
}

func (b Binding) arguments(scope *Scope) (*arguments, error) {
	args := &arguments{
		kind:   "BlockArguments",
		scope:  scope,
		names:  make([]string, len(b.roles)),
		values: make(starlark.StringDict, len(b.roles)),
	}
	for i, role := range b.roles {
		start, end, ok := b.slots.Range(role.name)
		if !ok || end > len(scope.handles) {
			return nil, fmt.Errorf("invalid slots for role %q: %w", role.name, compose.ErrInvalidContent)
		}
		args.names[i] = role.name
		switch {
		case role.repeated:
			args.values[role.name] = slices.Clone(scope.handles[start:end])
		case start == end:
			args.values[role.name] = starlark.None
		default:
			args.values[role.name] = scope.handles[start]
		}
	}
	return args, nil
}

func (a *arguments) Type() string          { return a.kind }
func (a *arguments) String() string        { return "<" + a.kind + ">" }
func (*arguments) Freeze()                 {}
func (*arguments) Truth() starlark.Bool    { return starlark.True }
func (a *arguments) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: %s", a.kind) }

func (a *arguments) AttrNames() []string {
	if a.scope.owner == nil {
		return nil
	}
	return slices.Clone(a.names)
}

func (a *arguments) Attr(name string) (starlark.Value, error) {
	if a.scope.owner == nil {
		return nil, ErrClosed
	}
	return a.values[name], nil
}
