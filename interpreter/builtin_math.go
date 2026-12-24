package interpreter

import (
	"fmt"
	"math"
)

// The math_ family: numbers (design.md §10).
func mathBuiltins() []*Builtin {
	xParam := Param{Name: "x", Aliases: []string{"number"}, Doc: "a number"}

	// oneNumber makes a builtin that takes one number and gives one back.
	oneNumber := func(name, doc, example string, do func(Number) (Value, error)) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, Params: []Param{xParam}, Example: example,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				x, err := asNumber(name, "x", args[0])
				if err != nil {
					return nil, err
				}
				return do(x)
			},
		}
	}
	// toWhole gives a decimal's whole-number value, if it fits.
	toWhole := func(name string, f float64) (Value, error) {
		if math.Abs(f) >= 9.2e18 {
			return nil, fmt.Errorf("%s: the result is too big for a whole number", name)
		}
		return Number{Int: int64(f)}, nil
	}

	return []*Builtin{
		oneNumber("math_abs", "The number without its minus sign: math_abs(-5) is 5.", "cmd_print math_abs(-5)",
			func(x Number) (Value, error) {
				if x.IsDecimal {
					return Number{IsDecimal: true, Float: math.Abs(x.Float)}, nil
				}
				if x.Int == math.MinInt64 {
					return nil, fmt.Errorf("math_abs: %s", tooBigForWhole)
				}
				return Number{Int: max(x.Int, -x.Int)}, nil
			}),
		oneNumber("math_round", "Rounds to the nearest whole number. Halves round away from zero: 2.5 gives 3.",
			"cmd_print math_round(2.5)",
			func(x Number) (Value, error) {
				if !x.IsDecimal {
					return x, nil
				}
				return toWhole("math_round", math.Round(x.Float))
			}),
		oneNumber("math_floor", "Rounds down to a whole number: 2.7 gives 2, -2.5 gives -3.", "cmd_print math_floor(2.7)",
			func(x Number) (Value, error) {
				if !x.IsDecimal {
					return x, nil
				}
				return toWhole("math_floor", math.Floor(x.Float))
			}),
		oneNumber("math_ceil", "Rounds up to a whole number: 2.1 gives 3.", "cmd_print math_ceil(2.1)",
			func(x Number) (Value, error) {
				if !x.IsDecimal {
					return x, nil
				}
				return toWhole("math_ceil", math.Ceil(x.Float))
			}),
		oneNumber("math_sqrt", "The square root: math_sqrt(9) is 3.", "cmd_print math_sqrt(9)",
			func(x Number) (Value, error) {
				if x.asFloat() < 0 {
					return nil, fmt.Errorf("math_sqrt: a negative number (%s) has no square root", Show(x))
				}
				return Number{IsDecimal: true, Float: math.Sqrt(x.asFloat())}, nil
			}),
		{
			Name: "math_max",
			Doc:  "The bigger of two numbers. For the biggest in a list, use: max of numbers.",
			Params: []Param{
				{Name: "a", Doc: "a number"},
				{Name: "b", Doc: "another number"},
			},
			Example: "cmd_print math_max(3, 7)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return pickNumber("math_max", args, 1)
			},
		},
		{
			Name: "math_min",
			Doc:  "The smaller of two numbers. For the smallest in a list, use: min of numbers.",
			Params: []Param{
				{Name: "a", Doc: "a number"},
				{Name: "b", Doc: "another number"},
			},
			Example: "cmd_print math_min(3, 7)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return pickNumber("math_min", args, -1)
			},
		},
		{
			Name: "math_random",
			Doc:  "A random whole number from one number to another, both included: math_random(1, 6) is like a dice.",
			Params: []Param{
				{Name: "from", Doc: "the smallest it can be"},
				{Name: "to", Doc: "the biggest it can be"},
			},
			Example: "dice = math_random(1, 6)\ncmd_print dice",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				from, err := asWhole("math_random", "from", args[0])
				if err != nil {
					return nil, err
				}
				to, err := asWhole("math_random", "to", args[1])
				if err != nil {
					return nil, err
				}
				if from > to {
					return nil, fmt.Errorf("math_random: from (%d) is bigger than to (%d)", from, to)
				}
				if to-from < 0 || to-from == math.MaxInt64 { // the range doesn't fit in a whole number
					return nil, fmt.Errorf("math_random: the range from %d to %d is too big", from, to)
				}
				return Number{Int: from + in.random.Int64N(to-from+1)}, nil
			},
		},
	}
}

// pickNumber gives the bigger (want 1) or smaller (want -1) of two numbers.
func pickNumber(name string, args []Value, want int) (Value, error) {
	a, err := asNumber(name, "a", args[0])
	if err != nil {
		return nil, err
	}
	b, err := asNumber(name, "b", args[1])
	if err != nil {
		return nil, err
	}
	if compareValues(b, a) == want {
		return b, nil
	}
	return a, nil
}
