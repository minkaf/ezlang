package interpreter

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ezlang/ast"
	"ezlang/report"
)

// This file has everything about operators: - in front, + - * / // % ^,
// and the comparisons. The rules are in design.md §3 and §4.

func (in *Interpreter) evalPrefix(e *ast.PrefixExpression) (Value, *report.Error) {
	right, err := in.eval(e.Right)
	if err != nil {
		return nil, err
	}

	if e.Operator == "not" {
		boolean, isBoolean := right.(Boolean)
		if !isBoolean {
			return nil, errorAt(e, fmt.Sprintf("not needs true or false, but got %s", aType(right)), "")
		}
		return Boolean{Value: !boolean.Value}, nil
	}

	number, isNumber := right.(Number)
	if !isNumber {
		return nil, errorAt(e, fmt.Sprintf("- in front needs a number, but got %s", aType(right)), "")
	}
	if number.IsDecimal {
		return Number{IsDecimal: true, Float: -number.Float}, nil
	}
	if number.Int == math.MinInt64 { // the one whole number whose opposite doesn't fit
		return nil, errorAt(e, tooBigForWhole, "")
	}
	return Number{Int: -number.Int}, nil
}

func (in *Interpreter) evalInfix(e *ast.InfixExpression) (Value, *report.Error) {
	if e.Operator == "and" || e.Operator == "or" {
		return in.evalLogic(e) // these may not need the right side at all
	}

	left, err := in.eval(e.Left)
	if err != nil {
		return nil, err
	}
	right, err := in.eval(e.Right)
	if err != nil {
		return nil, err
	}

	switch e.Operator {
	case "==":
		return Boolean{Value: equal(left, right)}, nil
	case "!=":
		return Boolean{Value: !equal(left, right)}, nil
	case "<", ">", "<=", ">=":
		return compare(e, left, right)
	}

	if e.Operator == "+" {
		leftText, leftIsText := left.(String)
		rightText, rightIsText := right.(String)
		if leftIsText && rightIsText {
			return String{Text: leftText.Text + rightText.Text}, nil
		}
		// Two lists join into a new list; neither is changed.
		leftList, leftIsList := left.(*List)
		rightList, rightIsList := right.(*List)
		if leftIsList && rightIsList {
			joined := append(append([]Value(nil), leftList.Items...), rightList.Items...)
			return &List{Items: joined}, nil
		}
	}

	a, leftIsNumber := left.(Number)
	b, rightIsNumber := right.(Number)
	if !leftIsNumber || !rightIsNumber {
		return nil, operatorTypeError(e, left, right)
	}

	switch e.Operator {
	case "/", "//", "%":
		if (b.IsDecimal && b.Float == 0) || (!b.IsDecimal && b.Int == 0) {
			return nil, errorAt(e.Right, "can't divide by zero", "")
		}
	}

	result, problem := arithmetic(e.Operator, a, b)
	if problem != "" {
		return nil, errorAt(e, problem, "")
	}
	return result, nil
}

// operatorTypeError explains an operator used on the wrong kinds of values,
// like "age " + 5, with a hint for the common cases.
func operatorTypeError(e *ast.InfixExpression, left, right Value) *report.Error {
	needs := "two numbers"
	if e.Operator == "+" {
		needs = "two numbers or two strings"
	}
	message := fmt.Sprintf("%s needs %s, but got %s and %s", e.Operator, needs, aType(left), aType(right))

	hint := ""
	_, leftIsText := left.(String)
	_, rightIsText := right.(String)
	_, leftIsList := left.(*List)
	leftIsFunction := isFunction(left)
	switch {
	case e.Operator == "+" && leftIsList:
		hint = fmt.Sprintf("to add an item to the list, use list_add %s, %s (or + two lists)", e.Left, e.Right)
	case e.Operator == "+" && leftIsText:
		// "age " + 5: put the 5 into the text instead.
		if text, isLiteral := e.Left.(*ast.StringLiteral); isLiteral {
			hint = fmt.Sprintf(`to put it into the text, write "%s${%s}"`, escapeText(text.Value), e.Right)
		} else {
			hint = fmt.Sprintf(`to join them as text, write "${%s}${%s}"`, e.Left, e.Right)
		}
	case e.Operator == "+" && rightIsText:
		// 5 + " apples": put the 5 into the text instead.
		if text, isLiteral := e.Right.(*ast.StringLiteral); isLiteral {
			hint = fmt.Sprintf(`to put it into the text, write "${%s}%s"`, e.Left, escapeText(text.Value))
		} else {
			hint = fmt.Sprintf(`to join them as text, write "${%s}${%s}"`, e.Left, e.Right)
		}
	case e.Operator == "-" && leftIsFunction:
		// `y = math_abs -5` reads as "math_abs minus 5" (design.md §7).
		if name, isName := e.Left.(*ast.Identifier); isName {
			hint = fmt.Sprintf("to give %s a negative number, use parens: %s(-%s)", name.Name, name.Name, e.Right)
		}
	}
	return errorAt(e, message, hint)
}

// escapeText writes text the way it would appear between quotes in code.
func escapeText(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}

const tooBigForWhole = "the result is too big (whole numbers go up to 9223372036854775807)"

// arithmetic does + - * / // % ^ on two numbers. It returns a problem message
// instead of the result when the answer can't be given (too big, not a real
// number). Dividing by zero is checked before, so it never gets here.
func arithmetic(operator string, a, b Number) (Number, string) {
	if !a.IsDecimal && !b.IsDecimal {
		result, handled, problem := wholeArithmetic(operator, a.Int, b.Int)
		if problem != "" {
			return Number{}, problem
		}
		if handled {
			return Number{Int: result}, ""
		}
		// Not a whole-number answer (7 / 2, 2 ^ -1): do it with decimals.
	}

	x, y := a.asFloat(), b.asFloat()
	var result float64
	switch operator {
	case "+":
		result = x + y
	case "-":
		result = x - y
	case "*":
		result = x * y
	case "/":
		result = x / y
	case "//":
		result = math.Floor(x / y)
	case "%":
		result = math.Mod(x, y)
		if result != 0 && (result < 0) != (y < 0) { // take the sign of the right side, like whole numbers
			result += y
		}
	case "^":
		result = math.Pow(x, y)
	default:
		panic("arithmetic doesn't know the operator " + operator)
	}

	if math.IsInf(result, 0) {
		return Number{}, "the result is too big"
	}
	if math.IsNaN(result) {
		return Number{}, "the result isn't a real number"
	}
	return Number{IsDecimal: true, Float: result}, ""
}

// wholeArithmetic does the maths on two whole numbers, exactly. handled is
// false when the answer isn't a whole number; the caller then uses decimals.
// problem is set when the answer is too big to fit.
func wholeArithmetic(operator string, x, y int64) (result int64, handled bool, problem string) {
	overflow := false
	switch operator {
	case "+":
		result = x + y
		overflow = (y > 0 && result < x) || (y < 0 && result > x)
	case "-":
		result = x - y
		overflow = (y > 0 && result > x) || (y < 0 && result < x)
	case "*":
		result, overflow = multiply(x, y)
	case "/":
		if x%y != 0 {
			return 0, false, ""
		}
		result = x / y
		overflow = x == math.MinInt64 && y == -1
	case "//":
		result = x / y
		overflow = x == math.MinInt64 && y == -1
		// Go rounds toward zero (-7 / 2 is -3). We round down (-4).
		if x%y != 0 && (x < 0) != (y < 0) {
			result--
		}
	case "%":
		result = x % y
		// Go gives the remainder the sign of the left side (-1 % 3 is -1).
		// We give it the sign of the right side (2), so wrap-around works.
		if result != 0 && (result < 0) != (y < 0) {
			result += y
		}
	case "^":
		if y < 0 {
			return 0, false, "" // 2 ^ -1 is 0.5
		}
		result, overflow = power(x, y)
	default:
		panic("wholeArithmetic doesn't know the operator " + operator)
	}

	if overflow {
		return 0, false, tooBigForWhole
	}
	return result, true, ""
}

// multiply returns x * y, and whether it was too big to fit.
func multiply(x, y int64) (int64, bool) {
	if x == 0 || y == 0 {
		return 0, false
	}
	result := x * y
	// If it overflowed, dividing back doesn't give x. MinInt64 * -1 is the one
	// case that slips through that check, so it's tested on its own.
	overflow := result/y != x || (x == -1 && y == math.MinInt64) || (y == -1 && x == math.MinInt64)
	return result, overflow
}

// power returns x ^ y for y >= 0, and whether it was too big to fit. It
// squares instead of multiplying y times, so 2 ^ 62 takes 6 steps, not 62.
func power(x, y int64) (int64, bool) {
	result := int64(1)
	for y > 0 {
		var overflow bool
		if y%2 == 1 {
			if result, overflow = multiply(result, x); overflow {
				return 0, true
			}
		}
		y /= 2
		if y > 0 {
			if x, overflow = multiply(x, x); overflow {
				return 0, true
			}
		}
	}
	return result, false
}

func (n Number) asFloat() float64 {
	if n.IsDecimal {
		return n.Float
	}
	return float64(n.Int)
}

// equal is ==. Values of different types are simply not equal, and lists and
// dictionaries are equal when what's inside is equal (design.md §4).
func equal(a, b Value) bool {
	return equalInside(a, b, 0)
}

// equalInside is equal, counting how deep inside lists it is. A list that
// contains itself would otherwise be compared forever.
func equalInside(a, b Value, depth int) bool {
	if depth > 1000 {
		return false
	}
	switch x := a.(type) {
	case *List:
		y, isList := b.(*List)
		if !isList || len(x.Items) != len(y.Items) {
			return false
		}
		for i := range x.Items {
			if !equalInside(x.Items[i], y.Items[i], depth+1) {
				return false
			}
		}
		return true
	case *Dict:
		y, isDict := b.(*Dict)
		if !isDict || x.Size() != y.Size() {
			return false
		}
		for i, key := range x.keys {
			other, found := y.Get(key)
			if !found || !equalInside(x.values[i], other, depth+1) {
				return false
			}
		}
		return true // the order of the keys doesn't matter
	case *Data:
		y, isData := b.(*Data)
		if !isData || x.Group != y.Group {
			return false
		}
		for i := range x.Values {
			if !equalInside(x.Values[i], y.Values[i], depth+1) {
				return false
			}
		}
		return true
	case *DataGroup:
		return x == b
	case *Module:
		return x == b
	case *Image:
		// The same size and the same pixels.
		y, isImage := b.(*Image)
		return isImage && x.pixels.Bounds() == y.pixels.Bounds() && bytes.Equal(x.pixels.Pix, y.pixels.Pix)
	case *Stack:
		y, isStack := b.(*Stack)
		return isStack && equalInside(&List{Items: x.Items}, &List{Items: y.Items}, depth+1)
	case *Queue:
		y, isQueue := b.(*Queue)
		return isQueue && equalInside(&List{Items: x.Items}, &List{Items: y.Items}, depth+1)
	case Number:
		y, isNumber := b.(Number)
		if !isNumber {
			return false
		}
		if !x.IsDecimal && !y.IsDecimal {
			return x.Int == y.Int
		}
		return x.asFloat() == y.asFloat() // 1 == 1.0
	case String:
		y, isString := b.(String)
		return isString && x.Text == y.Text
	case Boolean:
		y, isBoolean := b.(Boolean)
		return isBoolean && x.Value == y.Value
	case Null:
		_, isNull := b.(Null)
		return isNull
	case *Builtin:
		y, isBuiltin := b.(*Builtin)
		return isBuiltin && x == y
	case *Function:
		y, isFunction := b.(*Function)
		return isFunction && x == y
	}
	panic(fmt.Sprintf("equal doesn't know the value type %T", a))
}

// compare is < > <= >=, on two numbers or two strings.
func compare(e *ast.InfixExpression, left, right Value) (Value, *report.Error) {
	order := 0 // -1: left is smaller, 0: same, 1: left is bigger
	a, leftIsNumber := left.(Number)
	b, rightIsNumber := right.(Number)
	leftText, leftIsText := left.(String)
	rightText, rightIsText := right.(String)

	switch {
	case leftIsNumber && rightIsNumber && !a.IsDecimal && !b.IsDecimal:
		order = cmp.Compare(a.Int, b.Int) // exact, even for huge whole numbers
	case leftIsNumber && rightIsNumber:
		order = cmp.Compare(a.asFloat(), b.asFloat())
	case leftIsText && rightIsText:
		order = strings.Compare(leftText.Text, rightText.Text)
	default:
		return nil, errorAt(e, fmt.Sprintf("%s needs two numbers or two strings, but got %s and %s",
			e.Operator, aType(left), aType(right)), "")
	}

	var result bool
	switch e.Operator {
	case "<":
		result = order < 0
	case ">":
		result = order > 0
	case "<=":
		result = order <= 0
	case ">=":
		result = order >= 0
	}
	return Boolean{Value: result}, nil
}

// evalLogic is `and` / `or`. The right side only runs when it's needed:
// in `found or check_more()`, check_more isn't called if found is true.
// Both sides must be true or false (design.md §4).
func (in *Interpreter) evalLogic(e *ast.InfixExpression) (Value, *report.Error) {
	left, err := in.eval(e.Left)
	if err != nil {
		return nil, err
	}
	leftBoolean, isBoolean := left.(Boolean)
	if !isBoolean {
		return nil, errorAt(e.Left, fmt.Sprintf("%s needs true or false on both sides, but the left side is %s",
			e.Operator, aType(left)), "")
	}
	if e.Operator == "and" && !leftBoolean.Value {
		return Boolean{Value: false}, nil
	}
	if e.Operator == "or" && leftBoolean.Value {
		return Boolean{Value: true}, nil
	}

	right, err := in.eval(e.Right)
	if err != nil {
		return nil, err
	}
	rightBoolean, isBoolean := right.(Boolean)
	if !isBoolean {
		hint := ""
		// `x == 1 or 2` reads fine in English, but the 2 is on its own.
		if comparison, isInfix := e.Left.(*ast.InfixExpression); isInfix &&
			(comparison.Operator == "==" || comparison.Operator == "!=") {
			hint = fmt.Sprintf("each side is its own comparison: write %s %s %s %s %s %s %s",
				comparison.Left, comparison.Operator, comparison.Right, e.Operator,
				comparison.Left, comparison.Operator, e.Right)
		}
		return nil, errorAt(e.Right, fmt.Sprintf("%s needs true or false on both sides, but the right side is %s",
			e.Operator, aType(right)), hint)
	}
	return rightBoolean, nil
}
