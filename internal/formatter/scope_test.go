package formatter

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

func boxContent(t *testing.T, width float32) compose.Content {
	t.Helper()
	box, err := compose.EmptyBox(width, 10)
	if err != nil {
		t.Fatal(err)
	}
	item, err := compose.NewBoxContent(box, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestScopePreservesSlots(t *testing.T) {
	a, b := boxContent(t, 20), boxContent(t, 30)
	items := []compose.Content{a, b}
	first, err := NewScope(items)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(items)
	second, err := NewScope(items)
	if err != nil {
		t.Fatal(err)
	}
	clear(items)
	if !slices.Equal(first.items, []compose.Content{a, b}) {
		t.Error("first scope lost its original slots")
	}
	if !slices.Equal(second.items, []compose.Content{b, a}) {
		t.Error("second scope lost its original slots")
	}
}

func TestScopePreservesRepeatedItems(t *testing.T) {
	item := boxContent(t, 20)
	items := []compose.Content{item, item, item}
	scope, err := NewScope(items)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(scope.items, items) {
		t.Error("repeated items must retain separate slots")
	}
}

func TestScopeRejectsInvalidItem(t *testing.T) {
	scope, err := NewScope([]compose.Content{boxContent(t, 20), {}})
	if scope != nil || !errors.Is(err, compose.ErrInvalidContent) || !strings.Contains(err.Error(), "slot 1") {
		t.Fatalf("expected no scope and invalid content at slot 1, got %v, %v", scope, err)
	}
}

func TestScopeResolve(t *testing.T) {
	inputs := []compose.Content{boxContent(t, 20), boxContent(t, 30)}
	scope, err := NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	for i, handle := range scope.Items() {
		for range 2 {
			if got, err := scope.Resolve(handle); err != nil || got != inputs[i] {
				t.Fatalf("slot %d: expected original input, got %v, %v", i, got, err)
			}
		}
	}
}

func TestScopeRejectsInvalidHandles(t *testing.T) {
	scope, err := NewScope([]compose.Content{boxContent(t, 20)})
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	for _, tc := range []struct {
		value   starlark.Value
		message string
	}{
		{starlark.None, "expected Content"},
		{(*content)(nil), "expected Content"},
		{&content{scope.owner, -1}, "invalid Content slot"},
		{&content{scope.owner, 1}, "invalid Content slot"},
		{&content{scope.owner, 0}, "invalid Content slot"}, // Not the issued pointer.
	} {
		got, err := scope.Resolve(tc.value)
		if got.Valid() || !errors.Is(err, compose.ErrInvalidContent) || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("expected %q, got %v, %v", tc.message, got, err)
		}
	}
}

func TestScopeExpiry(t *testing.T) {
	inputs := []compose.Content{boxContent(t, 20)}
	first, err := NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	handle := first.Items()[0]
	checkForeign := func() {
		t.Helper()
		other, err := NewScope(inputs)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		got, err := other.Resolve(handle)
		if got.Valid() || !errors.Is(err, compose.ErrInvalidContent) || !strings.Contains(err.Error(), "another callback") {
			t.Fatalf("expected foreign handle rejection, got %v, %v", got, err)
		}
	}
	checkForeign()
	first.Close()
	first.Close()
	if first.items != nil || first.Items() != nil || first.owner != nil {
		t.Fatal("closed scope retained callback state")
	}
	if got, err := first.Resolve(handle); got.Valid() || !errors.Is(err, ErrClosed) {
		t.Fatalf("expected closed scope, got %v, %v", got, err)
	}
	checkForeign()
}

func TestScopeCallError(t *testing.T) {
	cause := errors.New("native failure")
	s := &Scope{failure: cause}
	if s.CallError(nil) != cause || s.CallError(cause) != cause {
		t.Fatal("lost or duplicated the native failure")
	}
	script := errors.New("script traceback")
	err := s.CallError(script)
	s.Close()
	if !errors.Is(err, script) || !errors.Is(err, cause) {
		t.Errorf("lost a cause after closing: %v", err)
	}
	if s.failure != nil || s.CallError(script) != script {
		t.Error("closed scope retained failure state")
	}
}
