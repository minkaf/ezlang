package interpreter

import (
	"fmt"
	"strconv"
)

// matchArguments checks the values given in a call against the parameters the
// function expects, fills in defaults, and returns exactly one value per
// parameter, in order. A parameter with a default written in ezlang code
// (defaultCode) is left nil: the caller works it out, because that needs the
// function's environment.
//
// This is the one place argument rules live, for builtins and (later) user
// functions alike. For now it only handles positional arguments; named
// arguments and aka aliases come in slice 6.
func matchArguments(functionName string, params []Param, args []Value) ([]Value, error) {
	if len(args) > len(params) {
		return nil, fmt.Errorf("%s takes %s, but was given %d",
			functionName, countOf(len(params), "value"), len(args))
	}

	matched := make([]Value, len(params))
	copy(matched, args)

	for i := len(args); i < len(params); i++ {
		if !params[i].optional() {
			return nil, fmt.Errorf("%s needs %s", functionName, params[i].explicitName())
		}
		matched[i] = params[i].Default // nil for a defaultCode one
	}
	return matched, nil
}

// countOf gives "no values", "1 value", "3 values".
func countOf(n int, thing string) string {
	switch n {
	case 0:
		return "no " + thing + "s"
	case 1:
		return "1 " + thing
	}
	return strconv.Itoa(n) + " " + thing + "s"
}
