package interpreter

import (
	"fmt"

	"ezlang/ast"
)

// Builtin is a function written in Go. This struct is also the public way to
// add functions from outside (embedding, future Go packages), so every field
// here shows up in `help`.
type Builtin struct {
	Name    string   // the main, beginner-friendly name: used in help and errors
	Aliases []string // other names that call the same function
	Params  []Param
	Doc     string // what it's for, in one or two plain sentences
	Example string // ezlang code that runs; it's run as a test
	// CanFail says the builtin can fail (design.md §12): calls to it need
	// attempt. Run reports a failure by returning failed("...").
	CanFail bool

	// Run does the work. args has exactly one value per Param, in order, with
	// defaults already filled in. Return an error with a clear message (the
	// interpreter adds the line and position).
	Run func(in *Interpreter, args []Value) (Value, error)
}

type Param struct {
	Name string // the short name: x
	// Longer, explicit names for the same parameter: pixel_x_coordinate.
	// The first one is used in error messages, because beginners read those.
	Aliases []string
	Doc     string // one line: what this parameter means
	Default Value  // nil means the caller must give it

	// For functions made with define: the default written in the code. It is
	// worked out at each call, so every call gets a fresh one.
	defaultCode ast.Expression
}

// optional says whether the caller may leave this parameter out.
func (p Param) optional() bool {
	return p.Default != nil || p.defaultCode != nil
}

// explicitName is how errors refer to a parameter: "pixel_x_coordinate (or x)".
// So the first alias should be the longer, more explicit name.
func (p Param) explicitName() string {
	if len(p.Aliases) == 0 {
		return p.Name
	}
	return p.Aliases[0] + " (or " + p.Name + ")"
}

// Register makes a builtin callable by its name and all its aliases.
func (in *Interpreter) Register(b *Builtin) {
	in.builtins[b.Name] = b
	for _, alias := range b.Aliases {
		in.builtins[alias] = b
	}
}

// The helpers below check what kind of value a builtin was given, so every
// builtin explains a wrong value the same way:
// "list_add needs a list for list, but got a number".

func wrongType(builtin, param, want string, got Value) error {
	return fmt.Errorf("%s needs %s for %s, but got %s", builtin, want, param, aType(got))
}

func asList(builtin, param string, value Value) (*List, error) {
	if list, isList := value.(*List); isList {
		return list, nil
	}
	return nil, wrongType(builtin, param, "a list", value)
}

func asDict(builtin, param string, value Value) (*Dict, error) {
	if dict, isDict := value.(*Dict); isDict {
		return dict, nil
	}
	return nil, wrongType(builtin, param, "a dictionary", value)
}

func asText(builtin, param string, value Value) (string, error) {
	if text, isText := value.(String); isText {
		return text.Text, nil
	}
	return "", wrongType(builtin, param, "text", value)
}

func asWhole(builtin, param string, value Value) (int64, error) {
	if whole, isWhole := wholeNumber(value); isWhole {
		return whole, nil
	}
	return 0, fmt.Errorf("%s needs a whole number for %s, but got %s", builtin, param, describeValue(value))
}

func asNumber(builtin, param string, value Value) (Number, error) {
	if number, isNumber := value.(Number); isNumber {
		return number, nil
	}
	return Number{}, wrongType(builtin, param, "a number", value)
}

// failure is the error a builtin returns when it fails (the world didn't
// cooperate), as opposed to a mistake in how it was called. Only builtins
// with CanFail may return one.
type failure struct {
	message string
}

func (f *failure) Error() string { return f.message }

// failed makes a failure for a builtin to return: return nil, failed("...").
func failed(format string, args ...any) error {
	return &failure{message: fmt.Sprintf(format, args...)}
}

// CanFailBuiltins lists the builtins (by every name) that can fail, so
// calls to them can be checked for attempt before the program runs.
func (in *Interpreter) CanFailBuiltins() []string {
	var names []string
	for name, b := range in.builtins {
		if b.CanFail {
			names = append(names, name)
		}
	}
	return names
}
