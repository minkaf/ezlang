package interpreter

import (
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
	name := s.Name.Name
	if _, isBuiltin := in.builtins[name]; isBuiltin {
		return errorAt(s.Name, fmt.Sprintf("'%s' is a builtin function, so it can't be defined again", name),
			"pick another name")
	}
	function := &Function{Name: name, Define: s, Env: in.variables}
	for _, p := range s.Parameters {
		function.Params = append(function.Params, Param{Name: p.Name.Name, defaultCode: p.Default})
	}
	in.variables.SetLocal(name, function)
	return nil
}

func (in *Interpreter) call(call *ast.CallExpression) (Value, *report.Error) {
	value, err := in.eval(call.Function)
	if err != nil {
		return nil, err
	}
	if value.TypeName() != "function" {
		return nil, errorAt(call.Function,
			fmt.Sprintf("%s is %s, not a function, so it can't be called", call.Function, aType(value)), "")
	}

	var args []Value
	for _, argument := range call.Arguments {
		value, err := in.eval(argument)
		if err != nil {
			return nil, err
		}
		args = append(args, value)
	}

	if function, isUserFunction := value.(*Function); isUserFunction {
		return in.callFunction(function, args, call)
	}

	builtin := value.(*Builtin)
	matched, problem := matchArguments(builtin.Name, builtin.Params, args)
	if problem != nil {
		return nil, errorAt(call, problem.Error(), "")
	}
	result, problem := builtin.Run(in, matched)
	if problem != nil {
		return nil, errorAt(call, problem.Error(), "")
	}
	if result == nil {
		return Null{}, nil
	}
	return result, nil
}

// callFunction runs a function made with define.
func (in *Interpreter) callFunction(function *Function, args []Value, call *ast.CallExpression) (Value, *report.Error) {
	if in.callDepth >= maxCallDepth {
		return nil, errorAt(call, fmt.Sprintf("'%s' called itself too many times (%d calls deep)", function.Name, maxCallDepth),
			"is a stopping condition missing? A function that calls itself needs an if that stops it")
	}
	matched, problem := matchArguments(function.Name, function.Params, args)
	if problem != nil {
		return nil, errorAt(call, problem.Error(), "")
	}

	// The call's own variables live in a new environment, inside the one the
	// function was defined in (not the one it's called from).
	env := NewInnerEnvironment(function.Env)
	savedVariables, savedLoopDepth := in.variables, in.loopDepth
	in.variables, in.loopDepth = env, 0
	in.callDepth++
	defer func() {
		in.variables, in.loopDepth = savedVariables, savedLoopDepth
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
		env.SetLocal(p.Name.Name, value)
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
	const maxNotes = 3
	note := fmt.Sprintf("this happened inside %s, called on line %d", function.Name, call.Start.Line)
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
