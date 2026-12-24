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
	File   string  // the module it's defined in ("" for the file being run)
	Params []Param // made from Define.Parameters, for matchArguments
}

func (Number) TypeName() string    { return "number" }
func (String) TypeName() string    { return "string" }
func (Boolean) TypeName() string   { return "boolean" }
func (Null) TypeName() string      { return "null" }
func (*Builtin) TypeName() string  { return "function" }
func (*Function) TypeName() string { return "function" }
func (*List) TypeName() string     { return "list" }
func (*Dict) TypeName() string     { return "dictionary" }

// Show turns a value into the text cmd_print shows (design.md §4). Strings
// inside lists and dictionaries get quotes: [1, "two"].
func Show(value Value) string {
	return show(value, false, nil)
}

// ShowQuoted is Show, but with quotes around strings, so "5" and 5 look
// different. Used where a value is shown as code, like in --trace.
func ShowQuoted(value Value) string {
	return show(value, true, nil)
}

// show does the work of Show. open holds the lists and dictionaries being
// shown right now: a list that contains itself is shown as [...] instead of
// going round forever.
func show(value Value, quoted bool, open map[Value]bool) string {
	switch v := value.(type) {
	case Number:
		if v.IsDecimal {
			return showDecimal(v.Float)
		}
		return strconv.FormatInt(v.Int, 10)
	case String:
		if quoted {
			return strconv.Quote(v.Text)
		}
		return v.Text
	case Boolean:
		return strconv.FormatBool(v.Value)
	case Null:
		return "null"
	case *Builtin:
		return "<function " + v.Name + ">"
	case *Function:
		return "<function " + v.Name + ">"
	case *List:
		return showItems(v, v.Items, open)
	case *Stack:
		return "stack " + showItems(v, v.Items, open) // the top is shown last
	case *Queue:
		return "queue " + showItems(v, v.Items, open) // the next one is shown first
	case *DataGroup:
		return "<data group " + v.Name + ">"
	case *Module:
		return "<module " + v.Name + ">"
	case *Image:
		return fmt.Sprintf("<image %d by %d>", v.width(), v.height())
	case *Data:
		if open[v] {
			return v.Group.Name + " { ... }"
		}
		if open == nil {
			open = map[Value]bool{}
		}
		open[v] = true
		defer delete(open, v)
		if len(v.Values) == 0 {
			return v.Group.Name + " { }"
		}
		var fields []string
		for i, field := range v.Group.Fields {
			fields = append(fields, field.Name+": "+show(v.Values[i], true, open))
		}
		return v.Group.Name + " { " + strings.Join(fields, ", ") + " }"
	case *Dict:
		if open[v] {
			return "{...}"
		}
		if open == nil {
			open = map[Value]bool{}
		}
		open[v] = true
		defer delete(open, v)
		var entries []string
		for i, key := range v.keys {
			entries = append(entries, show(key, true, open)+": "+show(v.values[i], true, open))
		}
		return "{" + strings.Join(entries, ", ") + "}"
	}
	panic(fmt.Sprintf("Show doesn't know the value type %T", value))
}

// aType names a value's type with "a" or "an" in front, for error messages:
// "a number", "an ...". null is just "null".
func aType(value Value) string {
	name := value.TypeName()
	switch {
	case name == "null":
		return name
	case strings.ContainsRune("aeiouAEIOU", rune(name[0])): // "an Enemy" too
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

// List is a list of values. It's shared, not copied: after `b = a`, both
// names are the same list, so `list_add b, 1` changes a too (design.md §4).
// That's why it's used as a pointer, *List.
type List struct {
	Items []Value
}

// Dict is a dictionary: keys with values. It keeps the order the keys were
// added in, so printing it and going through it always give the same order.
// Shared like List.
type Dict struct {
	keys   []Value
	values []Value
	index  map[dictKey]int // where each key is in keys/values
}

// dictKey is a key made comparable for a Go map: "s:Ana", "n:1", "b:true".
// 1 and 1.0 give the same key, because they're the same number.
type dictKey string

func NewDict() *Dict {
	return &Dict{index: map[dictKey]int{}}
}

// keyOf gives the map key for a value, or false if the value can't be a key.
// Keys are text, numbers or true/false; a list can't be a key (it can change).
func keyOf(value Value) (dictKey, bool) {
	switch v := value.(type) {
	case String:
		return dictKey("s:" + v.Text), true
	case Boolean:
		return dictKey("b:" + strconv.FormatBool(v.Value)), true
	case Number:
		if whole, isWhole := wholeNumber(v); isWhole {
			return dictKey("n:" + strconv.FormatInt(whole, 10)), true
		}
		return dictKey("n:" + strconv.FormatFloat(v.Float, 'g', -1, 64)), true
	}
	return "", false
}

// Get returns the value for a key (the key must be one keyOf accepts).
func (d *Dict) Get(key Value) (Value, bool) {
	k, _ := keyOf(key)
	if i, found := d.index[k]; found {
		return d.values[i], true
	}
	return nil, false
}

// Set adds a key, or changes the value of a key that's already there.
func (d *Dict) Set(key, value Value) {
	k, _ := keyOf(key)
	if i, found := d.index[k]; found {
		d.values[i] = value
		return
	}
	d.index[k] = len(d.keys)
	d.keys = append(d.keys, key)
	d.values = append(d.values, value)
}

// Remove takes a key out, and returns its value (false if it wasn't there).
func (d *Dict) Remove(key Value) (Value, bool) {
	k, _ := keyOf(key)
	i, found := d.index[k]
	if !found {
		return nil, false
	}
	value := d.values[i]
	d.keys = append(d.keys[:i], d.keys[i+1:]...)
	d.values = append(d.values[:i], d.values[i+1:]...)
	// Everything after the removed key moved one place forward.
	delete(d.index, k)
	for j := i; j < len(d.keys); j++ {
		kj, _ := keyOf(d.keys[j])
		d.index[kj] = j
	}
	return value, true
}

func (d *Dict) Size() int { return len(d.keys) }

// Keys and Values return copies, so changing the dictionary while going
// through them is safe.
func (d *Dict) Keys() []Value   { return append([]Value(nil), d.keys...) }
func (d *Dict) Values() []Value { return append([]Value(nil), d.values...) }

// DataGroup is what `data_group Player { ... }` makes: the template that
// `make Player with ...` follows. Its fields work like a function's
// parameters (names, aka names, defaults), so make reuses matchArguments.
type DataGroup struct {
	Name   string
	Fields []Param
	Define *ast.DataGroupStatement
	Env    *Environment // where the defaults are worked out
}

// Data is one value made with make: a Player. Values holds one value per
// field of the group, in the group's order. Shared like List.
type Data struct {
	Group  *DataGroup
	Values []Value
}

func (*DataGroup) TypeName() string { return "data group" }

// TypeName is the group's own name, so errors say "got a Player".
func (d *Data) TypeName() string { return d.Group.Name }

// isFunction says whether a value can be called.
func isFunction(value Value) bool {
	switch value.(type) {
	case *Builtin, *Function:
		return true
	}
	return false
}

// Stack is a pile: the last item put on is the first taken off, like plates.
// Items[len-1] is the top. Queue is a line: the first to join is the first
// out, like at a shop. Items[0] is next. Both are shared like List.
type Stack struct {
	Items []Value
}

type Queue struct {
	Items []Value
}

func (*Stack) TypeName() string { return "stack" }
func (*Queue) TypeName() string { return "queue" }

// showItems shows the items of a list, stack or queue as [1, "two"]. owner
// is the list (or stack, or queue) itself: if it's already being shown
// further out, it contains itself, and is shown as [...].
func showItems(owner Value, items []Value, open map[Value]bool) string {
	if open[owner] {
		return "[...]"
	}
	if open == nil {
		open = map[Value]bool{}
	}
	open[owner] = true
	defer delete(open, owner)
	var parts []string
	for _, item := range items {
		parts = append(parts, show(item, true, open))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// builtinGroup makes a data group for values that builtins give back, like
// the Problem of a handle block or the Size from cmd_size. ezlang code can
// read their fields, but can't make them with make.
func builtinGroup(name string, fields ...string) *DataGroup {
	group := &DataGroup{Name: name}
	for _, field := range fields {
		group.Fields = append(group.Fields, Param{Name: field})
	}
	return group
}

// Module is a file brought in with `use` (design.md §7). Env holds what's at
// its top level: its functions, data groups and variables.
type Module struct {
	Name string
	Path string // as the error messages show it: tools/my_tools.ez
	Env  *Environment
}

func (*Module) TypeName() string { return "module" }
