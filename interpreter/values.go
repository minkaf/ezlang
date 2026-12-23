package interpreter

import (
	"fmt"
	"strconv"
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

// Null means "no value".
type Null struct{}

func (Number) TypeName() string   { return "number" }
func (String) TypeName() string   { return "string" }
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
	case Null:
		return "null"
	case *Builtin:
		return "<function " + v.Name + ">"
	}
	panic(fmt.Sprintf("Show doesn't know the value type %T", value))
}
