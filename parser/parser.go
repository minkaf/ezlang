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

// Precedence: higher binds tighter (design.md §3). So in `1 + 2 * 3` the *
// grabs the 2 first, and `-2 ^ 2` is -(2 ^ 2).
const (
	LOWEST  = iota
	COMPARE // == != < > <= >=
	SUM     // + -
	PRODUCT // * / // %
	PREFIX  // -x
	POWER   // ^
	CALL    // name(...)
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
	if p.current.Type == lexer.IDENT && p.next.Type == lexer.ASSIGN {
		return p.parseAssign()
	}

	expression := p.parseValueOrBareCall()
	if expression == nil {
		return nil
	}
	if !p.checkLineDoesSomething(expression) {
		return nil
	}
	return &ast.ExpressionStatement{Range: expression.NodeRange(), Expression: expression}
}

func (p *Parser) parseAssign() ast.Statement {
	name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
	p.advance() // the name
	p.advance() // the =

	value := p.parseValueOrBareCall()
	if value == nil {
		return nil
	}
	return &ast.AssignStatement{
		Range: ast.Range{Start: name.Start, End: value.NodeRange().End},
		Name:  name,
		Value: value,
	}
}

// parseValueOrBareCall parses a value, where a call without parens is also
// allowed: at the start of a statement or right after = (design.md §7).
// `cmd_print "hi"`: a name followed by a value on the same line is a call.
func (p *Parser) parseValueOrBareCall() ast.Expression {
	if p.current.Type == lexer.IDENT && startsExpression(p.next.Type) {
		call := p.parseCallWithoutParens()
		if call == nil {
			// Not `return call`: a nil *CallExpression inside an ast.Expression
			// isn't == nil in Go, and callers would think it worked.
			return nil
		}
		return call
	}
	return p.parseExpression(LOWEST)
}

// checkLineDoesSomething rejects lines like `count + 1` that work out a
// value and throw it away (design.md §3). A bare name is let through: the
// interpreter gives a better message once it knows what the name is.
func (p *Parser) checkLineDoesSomething(expression ast.Expression) bool {
	switch e := expression.(type) {
	case *ast.CallExpression, *ast.Identifier:
		return true
	case *ast.InfixExpression:
		// `cmd_print -5` reads as "cmd_print minus 5" (design.md §7), so
		// explain how to pass a negative number.
		if name, isName := e.Left.(*ast.Identifier); isName && e.Operator == "-" {
			negative := "-..."
			if number, isNumber := e.Right.(*ast.NumberLiteral); isNumber {
				negative = "-" + number.Text
			}
			p.fail(e.Range, "this line works out a value, but doesn't do anything with it",
				fmt.Sprintf("if %s is a function, give it a negative number with parens: %s(%s)",
					name.Name, name.Name, negative))
			return false
		}
		// `cmd_print (1 + 2) * 3` is `cmd_print(1 + 2) * 3`: `name(` is
		// always a call (design.md §7), so only the (1 + 2) went to cmd_print.
		if call, isCall := e.Left.(*ast.CallExpression); isCall && call.UsesParens {
			if name, isName := call.Function.(*ast.Identifier); isName {
				p.fail(e.Range, "this line works out a value, but doesn't do anything with it",
					fmt.Sprintf("%s( starts a call, so only what's inside those parens goes to %s. "+
						"To give it the whole thing, add parens around everything: %s(...)",
						name.Name, name.Name, name.Name))
				return false
			}
		}
	}
	p.fail(expression.NodeRange(), "this line works out a value, but doesn't do anything with it",
		"to show it, write cmd_print in front. To keep it, give it a name: result = ...")
	return false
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
		if p.current.Type == lexer.LPAREN {
			left = p.parseCallWithParens(left)
		} else {
			left = p.parseInfix(left)
		}
	}
	return left
}

// parseInfix parses the operator and right side of `left + right`.
func (p *Parser) parseInfix(left ast.Expression) ast.Expression {
	operator := p.current
	precedence := precedenceOf(operator.Type)
	p.advance()
	p.skipNewlines() // a line can continue after an operator

	rightPrecedence := precedence
	if operator.Type == lexer.CARET {
		// ^ groups from the right: 2 ^ 3 ^ 2 is 2 ^ (3 ^ 2). Parsing the right
		// side one level lower lets it take the next ^ too.
		rightPrecedence = precedence - 1
	}
	right := p.parseExpression(rightPrecedence)
	if right == nil {
		return nil
	}

	if precedence == COMPARE && precedenceOf(p.current.Type) == COMPARE {
		// `1 < x < 10` would compare true/false with 10. TODO(slice 3): once
		// `and` exists, hint `1 < x and x < 10`.
		p.fail(tokenRange(p.current), "can't compare twice in a row", "compare one pair of values at a time")
		return nil
	}

	return &ast.InfixExpression{
		Range:    ast.Range{Start: left.NodeRange().Start, End: right.NodeRange().End},
		Left:     left,
		Operator: operator.Literal,
		Right:    right,
	}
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
	case lexer.STRING_START:
		return p.parseInterpolatedString()
	case lexer.IDENT:
		p.advance()
		return &ast.Identifier{Range: tokenRange(token), Name: token.Literal}
	case lexer.MINUS:
		p.advance()
		right := p.parseExpression(PREFIX)
		if right == nil {
			return nil
		}
		return &ast.PrefixExpression{
			Range:    ast.Range{Start: token.Start, End: right.NodeRange().End},
			Operator: "-",
			Right:    right,
		}
	case lexer.LPAREN:
		return p.parseGroup()
	}
	p.failUnexpected("a value")
	return nil
}

// parseGroup parses `(1 + 2)`. The parens only change the grouping, so no
// node is made for them.
func (p *Parser) parseGroup() ast.Expression {
	openParen := p.current
	p.advance()
	inner := p.parseExpression(LOWEST)
	if inner == nil {
		return nil
	}
	switch p.current.Type {
	case lexer.RPAREN:
		p.advance()
		return inner
	case lexer.EOF:
		p.fail(tokenRange(openParen), "this ( is never closed", "add a ) where the group ends")
	default:
		p.failUnexpected("')'")
	}
	return nil
}

// parseInterpolatedString parses "a ${x} b". The lexer has already split it
// into pieces: STRING_START, the tokens of x, then STRING_MIDDLE (another
// ${ follows) or STRING_END (the string is over).
func (p *Parser) parseInterpolatedString() ast.Expression {
	result := &ast.InterpolatedString{}
	result.Start = p.current.Start

	for {
		piece := p.current // a STRING_START or STRING_MIDDLE, ending in ${
		result.Texts = append(result.Texts, piece.Literal)
		p.advance()

		if p.current.Type == lexer.STRING_MIDDLE || p.current.Type == lexer.STRING_END {
			p.fail(dollarBrace(piece), "this ${ } is empty", "put a value inside, like ${age}")
			return nil
		}
		value := p.parseExpression(LOWEST)
		if value == nil {
			return nil
		}
		result.Values = append(result.Values, value)

		switch p.current.Type {
		case lexer.STRING_MIDDLE:
			continue
		case lexer.STRING_END:
			result.Texts = append(result.Texts, p.current.Literal)
			result.End = p.current.End
			p.advance()
			return result
		}
		p.fail(dollarBrace(piece), "this ${ is never closed", "add a } after the value inside it")
		return nil
	}
}

// dollarBrace is where the ${ sits: the last two characters of a string piece.
func dollarBrace(piece lexer.Token) ast.Range {
	start := piece.End
	start.Column -= 2
	start.Offset -= 2
	return ast.Range{Start: start, End: piece.End}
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
	case lexer.CARET:
		return POWER
	case lexer.STAR, lexer.SLASH, lexer.DOUBLE_SLASH, lexer.PERCENT:
		return PRODUCT
	case lexer.PLUS, lexer.MINUS:
		return SUM
	case lexer.EQUAL, lexer.NOT_EQUAL, lexer.LESS, lexer.GREATER, lexer.LESS_EQUAL, lexer.GREATER_EQUAL:
		return COMPARE
	}
	return LOWEST
}

// startsExpression says whether a token can be the start of a value. Used to
// spot calls without parens. MINUS is left out on purpose: `x - 5` is a
// subtraction, not a call (design.md §7). LPAREN too: `name(` is always a
// call with parens.
func startsExpression(t lexer.TokenType) bool {
	switch t {
	case lexer.NUMBER, lexer.STRING, lexer.STRING_START, lexer.IDENT:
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
	case lexer.STRING_START, lexer.STRING_MIDDLE, lexer.STRING_END:
		return "a piece of text"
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
