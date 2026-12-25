package dimen

import (
	"fmt"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

var (
	_ starlark.HasUnary  = Length{}
	_ starlark.HasBinary = Length{}
)

// Unary implements negation and leaves other operators to Starlark.
func (l Length) Unary(op syntax.Token) (starlark.Value, error) {
	if op != syntax.MINUS {
		return nil, nil
	}
	return FromPixels(-l.px)
}

// Binary preserves dimensions except when dividing two lengths. Returning
// (nil, nil) lets Starlark handle unsupported operand combinations.
func (l Length) Binary(op syntax.Token, other starlark.Value, side starlark.Side) (starlark.Value, error) {
	// Only scalar multiplication accepts a length on the right when the
	// left operand has declined the operation.
	if side == starlark.Right && op != syntax.STAR {
		return nil, nil
	}
	if r, ok := other.(Length); ok {
		switch op {
		case syntax.PLUS:
			return FromPixels(l.px + r.px)
		case syntax.MINUS:
			return FromPixels(l.px - r.px)
		case syntax.SLASH:
			return ratio(l.px, r.px)
		}
		return nil, nil
	}
	if op == syntax.STAR || op == syntax.SLASH {
		return l.scale(op, other)
	}
	return nil, nil
}

func (l Length) scale(op syntax.Token, other starlark.Value) (starlark.Value, error) {
	n, ok := starlark.AsFloat(other)
	if !ok {
		return nil, nil
	}
	if !finite(n) {
		return nil, fmt.Errorf("length scalar must be finite")
	}
	if op == syntax.STAR {
		return FromPixels(l.px * n)
	}
	if n == 0 {
		return nil, fmt.Errorf("length division by zero")
	}
	return FromPixels(l.px / n)
}

func ratio(a, b float64) (starlark.Value, error) {
	if b == 0 {
		return nil, fmt.Errorf("length division by zero")
	}
	q := a / b
	if !finite(q) {
		return nil, fmt.Errorf("length ratio must be finite")
	}
	return starlark.Float(q), nil
}
