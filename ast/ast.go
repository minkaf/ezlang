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
