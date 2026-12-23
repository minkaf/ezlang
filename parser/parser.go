// Package parser turns tokens into a tree (the AST).
//
// It's a Pratt parser, like in "Writing An Interpreter In Go", with one
// difference: here `current` is always the next token to be used. When a parse
// function returns, `current` is the first token after what it parsed.
package parser

import (
	"fmt"
	"strconv"
	"strings"

	"ezlang/ast"
	"ezlang/lexer"
	"ezlang/report"
)

// Precedence: higher binds tighter. Operators (+, *, ...) will slot in between.
const (
	LOWEST = iota
	CALL   // name(...)
)

type Parser struct {
	lexer    *lexer.Lexer
	current  lexer.Token
	next     lexer.Token
	errors   []*report.Error
	comments []lexer.Token
}

// Parse is the usual way in: source text to a tree, plus any syntax errors.
// The tree is still returned when there are errors (it's just missing the
// statements that had them).
func Parse(source string) (*ast.Program, []*report.Error) {
	p := New(lexer.New(source))
	program := p.ParseProgram()
	return program, p.errors
}

func New(l *lexer.Lexer) *Parser {
	p := &Parser{lexer: l}
	p.advance() // fills next
	p.advance() // moves it to current
	return p
}

func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{}

	for p.current.Type != lexer.EOF {
		if p.atEndOfStatement() { // blank lines and stray semicolons
			p.advance()
			continue
		}

		statement := p.parseStatement()
		if statement == nil {
			// An error was recorded. Skip the rest of this statement and carry
			// on, so we can report errors from later lines too.
			p.skipToEndOfStatement()
			continue
		}
		if !p.atEndOfStatement() {
			p.failUnexpected("the end of the line")
			p.skipToEndOfStatement()
			continue
		}
		program.Statements = append(program.Statements, statement)
	}

	program.Comments = p.comments
	return program
}

// --- Statements ---

func (p *Parser) parseStatement() ast.Statement {
	// `cmd_print "hi"`: a name followed by a value on the same line is a call
	// without parens. Only allowed at the start of a statement (design.md §7).
	if p.current.Type == lexer.IDENT && startsExpression(p.next.Type) {
		call := p.parseCallWithoutParens()
		if call == nil {
			return nil
		}
		return &ast.ExpressionStatement{Range: call.Range, Expression: call}
	}

	expression := p.parseExpression(LOWEST)
	if expression == nil {
		return nil
	}
	return &ast.ExpressionStatement{Range: expression.NodeRange(), Expression: expression}
}

func (p *Parser) parseCallWithoutParens() *ast.CallExpression {
	name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
	p.advance()

	var arguments []ast.Expression
	for {
		argument := p.parseExpression(LOWEST)
		if argument == nil {
			return nil
		}
		arguments = append(arguments, argument)

		if p.current.Type == lexer.COMMA {
			p.advance()
			p.skipNewlines() // a call can continue on the next line after a comma
			continue
		}
		if p.atEndOfStatement() {
			break
		}

		// `cmd_print list_size numbers`: another call without parens inside
		// this one. Not allowed, because it's unclear which values belong to
		// which function.
		if inner, isName := argument.(*ast.Identifier); isName && startsExpression(p.current.Type) {
			p.fail(inner.Range,
				fmt.Sprintf("to use '%s' inside another call, it needs parens", inner.Name),
				fmt.Sprintf("write %s(...)", inner.Name))
			return nil
		}
		p.failUnexpected("',' or the end of the line")
		return nil
	}

	last := arguments[len(arguments)-1]
	return &ast.CallExpression{
		Range:     ast.Range{Start: name.Start, End: last.NodeRange().End},
		Function:  name,
		Arguments: arguments,
	}
}

// --- Expressions ---

func (p *Parser) parseExpression(precedence int) ast.Expression {
	left := p.parsePrefix()

	for left != nil && precedence < precedenceOf(p.current.Type) {
		switch p.current.Type {
		case lexer.LPAREN:
			left = p.parseCallWithParens(left)
		}
	}
	return left
}

// parsePrefix parses something that can start an expression.
func (p *Parser) parsePrefix() ast.Expression {
	token := p.current
	switch token.Type {
	case lexer.NUMBER:
		return p.parseNumber()
	case lexer.STRING:
		p.advance()
		return &ast.StringLiteral{Range: tokenRange(token), Value: token.Literal}
	case lexer.IDENT:
		p.advance()
		return &ast.Identifier{Range: tokenRange(token), Name: token.Literal}
	}
	p.failUnexpected("a value")
	return nil
}

func (p *Parser) parseNumber() ast.Expression {
	token := p.current
	p.advance()
	number := &ast.NumberLiteral{Range: tokenRange(token), Text: token.Literal}

	if strings.Contains(token.Literal, ".") {
		value, err := strconv.ParseFloat(token.Literal, 64)
		if err != nil {
			p.fail(number.Range, "this number is too big", "")
			return nil
		}
		number.IsDecimal = true
		number.Float = value
		return number
	}

	value, err := strconv.ParseInt(token.Literal, 10, 64)
	if err != nil {
		p.fail(number.Range, "this number is too big",
			"the biggest whole number is 9223372036854775807")
		return nil
	}
	number.Int = value
	return number
}

func (p *Parser) parseCallWithParens(function ast.Expression) ast.Expression {
	openParen := p.current
	p.advance()

	var arguments []ast.Expression
	for p.current.Type != lexer.RPAREN {
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(openParen), "this ( is never closed", "add a ) where the call ends")
			return nil
		}
		argument := p.parseExpression(LOWEST)
		if argument == nil {
			return nil
		}
		arguments = append(arguments, argument)

		if p.current.Type == lexer.COMMA {
			p.advance()
			continue
		}
		if p.current.Type != lexer.RPAREN && p.current.Type != lexer.EOF {
			p.failUnexpected("',' or ')'")
			return nil
		}
	}

	closeParen := p.current
	p.advance()
	return &ast.CallExpression{
		Range:      ast.Range{Start: function.NodeRange().Start, End: closeParen.End},
		Function:   function,
		Arguments:  arguments,
		UsesParens: true,
	}
}

func precedenceOf(t lexer.TokenType) int {
	switch t {
	case lexer.LPAREN:
		return CALL
	}
	return LOWEST
}

// startsExpression says whether a token can be the start of a value. Used to
// spot calls without parens.
func startsExpression(t lexer.TokenType) bool {
	switch t {
	case lexer.NUMBER, lexer.STRING, lexer.IDENT:
		return true
	}
	return false
}

// --- Moving through tokens ---

// advance moves to the next token. Comments are set aside and ILLEGAL tokens
// become errors right here, so the rest of the parser never sees either.
func (p *Parser) advance() {
	p.current = p.next
	for {
		token := p.lexer.NextToken()
		switch token.Type {
		case lexer.COMMENT:
			p.comments = append(p.comments, token)
			continue
		case lexer.ILLEGAL:
			p.fail(tokenRange(token), token.Literal, "")
			continue
		}
		p.next = token
		return
	}
}

func (p *Parser) atEndOfStatement() bool {
	switch p.current.Type {
	case lexer.NEWLINE, lexer.SEMICOLON, lexer.EOF:
		return true
	}
	return false
}

func (p *Parser) skipToEndOfStatement() {
	for !p.atEndOfStatement() {
		p.advance()
	}
}

func (p *Parser) skipNewlines() {
	for p.current.Type == lexer.NEWLINE {
		p.advance()
	}
}

// --- Errors ---

func (p *Parser) fail(where ast.Range, message, hint string) {
	p.errors = append(p.errors, &report.Error{
		Message: message,
		Hint:    hint,
		Start:   where.Start,
		End:     where.End,
	})
}

func (p *Parser) failUnexpected(expected string) {
	p.fail(tokenRange(p.current),
		fmt.Sprintf("expected %s, but found %s", expected, describe(p.current)), "")
}

// describe names a token the way a person would say it.
func describe(token lexer.Token) string {
	switch token.Type {
	case lexer.NEWLINE:
		return "the end of the line"
	case lexer.EOF:
		return "the end of the file"
	case lexer.STRING:
		return "the text " + strconv.Quote(token.Literal)
	case lexer.NUMBER:
		return "the number " + token.Literal
	case lexer.IDENT:
		return "the name '" + token.Literal + "'"
	}
	return "'" + token.Literal + "'"
}

func tokenRange(token lexer.Token) ast.Range {
	return ast.Range{Start: token.Start, End: token.End}
}
