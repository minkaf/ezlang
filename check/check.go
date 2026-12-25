// Package check looks over a parsed program before it runs, for mistakes
// that can be seen without running it:
//
//   - a variable that is set but never used anywhere (a warning: often a
//     typo, like `helth = 5` when `health` was meant);
//   - a function that sets a variable of the whole program and then uses it
//     as its own (a warning: it changes the program's variable, often by
//     accident);
//   - a function defined twice in the same place (an error: the second one
//     would silently replace the first).
//
// It walks the whole tree once. Every node type has to be listed in the
// switches below, so a new kind of node is noticed here (it panics, which
// shows up as an internal error in the tests).
package check

import (
	"fmt"
	"slices"

	"ezlang/ast"
	"ezlang/report"
)

// Program checks a whole program. Warnings don't stop it from running; errors do.
// canFailBuiltins are the builtins that can fail (they need attempt too).
func Program(program *ast.Program, canFailBuiltins []string) (errors, warnings []*report.Error) {
	c := &checker{read: map[string]bool{}, firstSet: map[string]*ast.Identifier{}, canFail: map[string]bool{}, topLevel: map[string]bool{}}
	for _, name := range canFailBuiltins {
		c.canFail[name] = true
	}
	topLevelVariables(program.Statements, c.topLevel)
	c.statements(program.Statements)

	// A call by name to a function that can fail needs attempt (design.md §12
	// rule 1). It's checked here, after the whole program is seen, because
	// the define may come after the call.
	for _, call := range c.calls {
		name := call.Function.(*ast.Identifier).Name
		if c.canFail[name] {
			c.errors = append(c.errors, &report.Error{
				Message: fmt.Sprintf("%s can fail, so it needs attempt", name),
				Hint:    fmt.Sprintf("write: attempt %s(...) else value, or attempt %s(...) handle problem { ... }", name, name),
				Start:   call.Start,
				End:     call.End,
			})
		}
	}
	slices.SortStableFunc(c.errors, func(a, b *report.Error) int { return a.Start.Offset - b.Start.Offset })

	for _, name := range c.setOrder {
		if !c.read[name] {
			where := c.firstSet[name]
			warnings = append(warnings, &report.Error{
				Warning: true,
				Message: fmt.Sprintf("'%s' is set here, but never used", name),
				Hint:    "if it's a typo, fix the name; if it isn't needed, remove it",
				Start:   where.Start,
				End:     where.End,
			})
		}
	}
	warnings = append(warnings, c.warnings...)
	slices.SortStableFunc(warnings, func(a, b *report.Error) int { return a.Start.Offset - b.Start.Offset })
	return c.errors, warnings
}

type checker struct {
	read     map[string]bool            // every name that is read somewhere
	firstSet map[string]*ast.Identifier // where each variable is first set
	setOrder []string                   // names in the order they're first set, so warnings come out in order
	errors   []*report.Error

	canFail map[string]bool       // functions (and builtins) that can fail, by name
	calls   []*ast.CallExpression // calls by name without attempt, checked at the end

	// For the warning about a function changing a variable of the whole
	// program: the top-level variables, and (inside a function) the names
	// that are the function's own: its parameters, and those of the
	// functions around it. own is nil outside functions.
	topLevel map[string]bool
	own      map[string]bool
	setFirst map[string]*ast.Identifier // top-level names this function set before reading them (nil: warned already)
	warnings []*report.Error
}

// statements checks a list of statements: the program, or the inside of a block.
func (c *checker) statements(statements []ast.Statement) {
	defined := map[string]*ast.Identifier{} // functions and data groups, by name
	for _, statement := range statements {
		var names []*ast.Identifier
		switch s := statement.(type) {
		case *ast.DefineStatement:
			names = append([]*ast.Identifier{s.Name}, s.Aliases...) // every @alias counts
		case *ast.DataGroupStatement:
			names = []*ast.Identifier{s.Name}
		}
		for _, name := range names {
			if first, seen := defined[name.Name]; seen {
				c.errors = append(c.errors, &report.Error{
					Message: fmt.Sprintf("'%s' is already defined on line %d", name.Name, first.Start.Line),
					Hint:    "give one of them another name, or remove one",
					Start:   name.Start,
					End:     name.End,
				})
			}
			defined[name.Name] = name
		}
		c.statement(statement)
	}
}

func (c *checker) statement(statement ast.Statement) {
	switch s := statement.(type) {
	case *ast.ExpressionStatement:
		c.valueOfStatement(s.Expression)
	case *ast.AssignStatement:
		// The value first: in `count = count + 1`, count is read before it's set.
		c.valueOfStatement(s.Value)
		if target, isName := s.Target.(*ast.Identifier); isName {
			c.sharedSet(target)
			if _, seen := c.firstSet[target.Name]; !seen {
				c.firstSet[target.Name] = target
				c.setOrder = append(c.setOrder, target.Name)
			}
		} else {
			// `numbers[0] = 5` uses numbers (it changes what's inside it).
			c.expression(s.Target)
		}
	case *ast.Block:
		c.statements(s.Statements)
	case *ast.IfStatement:
		c.expression(s.Condition)
		c.statements(s.Then.Statements)
		if s.Else != nil {
			c.statement(s.Else)
		}
	case *ast.RepeatTimes:
		c.expression(s.Count)
		c.statements(s.Body.Statements)
	case *ast.RepeatForever:
		c.statements(s.Body.Statements)
	case *ast.RepeatWhile:
		c.expression(s.Condition)
		c.statements(s.Body.Statements)
	case *ast.RepeatCount:
		// The counter isn't checked: `repeat for i from 1 to 3` without using
		// i is normal.
		c.expression(s.From)
		c.expression(s.To)
		if s.By != nil {
			c.expression(s.By)
		}
		c.sharedSet(s.Variable)
		c.statements(s.Body.Statements)
	case *ast.RepeatEach:
		c.expression(s.Collection)
		if s.Key != nil {
			c.sharedSet(s.Key)
		}
		c.sharedSet(s.Item)
		c.statements(s.Body.Statements)
	case *ast.DefineStatement:
		// Parameters aren't checked either: an unused one is often on purpose.
		if s.CanFail {
			for _, name := range append([]*ast.Identifier{s.Name}, s.Aliases...) {
				c.canFail[name.Name] = true
			}
		}
		for _, p := range s.Parameters {
			if p.Default != nil {
				c.expression(p.Default)
			}
		}
		// Inside, the parameters are the function's own (with every aka
		// name), and so are those of the functions around it.
		outerOwn, outerSetFirst := c.own, c.setFirst
		c.own, c.setFirst = map[string]bool{}, map[string]*ast.Identifier{}
		for name := range outerOwn {
			c.own[name] = true
		}
		for _, p := range s.Parameters {
			for _, name := range append([]*ast.Identifier{p.Name}, p.Aliases...) {
				c.own[name.Name] = true
			}
		}
		if s.Arrow != nil {
			c.expression(s.Arrow)
		} else {
			c.statements(s.Body.Statements)
		}
		c.own, c.setFirst = outerOwn, outerSetFirst
	case *ast.DataGroupStatement:
		for _, field := range s.Fields {
			if field.Default != nil {
				c.expression(field.Default)
			}
		}
	case *ast.OutputStatement:
		if s.Value != nil {
			c.expression(s.Value)
		}
	case *ast.FailStatement:
		c.expression(s.Message)
	case *ast.StopStatement, *ast.SkipStatement, *ast.HelpStatement, *ast.UseStatement:
		// nothing inside
	default:
		panic(fmt.Sprintf("check doesn't know the statement %T", statement))
	}
}

func (c *checker) expression(expression ast.Expression) {
	switch e := expression.(type) {
	case *ast.Identifier:
		c.read[e.Name] = true
		c.sharedRead(e)
	case *ast.NumberLiteral, *ast.StringLiteral, *ast.BooleanLiteral, *ast.NullLiteral:
		// nothing inside
	case *ast.InterpolatedString:
		for _, value := range e.Values {
			c.expression(value)
		}
	case *ast.ListLiteral:
		for _, item := range e.Items {
			c.expression(item)
		}
	case *ast.DictLiteral:
		for i := range e.Keys {
			c.expression(e.Keys[i])
			c.expression(e.Values[i])
		}
	case *ast.IndexExpression:
		c.expression(e.Left)
		c.expression(e.Index)
	case *ast.MakeExpression:
		c.expression(e.Group)
		for _, field := range e.Fields {
			c.expression(field.Value)
		}
	case *ast.FieldExpression:
		c.expression(e.Left)
	case *ast.AttemptExpression:
		if e.Handler != nil || e.Then != nil {
			// Inside an expression there's no "instead" for the block to stand
			// for (design.md §12), so these forms are whole statements.
			c.errors = append(c.errors, &report.Error{
				Message: "attempt ... then or handle must be on its own line, or right after =",
				Hint:    "inside other code, use attempt ... else value",
				Start:   e.Start,
				End:     e.End,
			})
		}
		c.attempt(e)
	case *ast.EachExpression:
		// The item's name is like a loop counter: not checked.
		c.expression(e.Collection)
		if e.Clause != nil {
			c.expression(e.Clause)
		}
	case *ast.FunctionLiteral:
		c.expression(e.Define.Arrow)
	case *ast.PrefixExpression:
		c.expression(e.Right)
	case *ast.InfixExpression:
		c.expression(e.Left)
		c.expression(e.Right)
	case *ast.CallExpression:
		if _, byName := e.Function.(*ast.Identifier); byName && !e.Attempted {
			c.calls = append(c.calls, e)
		}
		c.expression(e.Function)
		for _, argument := range e.Arguments {
			c.expression(argument)
		}
		for _, argument := range e.Named {
			c.expression(argument.Value)
		}
	default:
		panic(fmt.Sprintf("check doesn't know the expression %T", expression))
	}
}

// valueOfStatement checks the expression of a whole line, or the value
// after `=`: the two places where attempt ... handle may go.
func (c *checker) valueOfStatement(expression ast.Expression) {
	if attempt, isAttempt := expression.(*ast.AttemptExpression); isAttempt {
		c.attempt(attempt)
		return
	}
	c.expression(expression)
}

func (c *checker) attempt(e *ast.AttemptExpression) {
	c.expression(e.Call)
	if e.Else != nil {
		c.expression(e.Else)
	}
	if e.Then != nil {
		c.statements(e.Then.Statements)
	}
	if e.Handler != nil {
		// The problem's name is like a loop counter: not checked.
		c.statements(e.Handler.Statements)
	}
}

// topLevelVariables adds the names set at the top level of a program to
// names: also inside if and repeat (they don't make a scope of their own),
// but not inside functions.
func topLevelVariables(statements []ast.Statement, names map[string]bool) {
	for _, statement := range statements {
		switch s := statement.(type) {
		case *ast.AssignStatement:
			if target, isName := s.Target.(*ast.Identifier); isName {
				names[target.Name] = true
			}
		case *ast.Block:
			topLevelVariables(s.Statements, names)
		case *ast.IfStatement:
			topLevelVariables(s.Then.Statements, names)
			if s.Else != nil {
				topLevelVariables([]ast.Statement{s.Else}, names)
			}
		case *ast.RepeatTimes:
			topLevelVariables(s.Body.Statements, names)
		case *ast.RepeatForever:
			topLevelVariables(s.Body.Statements, names)
		case *ast.RepeatWhile:
			topLevelVariables(s.Body.Statements, names)
		case *ast.RepeatCount:
			names[s.Variable.Name] = true
			topLevelVariables(s.Body.Statements, names)
		case *ast.RepeatEach:
			if s.Key != nil {
				names[s.Key.Name] = true
			}
			names[s.Item.Name] = true
			topLevelVariables(s.Body.Statements, names)
		}
	}
}

// A function shares the program's variables (design.md §5): setting one
// inside a function changes the program's. That's easy to do by accident
// with a common name, like `names = file_list(...)` in a helper. So a
// function that sets a top-level name first and then reads it (using it as
// a variable of its own) gets a warning. Reading it first (`count = count + 1`)
// or only setting it (`game_over = true`) looks meant, so those don't.

// sharedSet notes a top-level name being set inside a function.
func (c *checker) sharedSet(target *ast.Identifier) {
	name := target.Name
	if c.own == nil || !c.topLevel[name] || c.own[name] {
		return
	}
	if _, used := c.setFirst[name]; !used {
		c.setFirst[name] = target
	}
}

// sharedRead warns when a function reads a top-level name it set first.
func (c *checker) sharedRead(e *ast.Identifier) {
	name := e.Name
	if c.own == nil || !c.topLevel[name] || c.own[name] {
		return
	}
	target, used := c.setFirst[name]
	if !used {
		c.setFirst[name] = nil // read first: meant to be the program's
		return
	}
	if target == nil {
		return
	}
	c.setFirst[name] = nil // warn once
	c.warnings = append(c.warnings, &report.Error{
		Warning: true,
		Message: fmt.Sprintf("this changes '%s' of the whole program, not a variable of this function's own", name),
		Hint: fmt.Sprintf("a function shares the program's variables; if that's not what you want, "+
			"give the one in the function another name (like my_%s)", name),
		Start: target.Start,
		End:   target.End,
	})
}
