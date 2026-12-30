package formatter

import (
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"go.starlark.net/starlark"
)

func TestContentValue(t *testing.T) {
	scope, err := NewScope([]compose.Content{boxContent(t, 20)})
	if err != nil {
		t.Fatal(err)
	}
	item := scope.Items()[0]
	item.Freeze()
	if item.Type() != "Content" || item.String() != "<Content>" || !item.Truth() {
		t.Errorf("unexpected frozen value: %s %s (truth %v)", item.Type(), item, item.Truth())
	}
	if err := starlark.NewDict(1).SetKey(item, starlark.None); err == nil {
		t.Error("dictionary accepted a Content key")
	}
	switch item.(type) {
	case starlark.HasAttrs, starlark.Indexable, starlark.Iterable, starlark.Callable:
		t.Error("Content must be opaque")
	}
}

func TestContentIdentity(t *testing.T) {
	block := boxContent(t, 20)
	inputs := []compose.Content{block, block}
	scope, err := NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	items := scope.Items()
	if len(items) != len(inputs) || scope.owner == retry.owner {
		t.Fatal("expected two slots and independent invocation identities")
	}
	for i, item := range items {
		h, ok := item.(*content)
		if !ok || h.owner != scope.owner || h.slot != i {
			t.Fatalf("wrong handle for slot %d", i)
		}
	}
	first := items[0]
	items.Freeze()
	items[0] = starlark.None // A Go caller cannot overwrite the scope's tuple.
	for _, tc := range []struct {
		name  string
		other starlark.Value
		want  bool
	}{
		{"same slot", scope.Items()[0], true},
		{"repeated input", items[1], false},
		{"retry", retry.Items()[0], false},
	} {
		if got, err := starlark.Equal(first, tc.other); err != nil || got != tc.want {
			t.Errorf("%s: equality = %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}
