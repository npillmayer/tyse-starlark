// Package tysestar evaluates Starlark modules for TySE extensions.
//
// Use [Runtime.Eval] with trusted source bytes, then [Module.Call] to invoke
// a global by name. Scripts have unit constructors, compose operations and
// declarations for block roles and length parameters. The runtime has no module loader.
//
// For named content, set a positive [Config.MaxSteps] before evaluation
// and pass the result of [Module.BlockFormatter] to the extension service.
// For named lengths, use [Module.BlockFormatterPlan] and bind each occurrence.
// For two ordered items with a host-supplied gap, use [Module.TwoBlockFormatter].
// The step budget applies separately to initialization and each callback.
// It does not bound compilation time, memory use or synchronous Go calls.
package tysestar

import (
	"context"
	"errors"
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

var (
	// ErrStepLimit indicates that the operation reached its interpreter step budget.
	ErrStepLimit = errors.New("Starlark step limit reached")
	// ErrLookup indicates a missing export or a non-callable entry point.
	ErrLookup = errors.New("Starlark entry point unavailable")
)

// Config controls each evaluation and call independently.
type Config struct {
	// MaxSteps limits interpreter steps per operation. Zero disables the limit.
	MaxSteps uint64
	// Print receives script output synchronously. Nil discards output.
	// Concurrent operations may invoke Print concurrently.
	Print func(string)
}

// Runtime holds reusable execution settings. Its zero value uses Config{}.
type Runtime struct {
	config Config
}

// NewRuntime returns a runtime with a copy of config.
func NewRuntime(config Config) *Runtime { return &Runtime{config: config} }

// Module holds the frozen globals and runtime settings of one evaluation.
type Module struct {
	config  Config
	globals starlark.StringDict
}

// Eval runs trusted Starlark source and freezes the resulting globals.
// The filename labels diagnostics only. A load statement fails at evaluation.
// Interpreter errors retain their traceback and unwrap to [starlark.EvalError].
func (r *Runtime) Eval(ctx context.Context, filename string, src []byte) (*Module, error) {
	return run(ctx, r.config, filename, func(thread *starlark.Thread) (*Module, error) {
		// ExecFileOptions freezes the globals after module initialization.
		globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, filename, src, predeclared())
		if err != nil {
			return nil, err
		}
		return &Module{config: r.config, globals: globals}, nil
	})
}

// Call invokes a module-level function with positional arguments on a fresh
// thread. Missing and non-callable globals return errors matching [ErrLookup].
// Use [errors.Is] to check for [ErrStepLimit] or context cancellation.
// The caller supplies the arguments directly and owns any mutable values.
func (m *Module) Call(ctx context.Context, name string, args ...starlark.Value) (starlark.Value, error) {
	return run(ctx, m.config, name, func(thread *starlark.Thread) (starlark.Value, error) {
		fn, err := m.lookup(name)
		if err != nil {
			return nil, err
		}
		return starlark.Call(thread, fn, starlark.Tuple(args), nil)
	})
}

func (m *Module) lookup(name string) (starlark.Callable, error) {
	value, ok := m.globals[name]
	if !ok {
		return nil, fmt.Errorf("%w: module has no global %q", ErrLookup, name)
	}
	fn, ok := value.(starlark.Callable)
	if !ok {
		return nil, fmt.Errorf("%w: global %q is not callable (type %s)", ErrLookup, name, value.Type())
	}
	return fn, nil
}

// run owns the thread and its cancellation hook for exactly one operation.
func run[T any](ctx context.Context, cfg Config, name string, execute func(*starlark.Thread) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	thread := &starlark.Thread{Name: name}
	thread.Print = func(_ *starlark.Thread, msg string) {
		if cfg.Print != nil {
			cfg.Print(msg)
		}
	}
	var reason error
	if cfg.MaxSteps > 0 {
		thread.SetMaxExecutionSteps(cfg.MaxSteps)
		thread.OnMaxSteps = func(t *starlark.Thread) {
			reason = ErrStepLimit
			t.Cancel(reason.Error())
		}
	}
	stop := context.AfterFunc(ctx, func() { thread.Cancel(ctx.Err().Error()) })
	defer stop()

	result, err := execute(thread)
	// Cancellation may arrive while a synchronous built-in is finishing.
	if cause := ctx.Err(); cause != nil {
		reason = cause
	}
	if eval, ok := err.(*starlark.EvalError); ok {
		return zero, &executionError{eval, reason}
	}
	if reason != nil {
		return zero, reason
	}
	return result, err
}

// executionError shows the traceback without losing the interpreter error.
type executionError struct {
	eval   *starlark.EvalError
	reason error
}

func (e *executionError) Error() string        { return e.eval.Backtrace() }
func (e *executionError) Unwrap() error        { return e.eval }
func (e *executionError) Is(target error) bool { return e.reason == target }
