package interpreter

import (
	"math"
	"testing"
)

func whole(n int64) Number     { return Number{Int: n} }
func decimal(f float64) Number { return Number{IsDecimal: true, Float: f} }

func TestArithmetic(t *testing.T) {
	tests := []struct {
		a        Number
		operator string
		b        Number
		want     Number
	}{
		{whole(2), "+", whole(3), whole(5)},
		{whole(2), "-", whole(3), whole(-1)},
		{whole(4), "*", whole(3), whole(12)},
		{whole(1), "+", decimal(0.5), decimal(1.5)},

		// / stays whole when it divides exactly.
		{whole(6), "/", whole(2), whole(3)},
		{whole(7), "/", whole(2), decimal(3.5)},
		{whole(-6), "/", whole(4), decimal(-1.5)},

		// // rounds down, also for negatives.
		{whole(7), "//", whole(2), whole(3)},
		{whole(-7), "//", whole(2), whole(-4)},
		{whole(7), "//", whole(-2), whole(-4)},
		{whole(-7), "//", whole(-2), whole(3)},
		{whole(-6), "//", whole(2), whole(-3)},
		{decimal(7.5), "//", whole(2), decimal(3)},
		{decimal(-7.5), "//", whole(2), decimal(-4)},

		// % takes the sign of the right side.
		{whole(7), "%", whole(3), whole(1)},
		{whole(-1), "%", whole(3), whole(2)},
		{whole(1), "%", whole(-3), whole(-2)},
		{whole(-7), "%", whole(-3), whole(-1)},
		{whole(6), "%", whole(3), whole(0)},
		{decimal(-1.5), "%", whole(2), decimal(0.5)},

		{whole(2), "^", whole(10), whole(1024)},
		{whole(2), "^", whole(0), whole(1)},
		{whole(-3), "^", whole(3), whole(-27)},
		{whole(2), "^", whole(62), whole(1 << 62)},
		{whole(2), "^", whole(-1), decimal(0.5)},
		{decimal(9), "^", decimal(0.5), decimal(3)},

		// The edges of whole numbers still work when they fit.
		{whole(math.MaxInt64), "-", whole(1), whole(math.MaxInt64 - 1)},
		{whole(math.MinInt64), "+", whole(1), whole(math.MinInt64 + 1)},
		{whole(math.MinInt64), "%", whole(-1), whole(0)},
		{whole(-2), "^", whole(63), whole(math.MinInt64)},
	}

	for _, test := range tests {
		got, problem := arithmetic(test.operator, test.a, test.b)
		if problem != "" {
			t.Errorf("%s %s %s: unexpected problem %q", Show(test.a), test.operator, Show(test.b), problem)
			continue
		}
		if got != test.want {
			t.Errorf("%s %s %s = %+v, want %+v", Show(test.a), test.operator, Show(test.b), got, test.want)
		}
	}
}

func TestArithmeticProblems(t *testing.T) {
	tests := []struct {
		a        Number
		operator string
		b        Number
		want     string
	}{
		{whole(math.MaxInt64), "+", whole(1), tooBigForWhole},
		{whole(math.MinInt64), "-", whole(1), tooBigForWhole},
		{whole(math.MaxInt64), "*", whole(2), tooBigForWhole},
		{whole(math.MinInt64), "*", whole(-1), tooBigForWhole},
		{whole(-1), "*", whole(math.MinInt64), tooBigForWhole},
		{whole(math.MinInt64), "/", whole(-1), tooBigForWhole},
		{whole(math.MinInt64), "//", whole(-1), tooBigForWhole},
		{whole(2), "^", whole(63), tooBigForWhole},
		{whole(10), "^", whole(100), tooBigForWhole},
		{decimal(1e308), "*", whole(10), "the result is too big"},
		{whole(-8), "^", decimal(0.5), "the result isn't a real number"},
	}

	for _, test := range tests {
		_, problem := arithmetic(test.operator, test.a, test.b)
		if problem != test.want {
			t.Errorf("%s %s %s: got problem %q, want %q", Show(test.a), test.operator, Show(test.b), problem, test.want)
		}
	}
}

func TestEqual(t *testing.T) {
	tests := []struct {
		a, b Value
		want bool
	}{
		{whole(1), whole(1), true},
		{whole(1), decimal(1.0), true},
		{whole(1), whole(2), false},
		{whole(1), String{Text: "1"}, false},
		{String{Text: "a"}, String{Text: "a"}, true},
		{Boolean{Value: true}, Boolean{Value: true}, true},
		{Null{}, Null{}, true},
		{Null{}, Boolean{Value: false}, false},
	}
	for _, test := range tests {
		if got := equal(test.a, test.b); got != test.want {
			t.Errorf("%s == %s: got %v, want %v", ShowQuoted(test.a), ShowQuoted(test.b), got, test.want)
		}
	}
}
