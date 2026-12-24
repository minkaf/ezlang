package interpreter

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"ezlang/ast"
)

// Value is anything a program can work with: a number, some text, a function...
type Value interface {
	// TypeName is the name people see in error messages: "number", "string".
	TypeName() string
}

// Number is one type for the user, but whole numbers and decimals are kept
// apart underneath so whole numbers stay exact (design.md §3).
type Number struct {
	IsDecimal bool
	Int       int64   // used when IsDecimal is false
	Float     float64 // used when IsDecimal is true
}

type String struct {
	Text string
}

// Boolean is true or false. Comparisons give one; the true/false keywords
// come in slice 3.
type Boolean struct {
	Value bool
}

// Null means "no value".
type Null struct{}

// Function is a function made with define. Env is the environment it was
// defined in: it keeps those variables reachable, so the function can use
// them whenever it runs later (a closure).
type Function struct {
	Name   string
	Define *ast.DefineStatement
	Env    *Environment
	Params []Param // made from Define.Parameters, for matchArguments
}

func (Number) TypeName() string    { return "number" }
func (String) TypeName() string    { return "string" }
func (Boolean) TypeName() string   { return "boolean" }
func (Null) TypeName() string      { return "null" }
func (*Builtin) TypeName() string  { return "function" }
func (*Function) TypeName() string { return "function" }

// Show turns a value into the text cmd_print shows (design.md §4).
func Show(value Value) string {
	switch v := value.(type) {
	case Number:
		if v.IsDecimal {
			return showDecimal(v.Float)
		}
		return strconv.FormatInt(v.Int, 10)
	case String:
		return v.Text
	case Boolean:
		return strconv.FormatBool(v.Value)
	case Null:
		return "null"
	case *Builtin:
		return "<function " + v.Name + ">"
	case *Function:
		return "<function " + v.Name + ">"
	}
	panic(fmt.Sprintf("Show doesn't know the value type %T", value))
}

// ShowQuoted is Show, but with quotes around strings, so "5" and 5 look
// different. Used where a value is shown as code: --trace, and later strings
// inside lists.
func ShowQuoted(value Value) string {
	if s, isString := value.(String); isString {
		return strconv.Quote(s.Text)
	}
	return Show(value)
}

// aType names a value's type with "a" or "an" in front, for error messages:
// "a number", "an ...". null is just "null".
func aType(value Value) string {
	name := value.TypeName()
	switch {
	case name == "null":
		return name
	case strings.ContainsRune("aeiou", rune(name[0])):
		return "an " + name
	}
	return "a " + name
}

// showDecimal rounds to 15 significant digits, so 0.1 + 0.2 shows as 0.3
// instead of 0.30000000000000004 (design.md §4). A decimal holds about 16
// digits, and the last ones are mostly rounding noise. == still compares the
// exact value.
func showDecimal(f float64) string {
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64)
	if rounded == 0 {
		return "0" // not "-0"
	}
	if size := math.Abs(rounded); size >= 1e21 || size < 1e-6 {
		return strconv.FormatFloat(rounded, 'g', -1, 64) // 1e+21, not 22 digits
	}
	// 'f' with -1 gives the shortest form: 3.5, and 3 (not 3.0).
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}
