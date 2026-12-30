package tysestar_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-starlark"
	"github.com/npillmayer/tyse-starlark/internal/formatter"
	"go.starlark.net/starlark"
)

// Returning a borrowed handle tests transport, not the formatter protocol.
const contentScript = `
def choose_description(items):
    label, description = items
    return description

def choose_label(items):
    label, description = items
    return label

def replay(items, previous):
    return previous

def reject(items):
    label, description = items
    fail("rejected " + type(label))

def exhaust(items):
    label, description = items
    for i in range(10000):
        label, description = description, label
    return label
`

func contentFixture(t *testing.T) (*tysestar.Module, []compose.Content) {
	t.Helper()
	rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 500})
	mod, err := rt.Eval(t.Context(), "content.star", []byte(contentScript))
	if err != nil {
		t.Fatal(err)
	}
	return mod, formatterInputs(t)
}

func formatterInputs(t *testing.T) []compose.Content {
	t.Helper()
	var inputs []compose.Content
	for _, width := range []float32{20, 30} {
		box, err := compose.EmptyBox(width, 10)
		if err != nil {
			t.Fatal(err)
		}
		item, err := compose.NewBoxContent(box, compose.BlockOptions{})
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, item)
	}
	return inputs
}

func callContent(t *testing.T, mod *tysestar.Module, inputs []compose.Content, name string, extra ...starlark.Value) (compose.Content, starlark.Value, error) {
	t.Helper()
	scope, err := formatter.NewScope(inputs)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()
	items := scope.Items()
	t.Cleanup(func() {
		if _, err := scope.Resolve(items[0]); !errors.Is(err, formatter.ErrClosed) {
			t.Errorf("%s left its scope open: %v", name, err)
		}
	})
	args := append([]starlark.Value{items}, extra...)
	value, err := mod.Call(t.Context(), name, args...)
	if err != nil {
		return compose.Content{}, nil, err
	}
	item, err := scope.Resolve(value)
	return item, value, err
}

func TestContentRoundTrip(t *testing.T) {
	mod, inputs := contentFixture(t)
	got, previous, err := callContent(t, mod, inputs, "choose_description")
	if err != nil || got != inputs[1] {
		t.Fatalf("description: got %v, %v; want second input", got, err)
	}
	got, _, err = callContent(t, mod, inputs, "replay", previous)
	if got.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("replayed handle: got %v, %v; want invalid content", got, err)
	}
	got, _, err = callContent(t, mod, inputs, "choose_label")
	if err != nil || got != inputs[0] {
		t.Fatalf("label: got %v, %v; want first input", got, err)
	}
}

func TestContentCallFailures(t *testing.T) {
	mod, inputs := contentFixture(t)
	for _, name := range []string{"reject", "exhaust"} {
		t.Run(name, func(t *testing.T) {
			got, _, err := callContent(t, mod, inputs, name)
			var eval *starlark.EvalError
			if got.Valid() || !errors.As(err, &eval) || !strings.Contains(err.Error(), "content.star:") || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected no content and a script traceback, got %v, %v", got, err)
			}
			if name == "reject" && !strings.Contains(err.Error(), "rejected Content") {
				t.Errorf("missing script failure: %v", err)
			}
			if name == "exhaust" && !errors.Is(err, tysestar.ErrStepLimit) {
				t.Errorf("missing step limit: %v", err)
			}
		})
	}
}

func TestContentConcurrentCalls(t *testing.T) {
	mod, inputs := contentFixture(t)
	for i, name := range []string{"choose_label", "choose_description"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := callContent(t, mod, inputs, name)
			if err != nil || got != inputs[i] {
				t.Fatalf("expected input %d, got %v, %v", i, got, err)
			}
		})
	}
}
