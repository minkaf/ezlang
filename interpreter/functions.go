package interpreter

import (
	"errors"
	"fmt"
	"strings"

	"ezlang/ast"
	"ezlang/report"
)

// This file has calls (to builtins and to functions made with define) and define itself.

// maxCallDepth is how deep calls can go before we assume a function calls
// itself forever (design.md §7). Without it, Go would run out of stack and
// crash with a long, scary trace.
const maxCallDepth = 10_000

// define makes the function for a `define` and stores it under its name.
func (in *Interpreter) define(s *ast.DefineStatement) *report.Error {
	// The function is stored under its name and every @alias (design.md §7).
	names := append([]*ast.Identifier{s.Name}, s.Aliases...)
	for _, name := range names {
		if _, isBuiltin := in.builtins[name.Name]; isBuiltin {
			return errorAt(name, fmt.Sprintf("'%s' is a builtin function, so it can't be defined again", name.Name),
				"pick another name")
		}
	}

	function := &Function{Name: s.Name.Name, Define: s, Env: in.variables, Params: paramsOf(s.Parameters), File: in.currentFile}
	for _, name := range names {
		in.variables.SetLocal(name.Name, function)
	}
	return nil
}

func (in *Interpreter) call(call *ast.CallExpression) (Value, *report.Error) {
	value, err := in.eval(call.Function)
	if err != nil {
		return nil, err
	}
	if !isFunction(value) {
		return nil, errorAt(call.Function,
			fmt.Sprintf("%s is %s, not a function, so it can't be called", call.Function, aType(value)), "")
	}
	if canFail(value) && !call.Attempted {
		return nil, needsAttempt(call, value)
	}

	var positional []Value
	for _, argument := range call.Arguments {
		value, err := in.eval(argument)
		if err != nil {
			return nil, err
		}
		positional = append(positional, value)
	}
	var named []namedValue
	for _, argument := range call.Named {
		value, err := in.eval(argument.Value)
		if err != nil {
			return nil, err
		}
		named = append(named, namedValue{name: argument.Name, value: value})
	}

	name := functionName(value)
	matched, problem := matchArguments(name, parametersOf(value), positional, named, "parameter")
	if problem != nil {
		var where ast.Node = call
		if problem.where != nil {
			where = problem.where
		}
		return nil, errorAt(where, problem.message, problem.hint)
	}

	if function, isUserFunction := value.(*Function); isUserFunction {
		return in.callFunction(function, matched, call)
	}
	builtin := value.(*Builtin)
	savedCall := in.builtinCall
	in.builtinCall = call
	result, failure := builtin.Run(in, matched)
	in.builtinCall = savedCall
	if failure != nil {
		return nil, builtinFailure(call, builtin, failure)
	}
	if result == nil {
		return Null{}, nil
	}
	return result, nil
}

// callFunction runs a function made with define. matched has one value per
// parameter (from matchArguments), nil where the default must be worked out.
func (in *Interpreter) callFunction(function *Function, matched []Value, call *ast.CallExpression) (Value, *report.Error) {
	if in.callDepth >= maxCallDepth {
		var where ast.Node = function.Define
		if call != nil {
			where = call
		}
		return nil, errorAt(where, fmt.Sprintf("'%s' called itself too many times (%d calls deep)", function.Name, maxCallDepth),
			"is a stopping condition missing? A function that calls itself needs an if that stops it")
	}

	// The call's own variables live in a new environment, inside the one the
	// function was defined in (not the one it's called from).
	env := NewInnerEnvironment(function.Env)
	savedVariables, savedLoopDepth, savedFunction, savedFile := in.variables, in.loopDepth, in.currentFunction, in.currentFile
	in.variables, in.loopDepth, in.currentFunction, in.currentFile = env, 0, function.Name, function.File
	in.callDepth++
	defer func() {
		in.variables, in.loopDepth, in.currentFunction, in.currentFile = savedVariables, savedLoopDepth, savedFunction, savedFile
		in.callDepth--
	}()

	for i, p := range function.Define.Parameters {
		value := matched[i]
		if value == nil {
			// Not given: work out the default now. It runs inside the call,
			// so it can use the parameters before it: define f(a, b = a * 2).
			var err *report.Error
			if value, err = in.eval(p.Default); err != nil {
				return nil, in.inside(err, function, call)
			}
		}
		// Every name of the parameter works inside the function: name and
		// person_name in `define greet(name aka person_name)`.
		env.SetLocal(p.Name.Name, value)
		for _, alias := range p.Aliases {
			env.SetLocal(alias.Name, value)
		}
	}
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace] calling %s(%s)\n", function.Name, showArguments(env, function))
	}

	var result Value = Null{} // a function that never outputs gives null
	if function.Define.Arrow != nil {
		value, err := in.eval(function.Define.Arrow)
		if err != nil {
			return nil, in.inside(err, function, call)
		}
		result = value
	} else {
		jump, err := in.executeBody(function.Define.Body.Statements)
		if err != nil {
			return nil, in.inside(err, function, call)
		}
		if jump == flowOutput {
			result = in.outputValue
			in.outputValue = nil
		}
	}

	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace] %s gives %s\n", function.Name, ShowQuoted(result))
	}
	return result, nil
}

// inside adds a note to an error that happened inside a function, saying
// which call it was in. A function calling itself from the same line gives
// the same note again and again, so a repeat of the last note is skipped,
// and only the first few notes are kept.
func (in *Interpreter) inside(err *report.Error, function *Function, call *ast.CallExpression) *report.Error {
	err.InFile(function.File) // it happened in the function's file (if nothing said otherwise)
	const maxNotes = 3
	note := "this happened inside " + function.Name
	if call != nil { // nil when a builtin calls it with no call of its own around (a web_serve handler in tests)
		note += fmt.Sprintf(", called on line %d", call.Start.Line)
	}
	switch {
	case len(err.Notes) > 0 && err.Notes[len(err.Notes)-1] == note:
		// the same as the last one
	case len(err.Notes) < maxNotes:
		err.Notes = append(err.Notes, note)
	case len(err.Notes) == maxNotes:
		err.Notes = append(err.Notes, "(and more calls before that)")
	}
	return err
}

// showArguments is the parameters and their values for --trace: name = "Ana", times = 1.
func showArguments(env *Environment, function *Function) string {
	var parts []string
	for _, p := range function.Define.Parameters {
		value, _ := env.GetLocal(p.Name.Name)
		parts = append(parts, p.Name.Name+" = "+ShowQuoted(value))
	}
	return strings.Join(parts, ", ")
}

// parametersOf gives the parameters of a builtin or of a function made with define.
func parametersOf(function Value) []Param {
	switch f := function.(type) {
	case *Builtin:
		return f.Params
	case *Function:
		return f.Params
	}
	return nil
}

// functionName is the main name of a builtin or of a function made with
// define, for error messages (never an alias: design.md §7).
func functionName(function Value) string {
	switch f := function.(type) {
	case *Builtin:
		return f.Name
	case *Function:
		return f.Name
	}
	return ""
}

// paramsOf turns the parameters written in code (of a define, a (p) ->
// function, or the fields of a data_group) into Params for matchArguments.
func paramsOf(parameters []*ast.Parameter) []Param {
	var params []Param
	for _, p := range parameters {
		param := Param{Name: p.Name.Name, defaultCode: p.Default}
		for _, alias := range p.Aliases {
			param.Aliases = append(param.Aliases, alias.Name)
		}
		params = append(params, param)
	}
	return params
}

// callValue calls a function from inside a builtin, like list_keep calling
// the function given as `where`. Errors come back as *report.Error (inside
// the error interface), so they keep their position in the code.
func (in *Interpreter) callValue(function Value, args []Value) (Value, error) {
	if canFail(function) {
		// Nothing here could attempt it (design.md §12 rule 1).
		return nil, fmt.Errorf("%s can fail, so it can't be called from here; give a function that handles it, like (x) -> attempt %s(x) else value",
			functionName(function), functionName(function))
	}
	matched, problem := matchArguments(functionName(function), parametersOf(function), args, nil, "parameter")
	if problem != nil {
		return nil, errors.New(problem.message)
	}
	switch f := function.(type) {
	case *Function:
		result, err := in.callFunction(f, matched, in.builtinCall)
		if err != nil {
			return nil, err
		}
		return result, nil
	case *Builtin:
		return f.Run(in, matched)
	}
	panic(fmt.Sprintf("callValue was given %T, which isn't a function", function))
}
