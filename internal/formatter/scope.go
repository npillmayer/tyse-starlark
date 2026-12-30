// Package formatter binds borrowed inputs to a single Starlark invocation.
//
// Create a fresh [Scope] for each call, including retries, and defer
// [Scope.Close] immediately after successful construction. Pass [Scope.Items]
// to the script and resolve any selected item through that same scope before
// returning. Closing the scope releases its references, not the caller's inputs.
//
// Each Starlark Content value identifies one slot in one invocation. It holds
// no native content or reference back to the scope. Freezing or retaining a
// value cannot extend its lifetime. Scripts can compare handles for identity
// but cannot construct, inspect, iterate over or hash them.
package formatter

import (
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

// ErrClosed indicates that the callback no longer has access to its inputs.
var ErrClosed = errors.New("formatter scope is closed")

// Scope preserves the original item handles and slot order for one callback.
// Use it synchronously and do not copy it. The zero value is closed.
type Scope struct {
	items    []compose.Content
	owner    *invocation
	handles  starlark.Tuple
	services compose.MeasurementServices
	failure  error // First measurement failure; do not retry in this scope.
}

// NewScope snapshots the slots admitted by compose.Execution. The formatter
// determines how many items it requires.
func NewScope(items []compose.Content) (*Scope, error) {
	for i, item := range items {
		if !item.Valid() {
			return nil, fmt.Errorf("formatter slot %d: %w", i, compose.ErrInvalidContent)
		}
	}
	s := &Scope{
		items:   slices.Clone(items),
		owner:   new(invocation),
		handles: make(starlark.Tuple, len(items)),
	}
	for i := range items {
		s.handles[i] = &content{owner: s.owner, slot: i}
	}
	return s, nil
}

// Items returns the opaque Starlark handles in source order. Each call shares
// the same slot identities but not the tuple's backing slice. After [Scope.Close]
// it returns nil.
func (s *Scope) Items() starlark.Tuple {
	return slices.Clone(s.handles)
}

// Resolve returns the original input without consuming it. Only handles issued
// by this callback are valid, even when a later trial uses the same inputs.
// Errors match [ErrClosed] after closure or [compose.ErrInvalidContent] for
// an invalid or foreign handle in an open scope.
func (s *Scope) Resolve(value starlark.Value) (compose.Content, error) {
	if s.owner == nil {
		return compose.Content{}, ErrClosed
	}
	h, ok := value.(*content)
	if !ok || h == nil {
		return compose.Content{}, fmt.Errorf("expected Content: %w", compose.ErrInvalidContent)
	}
	if h.owner != s.owner {
		return compose.Content{}, fmt.Errorf("Content belongs to another callback: %w", compose.ErrInvalidContent)
	}
	if h.slot < 0 || h.slot >= len(s.items) || s.handles[h.slot] != h {
		return compose.Content{}, fmt.Errorf("invalid Content slot: %w", compose.ErrInvalidContent)
	}
	return s.items[h.slot], nil
}

// Close releases the borrowed inputs and invalidates resolution. Repeated calls
// have no effect.
func (s *Scope) Close() {
	*s = Scope{}
}
