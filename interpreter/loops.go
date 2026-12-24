package interpreter

import (
	"fmt"
	"math"

	"ezlang/ast"
	"ezlang/report"
)

// This file runs the repeat loops (design.md §6).

// runRounds is what all loops share. Before each round it calls nextRound,
// which says whether there is another round (and sets the loop's variable
// for it). It runs the body, and handles `stop`, `skip` and `round`.
func (in *Interpreter) runRounds(body *ast.Block, nextRound func(round int64) (bool, *report.Error)) (flow, *report.Error) {
	// `round` is the innermost loop's round number. When the loop ends, it
	// goes back to what it was before (an outer loop's round, or a variable
	// of the user's that happens to be called round).
	variables := in.variables
	saved, hadRound := variables.GetLocal("round")
	in.loopDepth++
	defer func() {
		in.loopDepth--
		if hadRound {
			variables.SetLocal("round", saved)
		} else {
			variables.Delete("round")
		}
	}()

	for round := int64(0); ; round++ {
		variables.SetLocal("round", Number{Int: round})
		more, err := nextRound(round)
		if err != nil {
			return flowNormal, err
		}
		if !more {
			return flowNormal, nil
		}

		jump, err := in.executeAll(body.Statements)
		if err != nil {
			return flowNormal, err
		}
		switch jump {
		case flowStop:
			return flowNormal, nil
		case flowOutput:
			return jump, nil // `output` inside a loop ends the whole function
		}
		// flowSkip needs nothing: the round is over, the next one starts.
	}
}

func (in *Interpreter) repeatTimes(s *ast.RepeatTimes) (flow, *report.Error) {
	value, err := in.eval(s.Count)
	if err != nil {
		return flowNormal, err
	}
	count, isWhole := wholeNumber(value)
	switch {
	case !isWhole:
		return flowNormal, errorAt(s.Count, "repeat ... times needs a whole number, but got "+describeValue(value), "")
	case count < 0:
		return flowNormal, errorAt(s.Count, fmt.Sprintf("can't repeat a negative number of times (%d)", count), "")
	}
	return in.runRounds(s.Body, func(round int64) (bool, *report.Error) {
		return round < count, nil
	})
}

func (in *Interpreter) repeatWhile(s *ast.RepeatWhile) (flow, *report.Error) {
	keyword := "repeat while"
	if s.Until {
		keyword = "repeat until"
	}
	return in.runRounds(s.Body, func(int64) (bool, *report.Error) {
		isTrue, err := in.evalCondition(keyword, s.Condition)
		if s.Until {
			return !isTrue, err // until: go on as long as it's false
		}
		return isTrue, err
	})
}

// repeatCount is `repeat for i from 1 to 10 by 2`. The end is included. From,
// to and by are worked out once, before the first round. If the start is
// already past the end, the loop runs zero times (so `from 0 to size - 1`
// just works for an empty list).
func (in *Interpreter) repeatCount(s *ast.RepeatCount) (flow, *report.Error) {
	from, err := in.evalNumber(s.From, "from")
	if err != nil {
		return flowNormal, err
	}
	to, err := in.evalNumber(s.To, "to")
	if err != nil {
		return flowNormal, err
	}
	by := Number{Int: 1}
	if s.By != nil {
		if by, err = in.evalNumber(s.By, "by"); err != nil {
			return flowNormal, err
		}
		if by.asFloat() <= 0 {
			hint := ""
			if by.asFloat() < 0 && !s.Down {
				hint = "to count down, write: from 10 down to 1"
			}
			return flowNormal, errorAt(s.By, "by needs a number bigger than 0, but got "+Show(by), hint)
		}
	}

	if !from.IsDecimal && !to.IsDecimal && !by.IsDecimal {
		// Whole numbers: exact. If a step would go past the biggest whole
		// number, we are past `to` anyway, so the loop is over.
		return in.runRounds(s.Body, func(round int64) (bool, *report.Error) {
			distance, overflow := multiply(round, by.Int)
			operator := "+"
			if s.Down {
				operator = "-"
			}
			value, _, problem := wholeArithmetic(operator, from.Int, distance)
			if overflow || problem != "" {
				return false, nil
			}
			if (!s.Down && value > to.Int) || (s.Down && value < to.Int) {
				return false, nil
			}
			return true, in.setVariable(s.Variable, Number{Int: value})
		})
	}

	// Decimals: each value is worked out from the start (not by adding `by`
	// again and again), so rounding errors don't pile up. A tiny tolerance
	// keeps the end included: 0 + 10 * 0.1 is 1.0000000000000002, not 1.
	start, end, step := from.asFloat(), to.asFloat(), by.asFloat()
	tolerance := step * 1e-9
	return in.runRounds(s.Body, func(round int64) (bool, *report.Error) {
		distance := float64(round) * step
		var value float64
		if s.Down {
			value = start - distance
			if value < end-tolerance {
				return false, nil
			}
		} else {
			value = start + distance
			if value > end+tolerance {
				return false, nil
			}
		}
		return true, in.setVariable(s.Variable, Number{IsDecimal: true, Float: value})
	})
}

// repeatEach is `repeat for each x in things`: the items of a list, the keys
// of a dictionary (or its keys and values, with two names), or the letters
// of a string. It goes through the things as they were when the loop
// started, so adding items inside the loop can't make it go on forever.
func (in *Interpreter) repeatEach(s *ast.RepeatEach) (flow, *report.Error) {
	collection, err := in.eval(s.Collection)
	if err != nil {
		return flowNormal, err
	}

	var items, values []Value // values is only for a dictionary with two names
	switch c := collection.(type) {
	case *List:
		items = append([]Value(nil), c.Items...)
	case *Dict:
		items, values = c.Keys(), c.Values()
	case String:
		for _, letter := range c.Text { // letters, not bytes: "héllo" has 5
			items = append(items, String{Text: string(letter)})
		}
	default:
		return flowNormal, errorAt(s.Collection,
			"repeat for each needs a list, a dictionary or a string, but got "+aType(collection), "")
	}

	_, isDict := collection.(*Dict)
	if s.Key != nil && !isDict {
		return flowNormal, errorAt(s.Key, "two names (like key, value) only work with dictionaries",
			fmt.Sprintf("use one name: repeat for each %s in ... (round gives the position)", s.Item.Name))
	}

	return in.runRounds(s.Body, func(round int64) (bool, *report.Error) {
		if round >= int64(len(items)) {
			return false, nil
		}
		if s.Key == nil {
			return true, in.setVariable(s.Item, items[round])
		}
		if err := in.setVariable(s.Key, items[round]); err != nil {
			return false, err
		}
		return true, in.setVariable(s.Item, values[round])
	})
}

// evalNumber works out an expression that must give a number, like the
// `from` of a loop.
func (in *Interpreter) evalNumber(expression ast.Expression, what string) (Number, *report.Error) {
	value, err := in.eval(expression)
	if err != nil {
		return Number{}, err
	}
	number, isNumber := value.(Number)
	if !isNumber {
		return Number{}, errorAt(expression, fmt.Sprintf("%s needs a number, but got %s", what, aType(value)), "")
	}
	return number, nil
}

// wholeNumber gives the value as an int64 if it's a whole number: 3, or a
// decimal like 3.0 (which 1.5 * 2 gives).
func wholeNumber(value Value) (int64, bool) {
	number, isNumber := value.(Number)
	switch {
	case !isNumber:
		return 0, false
	case !number.IsDecimal:
		return number.Int, true
	case number.Float == math.Trunc(number.Float) && math.Abs(number.Float) < 1e18:
		return int64(number.Float), true
	}
	return 0, false
}

// describeValue is for messages: numbers are shown ("2.5"), anything else
// is named by its type ("a string").
func describeValue(value Value) string {
	if number, isNumber := value.(Number); isNumber {
		return Show(number)
	}
	return aType(value)
}
