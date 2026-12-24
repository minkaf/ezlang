package interpreter

import (
	"fmt"
	"strconv"
	"strings"

	"ezlang/ast"
)

// namedValue is a `name = value` given in a call.
type namedValue struct {
	name  *ast.Identifier
	value Value
}

// argumentProblem is a mistake in the values given to a call. where is the
// part of the call to underline; nil means the whole call.
type argumentProblem struct {
	message string
	hint    string
	where   ast.Node
}

// matchArguments checks the values given in a call against the parameters the
// function expects, and returns exactly one value per parameter, in order.
// Values can be given by position, then by name (any name or `aka` alias of
// the parameter), in any order (design.md §7).
//
// Defaults are filled in. A parameter with a default written in ezlang code
// (defaultCode) is left nil: the caller works it out, because that needs the
// function's environment.
//
// This is the one place argument rules live, for builtins and functions made
// with define alike.
//
// noun is what the params are called in messages: "parameter", or "data" for
// the fields of a data group (make uses this too).
func matchArguments(functionName string, params []Param, positional []Value, named []namedValue, noun string) ([]Value, *argumentProblem) {
	if len(positional) > len(params) {
		return nil, &argumentProblem{message: fmt.Sprintf("%s takes %s, but was given %d",
			functionName, countOf(len(params), "value"), len(positional))}
	}

	matched := make([]Value, len(params))
	given := make([]bool, len(params))
	for i, value := range positional {
		matched[i], given[i] = value, true
	}

	for _, n := range named {
		i := findParam(params, n.name.Name)
		if i < 0 {
			return nil, unknownParameter(functionName, params, n.name, noun)
		}
		if given[i] {
			message := fmt.Sprintf("%s is given twice", params[i].explicitName())
			if i < len(positional) {
				message = fmt.Sprintf("%s is already given: it's the %s value", params[i].explicitName(), ordinal(i+1))
			}
			return nil, &argumentProblem{message: message, hint: "give each value only once", where: n.name}
		}
		matched[i], given[i] = n.value, true
	}

	for i, param := range params {
		if given[i] {
			continue
		}
		if !param.optional() {
			return nil, &argumentProblem{message: fmt.Sprintf("%s needs %s", functionName, param.explicitName())}
		}
		matched[i] = param.Default // nil for a defaultCode one
	}
	return matched, nil
}

// findParam returns the index of the parameter called name (or with name as
// an alias), or -1.
func findParam(params []Param, name string) int {
	for i, param := range params {
		if param.Name == name {
			return i
		}
		for _, alias := range param.Aliases {
			if alias == name {
				return i
			}
		}
	}
	return -1
}

// unknownParameter explains a named value that matches no parameter, with
// the closest real name if there is one.
func unknownParameter(functionName string, params []Param, name *ast.Identifier, noun string) *argumentProblem {
	var names, explicit []string
	for _, param := range params {
		names = append(names, param.Name)
		names = append(names, param.Aliases...)
		explicit = append(explicit, param.explicitName())
	}

	hint := fmt.Sprintf("%s takes no values", functionName)
	switch suggestion := closest(name.Name, names); {
	case suggestion != "":
		hint = fmt.Sprintf("did you mean '%s'?", suggestion)
	case len(params) > 0:
		verb := "takes" // greet takes: name, times
		if noun == "data" {
			verb = "has" // Player has: name, health
		}
		hint = fmt.Sprintf("%s %s: %s", functionName, verb, strings.Join(explicit, ", "))
	}
	return &argumentProblem{
		message: fmt.Sprintf("%s has no %s called '%s'", functionName, noun, name.Name),
		hint:    hint,
		where:   name,
	}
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

// ordinal gives "1st", "2nd", "3rd", "4th", ... "11th", "21st".
func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
		// 11th, 12th, 13th
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}
