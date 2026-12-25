package tysestar_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-starlark"
	"go.starlark.net/starlark"
)

func ExampleModule_Call() {
	ctx := context.Background()
	rt := tysestar.NewRuntime(tysestar.Config{MaxSteps: 100_000})
	src := []byte(`def greet(name): return "Hello, " + name`)
	mod, err := rt.Eval(ctx, "greeting.star", src)
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"Ada", "Grace"} {
		result, err := mod.Call(ctx, "greet", starlark.String(name))
		if err != nil {
			panic(err)
		}
		fmt.Println(result)
	}
	// Output:
	// "Hello, Ada"
	// "Hello, Grace"
}

func TestEvalErrors(t *testing.T) {
	rt := tysestar.NewRuntime(tysestar.Config{})
	for _, tc := range []struct{ name, src, want string }{
		{"syntax", `def broken(`, "invalid.star:1"},
		{"initialization", `x = 1 // 0`, "zero"},
		{"no loader", `load("other.star", "x")`, "load"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod, err := rt.Eval(t.Context(), "invalid.star", []byte(tc.src))
			if mod != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Eval returned (%v, %v), want no module and error containing %q", mod, err, tc.want)
			}
		})
	}
}

func TestCallErrors(t *testing.T) {
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "state.star", []byte(`
items = []
def change():
    items.append(1)
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, want string }{
		{"missing", `no global "missing"`},
		{"items", "not callable"},
		{"change", "frozen"},
	} {
		if _, err := mod.Call(t.Context(), tc.name); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Call(%q): got %v, want error containing %q", tc.name, err, tc.want)
		}
	}
}

func TestModuleIsolation(t *testing.T) {
	rt := tysestar.NewRuntime(tysestar.Config{})
	first, err := rt.Eval(t.Context(), "same.star", []byte(`def greet(): return "Hello"`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := rt.Eval(t.Context(), "same.star", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Call(t.Context(), "greet"); !errors.Is(err, tysestar.ErrLookup) {
		t.Error("second module inherited greet")
	}
	if got, err := first.Call(t.Context(), "greet"); err != nil || got != starlark.String("Hello") {
		t.Errorf("first module after second evaluation: got (%v, %v)", got, err)
	}
}

func TestPrintIsolation(t *testing.T) {
	var outputs [2]string
	var modules [2]*tysestar.Module
	for i := range modules {
		rt := tysestar.NewRuntime(tysestar.Config{Print: func(msg string) { outputs[i] += msg }})
		mod, err := rt.Eval(t.Context(), "print.star", []byte(`
print("init")
def echo(x):
    print(x)
    return x
`))
		if err != nil {
			t.Fatal(err)
		}
		modules[i] = mod
	}
	for i, m := range modules {
		v := starlark.MakeInt(i)
		got, err := m.Call(t.Context(), "echo", v)
		if err != nil || got != v {
			t.Fatalf("echo: %v, %v", got, err)
		}
	}
	if outputs != [2]string{"init0", "init1"} {
		t.Errorf("outputs: %q", outputs)
	}
}

const work = `
def work():
    print("started")
    return sum_of_squares()
def sum_of_squares():
    total = 0
    for n in range(100000):
        total += n * n
    return total
def quick(): return 42
`

func TestExecutionControls(t *testing.T) {
	for _, op := range []string{"eval", "call"} {
		for _, mode := range []string{"before", "during", "budget"} {
			t.Run(op+"/"+mode, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				started := false
				cfg := tysestar.Config{Print: func(string) {
					started = true
					if mode == "during" {
						cancel()
					}
				}}
				want := context.Canceled
				switch mode {
				case "before":
					cancel()
				case "budget":
					cfg.MaxSteps, want = 200, tysestar.ErrStepLimit
				}
				err := runWork(t, ctx, tysestar.NewRuntime(cfg), op)
				if !errors.Is(err, want) || started != (mode != "before") {
					t.Fatalf("started=%v, error=%v, want %v", started, err, want)
				}
			})
		}
	}
}

func runWork(t *testing.T, ctx context.Context, rt *tysestar.Runtime, op string) error {
	t.Helper()
	if op == "eval" {
		_, err := rt.Eval(ctx, "work.star", []byte(work+"work()"))
		return err
	}
	mod, err := rt.Eval(t.Context(), "work.star", []byte(work))
	if err != nil {
		t.Fatal(err)
	}
	_, err = mod.Call(ctx, "work")
	got, nextErr := mod.Call(t.Context(), "quick")
	if nextErr != nil || got != starlark.MakeInt(42) {
		t.Fatalf("next call: %v, %v", got, nextErr)
	}
	return err
}

func TestTraceback(t *testing.T) {
	const src = `def inner(): return 1 // 0
def outer(): return inner()
`
	rt := tysestar.NewRuntime(tysestar.Config{})
	mod, err := rt.Eval(t.Context(), "nested.star", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	_, callErr := mod.Call(t.Context(), "outer")
	_, evalErr := rt.Eval(t.Context(), "nested.star", []byte(src+"outer()"))
	for _, err := range []error{callErr, evalErr} {
		var eval *starlark.EvalError
		if !errors.As(err, &eval) {
			t.Fatalf("lost interpreter error: %v", err)
		}
		for _, want := range []string{"nested.star:1:", "nested.star:2:", "inner", "outer", "zero"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("missing %q in %v", want, err)
			}
		}
	}
}
