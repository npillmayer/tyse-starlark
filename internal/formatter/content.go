package formatter

import (
	"fmt"

	"go.starlark.net/starlark"
)

// A non-zero size ensures distinct live invocations have distinct addresses.
type invocation byte

// A content handle identifies a slot without retaining the scope or its inputs.
// Starlark compares these pointers by identity, even for repeated inputs.
type content struct {
	owner *invocation
	slot  int
}

func (*content) Type() string          { return "Content" }
func (*content) String() string        { return "<Content>" }
func (*content) Freeze()               {}
func (*content) Truth() starlark.Bool  { return starlark.True }
func (*content) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: Content") }
