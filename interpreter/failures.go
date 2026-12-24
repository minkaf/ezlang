package interpreter

import (
	"errors"
	"fmt"

	"ezlang/ast"
	"ezlang/report"
)

// Failures (design.md §12). A failure travels like an error (a
// *report.Error with Failure set), up through function calls, until an
// attempt handles it. Mistakes are never caught.

// canFail says whether calling a function needs attempt.
func canFail(function Value) bool {
	switch f := function.(type) {
	case *Builtin:
		return f.CanFail
	case *Function:
		return f.Define.CanFail
	}
	return false
}

// needsAttempt is the mistake of calling a function that can fail without
// attempt (design.md §12 rule 1). It's a mistake even if it wouldn't have
// failed this time, so it's found on the first run.
func needsAttempt(call *ast.CallExpression, function Value) *report.Error {
	name := functionName(function)
	return errorAt(call, fmt.Sprintf("%s can fail, so it needs attempt", name),
		fmt.Sprintf("write: attempt %s(...) else value, or attempt %s(...) handle problem { ... }", name, name))
}

// executeFail is `fail "message"`.
func (in *Interpreter) executeFail(s *ast.FailStatement) *report.Error {
	value, err := in.eval(s.Message)
	if err != nil {
		return err
	}
	message, isText := value.(String)
	if !isText {
		return errorAt(s.Message, "fail needs text that says what went wrong, but got "+aType(value),
			`for example: fail "the file is missing"`)
	}
	return &report.Error{
		Failure:  true,
		FailedIn: in.currentFunction,
		Message:  message.Text,
		Start:    s.Start,
		End:      s.End,
	}
}

// builtinFailure turns what a builtin returned into the right kind of error.
func builtinFailure(call *ast.CallExpression, builtin *Builtin, err error) *report.Error {
	// An error inside a function the builtin called (like the `where` of
	// list_keep) already says where it happened.
	var inside *report.Error
	if errors.As(err, &inside) {
		return inside
	}
	var fail *failure
	if errors.As(err, &fail) {
		problem := errorAt(call, fail.message, "")
		problem.Failure, problem.FailedIn = true, builtin.Name
		return problem
	}
	return errorAt(call, err.Error(), "")
}

// evalAttempt is `attempt f()` and `attempt f() else value`. (The handle
// form is a whole statement: see executeAttemptHandle.)
func (in *Interpreter) evalAttempt(e *ast.AttemptExpression) (Value, *report.Error) {
	if e.Handler != nil || e.Then != nil {
		panic("an attempt ... handle got inside an expression; check should have stopped it")
	}
	value, err := in.call(e.Call)
	if err == nil || !err.Failure {
		return value, err
	}
	if e.Else == nil {
		return nil, err // a plain attempt passes the failure on
	}
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s failed (%s), so: else %s\n", e.Call.Function, err.Message, e.Else)
	}
	return in.eval(e.Else)
}

// executeAttemptHandle is `attempt f() then { ... } handle problem { ... }`
// (either block may be left out), on its own line or after `=`. When f
// works, store gets its value (store is nil on its own line), then the then
// block runs. When f fails, nothing is stored: the handle block runs
// instead, with the problem in a variable (or, without handle, the failure
// is passed on).
func (in *Interpreter) executeAttemptHandle(e *ast.AttemptExpression, store func(Value) *report.Error) (flow, *report.Error) {
	value, err := in.call(e.Call)
	if err == nil {
		if store != nil {
			if err := store(value); err != nil {
				return flowNormal, err
			}
		}
		if e.Then != nil {
			return in.executeAll(e.Then.Statements)
		}
		return flowNormal, nil
	}
	if !err.Failure || e.Handler == nil {
		return flowNormal, err // a mistake, or a failure nothing here handles: passed on
	}
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s failed (%s), so the handle block runs\n", e.Call.Function, err.Message)
	}
	if err := in.setVariable(e.ProblemName, in.problemValue(err)); err != nil {
		return flowNormal, err
	}
	return in.executeAll(e.Handler.Statements)
}

// problemValue is the `problem` of a handle block: a Problem with the
// message, the line it failed on, and the function that failed.
func (in *Interpreter) problemValue(err *report.Error) Value {
	var function Value = Null{}
	if err.FailedIn != "" {
		function = String{Text: err.FailedIn}
	}
	return &Data{Group: in.problemGroup, Values: []Value{
		String{Text: err.Message},
		Number{Int: int64(err.Start.Line)},
		function,
	}}
}

// unhandled turns a failure that reached the top of the script into the
// message that stops the program.
func unhandled(err *report.Error) *report.Error {
	if err.FailedIn != "" {
		err.Message = fmt.Sprintf("%s failed: %s", err.FailedIn, err.Message)
	} else {
		err.Message = "this failed: " + err.Message
	}
	err.Hint = "to carry on when it fails, write attempt ... else value, or attempt ... handle problem { ... }"
	err.Failure = false
	return err
}
