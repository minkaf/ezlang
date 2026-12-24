package interpreter

import (
	"fmt"
	"strconv"
	"strings"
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

func (Number) TypeName() string   { return "number" }
func (String) TypeName() string   { return "string" }
func (Boolean) TypeName() string  { return "boolean" }
func (Null) TypeName() string     { return "null" }
func (*Builtin) TypeName() string { return "function" }

// Show turns a value into the text cmd_print shows (design.md §4).
func Show(value Value) string {
	switch v := value.(type) {
	case Number:
		if v.IsDecimal {
			// 'f' with -1 gives the shortest exact form: 3.5, and 3 (not 3.0).
			return strconv.FormatFloat(v.Float, 'f', -1, 64)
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
