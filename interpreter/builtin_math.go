package interpreter

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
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
		{
			Name: "math_round",
			Doc: "Rounds to the nearest whole number, or to a number of decimals. Halves round away from zero: " +
				"2.5 gives 3. For text with an exact number of decimals (like 2.50), use string_from_number.",
			Params: []Param{
				xParam,
				{Name: "decimals", Doc: "how many decimals to keep", Default: Number{Int: 0}},
			},
			Example: "cmd_print math_round(2.5)\ncmd_print math_round(3.14159, decimals = 2)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				x, err := asNumber("math_round", "x", args[0])
				if err != nil {
					return nil, err
				}
				decimals, err := asDecimals("math_round", args[1])
				if err != nil {
					return nil, err
				}
				if !x.IsDecimal {
					return x, nil // already whole
				}
				if decimals == 0 {
					return toWhole("math_round", math.Round(x.Float))
				}
				rounded, _ := strconv.ParseFloat(roundDecimals(x, decimals), 64)
				return Number{IsDecimal: true, Float: rounded}, nil
			},
		},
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

		// Angles are in radians, like in every maths book and other language,
		// so formulas can be copied as they are. math_radians turns degrees
		// into radians: math_sin(math_radians(30)).
		{
			Name: "math_pi", Doc: "The number pi, 3.14159...: half a turn, in radians.",
			Example: "cmd_print math_pi()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return Number{IsDecimal: true, Float: math.Pi}, nil
			},
		},
		oneNumber("math_sin", "The sine of an angle in radians. For degrees: math_sin(math_radians(30)) is 0.5.",
			"cmd_print math_sin(math_radians(30))",
			func(x Number) (Value, error) { return sideResult(math.Sin(x.asFloat())), nil }),
		oneNumber("math_cos", "The cosine of an angle in radians. For degrees: math_cos(math_radians(60)) is 0.5.",
			"cmd_print math_cos(math_radians(60))",
			func(x Number) (Value, error) { return sideResult(math.Cos(x.asFloat())), nil }),
		oneNumber("math_tan", "The tangent of an angle in radians. For degrees: math_tan(math_radians(45)) is 1.",
			"cmd_print math_tan(math_radians(45))",
			func(x Number) (Value, error) { return sideResult(math.Tan(x.asFloat())), nil }),
		{
			Name: "math_angle_of",
			Doc: "The angle (in radians) of the line from 0, 0 to x, y, from -pi to pi. " +
				"For games: the direction from one thing to another is math_angle_of(to_x - from_x, to_y - from_y).",
			Params: []Param{
				{Name: "x", Doc: "how far across"},
				{Name: "y", Doc: "how far up (or down)"},
			},
			Example: "cmd_print math_degrees(math_angle_of(1, 1))",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				x, err := asNumber("math_angle_of", "x", args[0])
				if err != nil {
					return nil, err
				}
				y, err := asNumber("math_angle_of", "y", args[1])
				if err != nil {
					return nil, err
				}
				return Number{IsDecimal: true, Float: math.Atan2(y.asFloat(), x.asFloat())}, nil
			},
		},
		oneNumber("math_radians", "Turns degrees into radians: math_radians(180) is pi.",
			"cmd_print math_radians(180)",
			func(x Number) (Value, error) { return Number{IsDecimal: true, Float: x.asFloat() * math.Pi / 180}, nil }),
		oneNumber("math_degrees", "Turns radians into degrees: math_degrees(math_pi()) is 180.",
			"cmd_print math_degrees(math_pi())",
			func(x Number) (Value, error) { return angleResult(x.asFloat() * 180 / math.Pi), nil }),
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

// roundDecimals rounds a number to some decimals, as text with exactly that
// many ("2.50"). It rounds the number the way it's shown, not its exact
// binary value: 1.005 is stored as 1.00499999..., but people see 1.005 and
// expect 1.01. Halves round away from zero.
func roundDecimals(n Number, decimals int) string {
	var exact big.Rat
	if n.IsDecimal {
		exact.SetString(strconv.FormatFloat(n.Float, 'g', -1, 64)) // the shortest form: "1.005"
	} else {
		exact.SetInt64(n.Int)
	}
	return exact.FloatString(decimals) // rounds halves away from zero
}

// asDecimals checks a number of decimals: a whole number from 0 to 100.
func asDecimals(builtin string, value Value) (int, error) {
	decimals, err := asWhole(builtin, "decimals", value)
	if err != nil {
		return 0, err
	}
	if decimals < 0 || decimals > 100 {
		return 0, fmt.Errorf("%s: decimals must be from 0 to 100, but got %d", builtin, decimals)
	}
	return int(decimals), nil
}

// angleResult rounds a result people read or compare (degrees, and sin, cos
// and tan) to 15 significant digits, the most a decimal holds for sure.
// Radians aren't rounded: they go on into sin and cos, and rounding them
// would make those a tiny bit off. Decimals in a computer are a
// tiny bit off, so math_sin(math_radians(30)) would be 0.49999999999999994;
// beginners expect 0.5, and `== 0.5` to be true.
func angleResult(f float64) Number {
	if !math.IsInf(f, 0) && !math.IsNaN(f) {
		f, _ = strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64)
	}
	return Number{IsDecimal: true, Float: f}
}

// sideResult is angleResult for sin, cos and tan, which also snap what's
// next to nothing to 0: math_sin(math_pi()) is 0, not 0.000000000000000122.
func sideResult(f float64) Number {
	if math.Abs(f) < 1e-14 {
		return Number{IsDecimal: true, Float: 0}
	}
	return angleResult(f)
}
