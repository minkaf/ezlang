// Package interpreter runs the tree the parser built.
package interpreter

import (
	"fmt"
	"io"
	"strings"

	"ezlang/ast"
	"ezlang/report"
)

// Interpreter holds everything a running program needs. There is no global
// state anywhere in this package, so several interpreters can exist at once
// (needed for embedding ezlang in other programs later).
type Interpreter struct {
	out       io.Writer
	builtins  map[string]*Builtin // by name and by every alias
	variables *Environment

	// Trace, when set, gets a line for each statement before it runs, and one
	// for each variable that changes (--trace).
	Trace io.Writer
}

// New makes an interpreter that writes program output to out.
func New(out io.Writer) *Interpreter {
	in := &Interpreter{out: out, builtins: map[string]*Builtin{}, variables: NewEnvironment()}
	for _, b := range cmdBuiltins() {
		in.Register(b)
	}
	return in
}

// Run runs a whole program, stopping at the first runtime error.
func (in *Interpreter) Run(program *ast.Program) *report.Error {
	for _, statement := range program.Statements {
		if in.Trace != nil {
			fmt.Fprintf(in.Trace, "[trace] line %d: %s\n", statement.NodeRange().Start.Line, statement)
		}
		if err := in.execute(statement); err != nil {
			return err
		}
	}
	return nil
}

func (in *Interpreter) execute(statement ast.Statement) *report.Error {
	switch s := statement.(type) {
	case *ast.ExpressionStatement:
		value, err := in.eval(s.Expression)
		if err != nil {
			return err
		}
		// A name on its own line does nothing. Say so instead of silently
		// doing nothing. (The parser already rejects other values on their
		// own, like `count + 1`.)
		if name, isName := s.Expression.(*ast.Identifier); isName {
			if _, isFunction := value.(*Builtin); isFunction {
				return errorAt(s, fmt.Sprintf("%s is a function, but nothing is calling it", name.Name),
					fmt.Sprintf("to call it, write %s(...)", name.Name))
			}
			return errorAt(s, fmt.Sprintf("'%s' on its own line doesn't do anything", name.Name),
				fmt.Sprintf("to show it, write cmd_print %s", name.Name))
		}
		return nil

	case *ast.AssignStatement:
		name := s.Name.Name
		if _, isBuiltin := in.builtins[name]; isBuiltin {
			return errorAt(s.Name, fmt.Sprintf("'%s' is a builtin function, so it can't be used as a variable name", name),
				"pick another name")
		}
		value, err := in.eval(s.Value)
		if err != nil {
			return err
		}
		in.variables.Set(name, value)
		if in.Trace != nil {
			fmt.Fprintf(in.Trace, "[trace]   %s = %s\n", name, ShowQuoted(value))
		}
		return nil
	}
	panic(fmt.Sprintf("execute doesn't know the statement %T", statement))
}

func (in *Interpreter) eval(expression ast.Expression) (Value, *report.Error) {
	switch e := expression.(type) {
	case *ast.NumberLiteral:
		return Number{IsDecimal: e.IsDecimal, Int: e.Int, Float: e.Float}, nil
	case *ast.StringLiteral:
		return String{Text: e.Value}, nil
	case *ast.InterpolatedString:
		return in.evalInterpolatedString(e)
	case *ast.Identifier:
		return in.lookup(e)
	case *ast.PrefixExpression:
		return in.evalPrefix(e)
	case *ast.InfixExpression:
		return in.evalInfix(e)
	case *ast.CallExpression:
		return in.call(e)
	}
	panic(fmt.Sprintf("eval doesn't know the expression %T", expression))
}

// evalInterpolatedString builds "a ${x} b": text as is, other values the way
// cmd_print would show them.
func (in *Interpreter) evalInterpolatedString(e *ast.InterpolatedString) (Value, *report.Error) {
	var b strings.Builder
	for i, text := range e.Texts {
		b.WriteString(text)
		if i < len(e.Values) {
			value, err := in.eval(e.Values[i])
			if err != nil {
				return nil, err
			}
			b.WriteString(Show(value))
		}
	}
	return String{Text: b.String()}, nil
}

func (in *Interpreter) lookup(name *ast.Identifier) (Value, *report.Error) {
	if value, found := in.variables.Get(name.Name); found {
		return value, nil
	}
	if b, found := in.builtins[name.Name]; found {
		return b, nil
	}

	names := in.variables.Names()
	for n := range in.builtins {
		names = append(names, n)
	}
	hint := "check the spelling"
	if s := closest(name.Name, names); s != "" {
		hint = fmt.Sprintf("did you mean '%s'?", s)
	}
	return nil, errorAt(name, fmt.Sprintf("'%s' isn't defined", name.Name), hint)
}

func (in *Interpreter) call(call *ast.CallExpression) (Value, *report.Error) {
	value, err := in.eval(call.Function)
	if err != nil {
		return nil, err
	}
	function, isFunction := value.(*Builtin)
	if !isFunction {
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

	matched, problem := matchArguments(function.Name, function.Params, args)
	if problem != nil {
		return nil, errorAt(call, problem.Error(), "")
	}

	result, problem := function.Run(in, matched)
	if problem != nil {
		return nil, errorAt(call, problem.Error(), "")
	}
	if result == nil {
		return Null{}, nil
	}
	return result, nil
}

func errorAt(node ast.Node, message, hint string) *report.Error {
	where := node.NodeRange()
	return &report.Error{Message: message, Hint: hint, Start: where.Start, End: where.End}
}
