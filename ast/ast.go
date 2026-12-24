// Package ast defines the tree the parser builds: the structure of a program.
package ast

import (
	"strconv"
	"strings"

	"ezlang/lexer"
)

// Range is where a node sits in the source. Every node has one, so errors can
// underline exactly the right code, and future tools (formatter, LSP) can use it.
type Range struct {
	Start lexer.Position
	End   lexer.Position
}

func (r Range) NodeRange() Range { return r }

// Node is anything in the tree. String() gives back code-like text with
// explicit parens, e.g. `cmd_print "hi"` becomes `cmd_print("hi")`, so parser
// tests can compare short strings.
type Node interface {
	String() string
	NodeRange() Range
}

// Statement is something that runs: a line of code.
type Statement interface {
	Node
	statementNode()
}

// Expression is something that gives a value.
type Expression interface {
	Node
	expressionNode()
}

// --- Program ---

type Program struct {
	Statements []Statement
	// The parser sets comments aside here. Nothing uses them yet; the future
	// formatter will need them.
	Comments []lexer.Token
}

func (p *Program) String() string {
	var lines []string
	for _, s := range p.Statements {
		lines = append(lines, s.String())
	}
	return strings.Join(lines, "\n")
}

func (p *Program) NodeRange() Range {
	if len(p.Statements) == 0 {
		return Range{}
	}
	return Range{
		Start: p.Statements[0].NodeRange().Start,
		End:   p.Statements[len(p.Statements)-1].NodeRange().End,
	}
}

// --- Statements ---

// ExpressionStatement is an expression used as a whole line, like a call:
// `cmd_print "hi"`.
type ExpressionStatement struct {
	Range
	Expression Expression
}

func (s *ExpressionStatement) statementNode() {}
func (s *ExpressionStatement) String() string { return s.Expression.String() }

// AssignStatement is `name = value`.
type AssignStatement struct {
	Range
	Name  *Identifier
	Value Expression
}

func (s *AssignStatement) statementNode() {}
func (s *AssignStatement) String() string { return s.Name.String() + " = " + s.Value.String() }

// --- Expressions ---

type Identifier struct {
	Range
	Name string
}

func (e *Identifier) expressionNode() {}
func (e *Identifier) String() string  { return e.Name }

// NumberLiteral is a number written in the code. Whole numbers and decimals
// are kept apart so whole numbers stay exact.
type NumberLiteral struct {
	Range
	Text      string // as written
	IsDecimal bool
	Int       int64   // used when IsDecimal is false
	Float     float64 // used when IsDecimal is true
}

func (e *NumberLiteral) expressionNode() {}
func (e *NumberLiteral) String() string  { return e.Text }

type StringLiteral struct {
	Range
	Value string // escapes already decoded
}

func (e *StringLiteral) expressionNode() {}
func (e *StringLiteral) String() string  { return strconv.Quote(e.Value) }

// CallExpression is `name(a, b)` or `name a, b`. Both look the same in the tree.
type CallExpression struct {
	Range
	Function   Expression
	Arguments  []Expression
	UsesParens bool // false for `cmd_print "hi"`; kept for the future formatter
}

func (e *CallExpression) expressionNode() {}
func (e *CallExpression) String() string {
	var args []string
	for _, a := range e.Arguments {
		args = append(args, a.String())
	}
	return e.Function.String() + "(" + strings.Join(args, ", ") + ")"
}

// InterpolatedString is a string with ${ } in it. Texts and Values take turns,
// starting and ending with a text (which may be ""), so there is always one
// more text than values:
//
//	"a ${x} b ${y}"   Texts: "a ", " b ", ""   Values: x, y
type InterpolatedString struct {
	Range
	Texts  []string
	Values []Expression
}

func (e *InterpolatedString) expressionNode() {}
func (e *InterpolatedString) String() string {
	var b strings.Builder
	b.WriteString(`"`)
	for i, text := range e.Texts {
		quoted := strconv.Quote(text)
		b.WriteString(quoted[1 : len(quoted)-1]) // without the quotes
		if i < len(e.Values) {
			b.WriteString("${" + e.Values[i].String() + "}")
		}
	}
	b.WriteString(`"`)
	return b.String()
}

// PrefixExpression is an operator in front of a value: `-x`.
type PrefixExpression struct {
	Range
	Operator string
	Right    Expression
}

func (e *PrefixExpression) expressionNode() {}
func (e *PrefixExpression) String() string  { return "(" + e.Operator + e.Right.String() + ")" }

// InfixExpression is an operator between two values: `a + b`, `x < 10`.
// String() adds parens, so `1 + 2 * 3` shows as `(1 + (2 * 3))` and tests
// can check precedence.
type InfixExpression struct {
	Range
	Left     Expression
	Operator string
	Right    Expression
}

func (e *InfixExpression) expressionNode() {}
func (e *InfixExpression) String() string {
	return "(" + e.Left.String() + " " + e.Operator + " " + e.Right.String() + ")"
}
