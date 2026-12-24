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
// grabs the 2 first, and `-2 ^ 2` is -(2 ^ 2). `not` is below the comparisons, so
// `not age > 18` is not (age > 18).
const (
	LOWEST  = iota
	OR      // or
	AND     // and
	NOT     // not x
	COMPARE // == != < > <= >=
	SUM     // + -
	PRODUCT // * / // %
	PREFIX  // -x
	POWER   // ^
	CALL    // name(...)
)

type Parser struct {
	lexer   *lexer.Lexer
	current lexer.Token
	next    lexer.Token
	// afterNext is the token after next. Only `make ... with` needs to look
	// that far, to tell `with a = 1, b = 2` from `make P with a = 1, other_value`.
	afterNext lexer.Token
	errors    []*report.Error
	comments  []lexer.Token

	// How many { } blocks we're inside. At 0, a } doesn't end anything.
	blockDepth int
	// How many loops we're inside, so `stop` and `skip` outside a loop are
	// caught while parsing.
	loopDepth int
	// How many defines we're inside, so `output` outside a function is caught.
	functionDepth int
	// The functions we're inside, innermost last (see failures.go).
	functions []function
	// interactive is true in the REPL (see ParseInteractive).
	interactive bool
}

// Parse is the usual way in: source text to a tree, plus any syntax errors.
// The tree is still returned when there are errors (it's just missing the
// statements that had them).
func Parse(source string) (*ast.Program, []*report.Error) {
	p := New(lexer.New(source))
	program := p.ParseProgram()
	return program, p.errors
}

// ParseInteractive is Parse for the REPL: a line that just works out a
// value (`1 + 2`) is allowed there, because the REPL shows it.
func ParseInteractive(source string) (*ast.Program, []*report.Error) {
	p := New(lexer.New(source))
	p.interactive = true
	program := p.ParseProgram()
	return program, p.errors
}

func New(l *lexer.Lexer) *Parser {
	p := &Parser{lexer: l}
	p.advance() // fills afterNext
	p.advance() // moves it to next
	p.advance() // and to current
	return p
}

func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{Statements: p.parseStatements()}
	program.Comments = p.comments
	return program
}

// parseStatements parses statements until the end of the file, or until the
// } that ends the block we're in. It's used for the whole program and for
// every { } block.
func (p *Parser) parseStatements() []ast.Statement {
	var statements []ast.Statement
	for {
		switch {
		case p.current.Type == lexer.EOF, p.atEndOfBlock():
			return statements
		case p.atEndOfStatement(): // blank lines and stray semicolons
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
		if !p.atEndOfStatement() && !p.atEndOfBlock() {
			p.failUnexpected("the end of the line")
			p.skipToEndOfStatement()
			continue
		}
		statements = append(statements, statement)
	}
}

// --- Statements ---

func (p *Parser) parseStatement() ast.Statement {
	if lexer.IsKeyword(p.current.Type) && p.next.Type == lexer.ASSIGN {
		message, hint := keywordAsName(p.current)
		p.fail(tokenRange(p.current), message, hint)
		return nil
	}
	switch p.current.Type {
	case lexer.IF:
		return p.parseIf()
	case lexer.REPEAT:
		return p.parseRepeat()
	case lexer.STOP, lexer.SKIP:
		return p.parseStopOrSkip()
	case lexer.DEFINE:
		return p.parseDefine()
	case lexer.AT:
		return p.parseAttributes()
	case lexer.DATA_GROUP:
		return p.parseDataGroup()
	case lexer.FAIL:
		return p.parseFail()
	case lexer.USE:
		return p.parseUse()
	case lexer.OUTPUT:
		return p.parseOutput()
	case lexer.ELSE:
		p.fail(tokenRange(p.current), "this else doesn't belong to an if",
			"else comes right after the } of an if: if ... { ... } else { ... }")
		return nil
	case lexer.RBRACE:
		p.fail(tokenRange(p.current), "this } doesn't close anything", "remove it, or add the { it belongs to")
		return nil
	}
	if p.atHelp() {
		return p.parseHelp()
	}
	if p.current.Type == lexer.IDENT && p.next.Type == lexer.ASSIGN {
		name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
		p.advance()
		return p.parseAssign(name)
	}

	expression := p.parseValueOrBareCall()
	if expression == nil {
		return nil
	}
	// `numbers[0] = 5`: the target is more than a name.
	if p.current.Type == lexer.ASSIGN {
		switch expression.(type) {
		case *ast.IndexExpression, *ast.FieldExpression:
			return p.parseAssign(expression)
		}
		p.fail(expression.NodeRange(), "can't store a value here",
			"the left side of = must be a name (age = 10), a position (numbers[0] = 5) or data (hero.health = 90)")
		return nil
	}
	if !p.checkLineDoesSomething(expression) {
		return nil
	}
	return &ast.ExpressionStatement{Range: expression.NodeRange(), Expression: expression}
}

// parseAssign parses the ` = value` part of an assignment. current is the =.
func (p *Parser) parseAssign(target ast.Expression) ast.Statement {
	p.advance() // the =
	value := p.parseValueOrBareCall()
	if value == nil {
		return nil
	}
	return &ast.AssignStatement{
		Range:  ast.Range{Start: target.NodeRange().Start, End: value.NodeRange().End},
		Target: target,
		Value:  value,
	}
}

// parseIf parses `if condition { ... }`, with any number of `else if`s and
// an optional `else { ... }`.
func (p *Parser) parseIf() ast.Statement {
	start := p.current.Start
	p.advance() // the if

	condition := p.parseExpression(LOWEST)
	if condition == nil {
		return nil
	}
	if !p.expectBlockAfter("if", condition) {
		return nil
	}
	then := p.parseBlock()
	if then == nil {
		return nil
	}
	statement := &ast.IfStatement{
		Range:     ast.Range{Start: start, End: then.End},
		Condition: condition,
		Then:      then,
	}

	// `else` may also start the next line (design.md §6).
	if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.ELSE {
		p.advance()
	}
	if p.current.Type != lexer.ELSE {
		return statement
	}
	p.advance() // the else

	if p.current.Type == lexer.IF {
		elseIf := p.parseIf()
		if elseIf == nil {
			return nil
		}
		statement.Else = elseIf
		statement.End = elseIf.NodeRange().End
		return statement
	}

	if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.LBRACE {
		p.advance()
	}
	if p.current.Type != lexer.LBRACE {
		p.failUnexpected("'{' or 'if' after else")
		return nil
	}
	elseBlock := p.parseBlock()
	if elseBlock == nil {
		return nil
	}
	statement.Else = elseBlock
	statement.End = elseBlock.End
	return statement
}

// expectBlockAfter checks that a { comes after a condition, like in
// `if age > 18 {`. A { on the next line is fine too. When it's missing, it
// explains the usual reasons.
func (p *Parser) expectBlockAfter(keyword string, condition ast.Expression) bool {
	if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.LBRACE {
		p.advance()
	}
	if p.current.Type == lexer.LBRACE {
		return true
	}

	switch {
	case p.current.Type == lexer.ASSIGN:
		p.fail(tokenRange(p.current), "a single = stores a value, it doesn't compare",
			fmt.Sprintf("to compare, use ==: %s %s == ...", keyword, condition))
	case isName(condition) && startsExpression(p.current.Type):
		// `if list_has numbers, 5 {`: a call without parens isn't allowed here.
		name := condition.(*ast.Identifier).Name
		p.fail(condition.NodeRange(), fmt.Sprintf("to use '%s' here, it needs parens", name),
			fmt.Sprintf("write %s(...)", name))
	default:
		p.fail(tokenRange(p.current),
			fmt.Sprintf("expected '{' after the %s condition, but found %s", keyword, describe(p.current)),
			fmt.Sprintf("the code to run goes in a block: %s condition { ... }", keyword))
	}
	return false
}

// parseBlock parses `{ ... }`. current must be the {.
func (p *Parser) parseBlock() *ast.Block {
	openBrace := p.current
	p.advance()

	p.blockDepth++
	statements := p.parseStatements()
	p.blockDepth--

	if p.current.Type != lexer.RBRACE {
		p.fail(tokenRange(openBrace), "this { is never closed", "add a } where the block ends")
		return nil
	}
	closeBrace := p.current
	p.advance()
	return &ast.Block{Range: ast.Range{Start: openBrace.Start, End: closeBrace.End}, Statements: statements}
}

func isName(expression ast.Expression) bool {
	_, is := expression.(*ast.Identifier)
	return is
}

// nextIsBareListOrDict spots a list or dictionary given to a call without
// parens (design.md §8):
//
//	cmd_print [1, 2]     a call: there's a space before the [
//	numbers[0] = 5       a position: no space
//	cmd_print {"a": 1}   a call: a line can't start with name { otherwise
func (p *Parser) nextIsBareListOrDict() bool {
	switch p.next.Type {
	case lexer.LBRACKET:
		return p.next.Start.Offset > p.current.End.Offset
	case lexer.LBRACE:
		return true
	}
	return false
}

// parseValueOrBareCall parses a value, where a call without parens is also
// allowed: at the start of a statement or right after = (design.md §7).
// `cmd_print "hi"`: a name followed by a value on the same line is a call.
func (p *Parser) parseValueOrBareCall() ast.Expression {
	if p.atPseudocode() { // `sorted = sort numbers` is not a call to sort
		return p.parseExpression(LOWEST)
	}
	return p.parseBareCall(LOWEST)
}

// parseBareCall parses a call without parens if one starts here, and
// otherwise an expression (binding tighter than precedence). The function
// can be a name (`cmd_print "hi"`) or a module's function
// (`my_tools.draw_board 8`): for that, the dotted name is read first, and a
// value right after it on the line makes it a call.
func (p *Parser) parseBareCall(precedence int) ast.Expression {
	if p.current.Type == lexer.IDENT && (startsExpression(p.next.Type) || p.nextIsBareListOrDict()) {
		name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
		p.advance()
		return asExpression(p.parseCallWithoutParens(name))
	}
	if p.current.Type == lexer.IDENT && p.next.Type == lexer.DOT {
		// Only the dotted name (my_tools.draw_board), so that what comes
		// next decides: a value makes it a call, anything else carries on.
		var left ast.Expression = &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
		p.advance()
		for p.current.Type == lexer.DOT {
			if left = p.parseFieldAccess(left); left == nil {
				return nil
			}
		}
		if p.startsArgumentAfter(left.NodeRange().End) {
			return asExpression(p.parseCallWithoutParens(left))
		}
		return p.continueExpression(left, precedence)
	}
	return p.parseExpression(precedence)
}

// startsArgumentAfter says whether current starts a value given to a call
// without parens, right after end: like nextIsBareListOrDict, for current.
func (p *Parser) startsArgumentAfter(end lexer.Position) bool {
	switch p.current.Type {
	case lexer.LBRACKET:
		return p.current.Start.Offset > end.Offset
	case lexer.LBRACE:
		return true
	}
	return startsExpression(p.current.Type)
}

// asExpression turns a call into an Expression, keeping nil as nil: a nil
// *CallExpression inside an ast.Expression isn't == nil in Go, and callers
// would think it worked.
func asExpression(call *ast.CallExpression) ast.Expression {
	if call == nil {
		return nil
	}
	return call
}

// checkLineDoesSomething rejects lines like `count + 1` that work out a
// value and throw it away (design.md §3). A bare name is let through: the
// interpreter gives a better message once it knows what the name is.
func (p *Parser) checkLineDoesSomething(expression ast.Expression) bool {
	if p.interactive && p.blockDepth == 0 {
		// The REPL shows the value of a line like `math_abs(-2) * 3`. But
		// `cmd_print (3 + 2) * 3`, with a space before the (, was meant as a
		// call without parens: say it isn't allowed, and run nothing.
		if call := firstCall(expression); call != nil && p.spaceBeforeParen(call) {
			return !p.failLeftOverAfterCall(call, expression)
		}
		return true
	}
	switch e := expression.(type) {
	case *ast.CallExpression, *ast.Identifier, *ast.AttemptExpression:
		return true
	case *ast.EachExpression:
		// `sort numbers` on its own: maybe list_sort (in place) was meant.
		hint := "it makes something new; keep it with a name: result = ..."
		if e.Kind == "sort" {
			hint = "sort makes a new list; keep it (sorted = sort ...), or sort the list itself with list_sort"
		}
		p.fail(e.Range, "this line works out a value, but doesn't do anything with it", hint)
		return false
	case *ast.InfixExpression:
		// `cmd_print -5` reads as "cmd_print minus 5" (design.md §7), so
		// explain how to pass a negative number.
		// The fixes below are shown with the code as it was written:
		// `cmd_print -x * 2` gets the hint `write cmd_print(-x * 2)`.
		if name, isName := e.Left.(*ast.Identifier); isName && e.Operator == "-" {
			rest := strings.TrimSpace(p.lexer.Text(name.End.Offset, e.End.Offset))
			p.fail(e.Range, fmt.Sprintf("this is read as %s minus %s, not as a call", name.Name,
				strings.TrimSpace(strings.TrimPrefix(rest, "-"))),
				fmt.Sprintf("if %s is a function, give it the value with parens: write %s(%s)", name.Name, name.Name, rest))
			return false
		}
		// `cmd_print (1 + 2) * 3` is `cmd_print(1 + 2) * 3`: spaces don't
		// matter, so `cmd_print (` starts a call with parens (design.md §7),
		// and the `* 3` is left over. That isn't allowed: say how to write it.
	}
	// The same for cmd_print (x)["name"], cmd_print (x).name == "", ...
	if call := firstCall(expression); call != nil && p.failLeftOverAfterCall(call, expression) {
		return false
	}
	p.fail(expression.NodeRange(), "this line works out a value, but doesn't do anything with it",
		"to show it, write cmd_print in front. To keep it, give it a name: result = ...")
	return false
}

// parseCallWithoutParens parses the values after the function in a call
// without parens: `cmd_print "a", "b"`. The function has been read already.
func (p *Parser) parseCallWithoutParens(function ast.Expression) *ast.CallExpression {
	call := &ast.CallExpression{Function: function}
	call.Start = function.NodeRange().Start

	// `window_open with title = "Game"`: with may come first, and then every
	// value must have a name. The values may start on the next line.
	if p.current.Type == lexer.WITH {
		call.UsesWith = true
		p.advance()
		p.skipNewlines()
	}

	for {
		argumentEnd, argument := p.parseArgument(call)
		if argument == nil {
			return nil
		}
		call.End = argumentEnd

		if p.current.Type == lexer.COMMA {
			p.advance()
			p.skipNewlines() // a call can continue on the next line after a comma
			continue
		}
		// else, then and handle end it too: `attempt program_run "ls" else null`.
		if p.atEndOfStatement() || p.atEndOfBlock() || p.current.Type == lexer.ELSE || p.current.Type == lexer.HANDLE || p.atThen() {
			return call
		}

		// `cmd_print list_size numbers`: another call without parens inside
		// this one. Not allowed, because it's unclear which values belong to
		// which function.
		switch argument.(type) {
		case *ast.Identifier, *ast.FieldExpression: // list_size, or my_tools.size
			if startsExpression(p.current.Type) {
				p.fail(argument.NodeRange(),
					fmt.Sprintf("to use '%s' inside another call, it needs parens", argument),
					fmt.Sprintf("write %s(...)", argument))
				return nil
			}
		}
		p.failUnexpected("',' or the end of the line")
		return nil
	}
}

// --- Expressions ---

func (p *Parser) parseExpression(precedence int) ast.Expression {
	return p.continueExpression(p.parsePrefix(), precedence)
}

// continueExpression goes on from left: the operators, calls, positions and
// .fields after it, as long as they bind tighter than precedence.
func (p *Parser) continueExpression(left ast.Expression, precedence int) ast.Expression {
	for left != nil && precedence < precedenceOf(p.current.Type) {
		switch p.current.Type {
		case lexer.LPAREN:
			left = p.parseCallWithParens(left)
		case lexer.LBRACKET:
			left = p.parseIndex(left)
		case lexer.DOT:
			left = p.parseFieldAccess(left)
		default:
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
		// `1 < x < 10` would compare true/false with 10. Read the rest, so
		// the hint can show the whole fix: `1 < x and x < 10`.
		second := p.current
		p.advance()
		hint := "compare one pair of values at a time, and join them with and"
		if third := p.parseExpression(COMPARE); third != nil {
			hint = fmt.Sprintf("write %s %s %s and %s %s %s",
				left, operator.Literal, right, right, second.Literal, third)
		}
		p.fail(tokenRange(second), "can't compare twice in a row", hint)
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
		if p.atPseudocode() {
			return p.parseEach()
		}
		p.advance()
		return &ast.Identifier{Range: tokenRange(token), Name: token.Literal}
	case lexer.TRUE, lexer.FALSE:
		p.advance()
		return &ast.BooleanLiteral{Range: tokenRange(token), Value: token.Type == lexer.TRUE}
	case lexer.NULL:
		p.advance()
		return &ast.NullLiteral{Range: tokenRange(token)}
	case lexer.MINUS, lexer.NOT:
		p.advance()
		precedence := PREFIX
		if token.Type == lexer.NOT {
			precedence = NOT
		}
		right := p.parseExpression(precedence)
		if right == nil {
			return nil
		}
		return &ast.PrefixExpression{
			Range:    ast.Range{Start: token.Start, End: right.NodeRange().End},
			Operator: token.Literal,
			Right:    right,
		}
	case lexer.LPAREN:
		return p.parseGroup()
	case lexer.LBRACKET:
		return p.parseList()
	case lexer.LBRACE:
		return p.parseDict()
	case lexer.MAKE:
		return p.parseMake()
	case lexer.ATTEMPT:
		return p.parseAttempt()
	}
	p.failUnexpected("a value")
	return nil
}

// parseGroup parses `(1 + 2)`. The parens only change the grouping, so no
// node is made for them. It also spots a function without a name,
// `(a, b) -> a + b`: that starts like a group, and the -> after the ) says
// which it is.
func (p *Parser) parseGroup() ast.Expression {
	openParen := p.current
	p.advance()
	if p.current.Type == lexer.RPAREN && p.next.Type == lexer.ARROW {
		p.advance() // the ), of `() -> ...`
		return p.parseFunctionLiteral(openParen, nil)
	}

	var items []ast.Expression
	for {
		item := p.parseExpression(LOWEST)
		if item == nil {
			return nil
		}
		items = append(items, item)
		if p.current.Type != lexer.COMMA {
			break
		}
		p.advance()
	}

	switch p.current.Type {
	case lexer.RPAREN:
		closeParen := p.current
		p.advance()
		if p.current.Type == lexer.ARROW {
			return p.parseFunctionLiteral(openParen, items)
		}
		if len(items) > 1 {
			p.fail(ast.Range{Start: openParen.Start, End: closeParen.End}, "( ) groups one value, but here are several",
				"for a function without a name, add -> after the ): (a, b) -> a + b")
			return nil
		}
		return items[0]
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
	call := &ast.CallExpression{Function: function, UsesParens: true}
	call.Start = function.NodeRange().Start

	for p.current.Type != lexer.RPAREN {
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(openParen), "this ( is never closed", "add a ) where the call ends")
			return nil
		}
		if _, argument := p.parseArgument(call); argument == nil {
			return nil
		}

		if p.current.Type == lexer.COMMA {
			p.advance()
			continue
		}
		if p.current.Type != lexer.RPAREN && p.current.Type != lexer.EOF {
			p.failUnexpected("',' or ')'")
			return nil
		}
	}

	call.End = p.current.End
	p.advance() // the )
	return call
}

// parseArgument parses one value given to a call, either plain (`5`) or
// named (`times = 5`), and adds it to the call. It returns where the
// argument ends and its value (nil after an error).
func (p *Parser) parseArgument(call *ast.CallExpression) (lexer.Position, ast.Expression) {
	if p.current.Type == lexer.IDENT && p.next.Type == lexer.ASSIGN {
		name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
		p.advance() // the name
		p.advance() // the =
		value := p.parseExpression(LOWEST)
		if value == nil {
			return lexer.Position{}, nil
		}
		call.Named = append(call.Named, &ast.NamedArgument{Name: name, Value: value})
		return value.NodeRange().End, value
	}

	start := p.current
	value := p.parseExpression(LOWEST)
	if value == nil {
		return lexer.Position{}, nil
	}
	// Plain values come first (design.md §7 rule 2): in `f(a = 1, 2)` it's
	// unclear which parameter the 2 is for.
	if len(call.Named) > 0 || call.UsesWith {
		hint := "put the values without names first, or give this one a name too: name = value"
		if call.UsesWith && len(call.Named) == 0 {
			hint = "after with, give each value its name: name = value"
		}
		p.fail(ast.Range{Start: start.Start, End: value.NodeRange().End},
			"a value without a name can't come after named ones", hint)
		return lexer.Position{}, nil
	}
	call.Arguments = append(call.Arguments, value)
	return value.NodeRange().End, value
}

func precedenceOf(t lexer.TokenType) int {
	switch t {
	case lexer.LPAREN, lexer.LBRACKET, lexer.DOT:
		return CALL
	case lexer.CARET:
		return POWER
	case lexer.STAR, lexer.SLASH, lexer.DOUBLE_SLASH, lexer.PERCENT:
		return PRODUCT
	case lexer.PLUS, lexer.MINUS:
		return SUM
	case lexer.EQUAL, lexer.NOT_EQUAL, lexer.LESS, lexer.GREATER, lexer.LESS_EQUAL, lexer.GREATER_EQUAL:
		return COMPARE
	case lexer.AND:
		return AND
	case lexer.OR:
		return OR
	}
	return LOWEST
}

// startsExpression says whether a token can be the start of a value. Used to
// spot calls without parens. MINUS is left out on purpose: `x - 5` is a
// subtraction, not a call (design.md §7). LPAREN too: `name(` is always a
// call with parens.
func startsExpression(t lexer.TokenType) bool {
	switch t {
	case lexer.NUMBER, lexer.STRING, lexer.STRING_START, lexer.IDENT, lexer.TRUE, lexer.FALSE, lexer.NULL, lexer.NOT,
		lexer.WITH,    // `add with a = 1`
		lexer.MAKE,    // `list_add team, make Player`
		lexer.ATTEMPT: // `cmd_print attempt f() else 0`
		return true
	}
	return false
}

// --- Moving through tokens ---

// advance moves to the next token. Comments are set aside and ILLEGAL tokens
// become errors right here, so the rest of the parser never sees either.
func (p *Parser) advance() {
	p.current = p.next
	p.next = p.afterNext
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
		p.afterNext = token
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

// atEndOfBlock says whether current is the } that ends the block we're in.
func (p *Parser) atEndOfBlock() bool {
	return p.current.Type == lexer.RBRACE && p.blockDepth > 0
}

// skipToEndOfStatement skips a broken statement, including any { } blocks
// it has (a broken `if` skips its whole block). It stops at the end of the
// line, or at the } that ends the block we're in.
func (p *Parser) skipToEndOfStatement() {
	depth := 0 // blocks opened while skipping
	for p.current.Type != lexer.EOF {
		switch p.current.Type {
		case lexer.NEWLINE, lexer.SEMICOLON:
			if depth == 0 {
				return
			}
		case lexer.LBRACE:
			depth++
		case lexer.RBRACE:
			if depth == 0 && p.blockDepth > 0 {
				return
			}
			if depth > 0 {
				depth--
			}
		}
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
	if lexer.IsKeyword(token.Type) {
		return "the keyword '" + token.Literal + "'"
	}
	return "'" + token.Literal + "'"
}

func tokenRange(token lexer.Token) ast.Range {
	return ast.Range{Start: token.Start, End: token.End}
}

// atHelp says whether the statement is `help` or `help name`. help is a
// contextual word (design.md §10): `help = 5` and `help(x)` still treat it
// as a name.
func (p *Parser) atHelp() bool {
	if p.current.Type != lexer.IDENT || p.current.Literal != "help" {
		return false
	}
	switch {
	case p.next.Type == lexer.NEWLINE, p.next.Type == lexer.EOF, p.next.Type == lexer.SEMICOLON, p.next.Type == lexer.RBRACE:
		return true
	case p.next.Type == lexer.IDENT && p.afterNext.Type == lexer.DOT:
		return true // help my_tools.draw_board
	case p.next.Type == lexer.IDENT, p.next.Type == lexer.STRING, lexer.IsKeyword(p.next.Type):
		switch p.afterNext.Type {
		case lexer.NEWLINE, lexer.EOF, lexer.SEMICOLON, lexer.RBRACE:
			return true
		}
	}
	return false
}

func (p *Parser) parseHelp() ast.Statement {
	statement := &ast.HelpStatement{Range: tokenRange(p.current)}
	p.advance() // the help
	if !p.atEndOfStatement() && !p.atEndOfBlock() {
		statement.Topic = p.current.Literal
		statement.End = p.current.End
		p.advance()
		for p.current.Type == lexer.DOT && p.next.Type == lexer.IDENT { // help my_tools.draw_board
			statement.Topic += "." + p.next.Literal
			statement.End = p.next.End
			p.advance()
			p.advance()
		}
	}
	return statement
}

func isNameOrField(e ast.Expression) bool {
	switch e.(type) {
	case *ast.Identifier, *ast.FieldExpression:
		return true
	}
	return false
}

// failLeftOverAfterCall reports a line like `cmd_print (1 + 2) * 3`, where
// left is a call with parens and line has more after it. Spaces don't
// matter, so `cmd_print (` starts a call with parens (design.md §7), and the
// `* 3` (or `[0]`, or `.name`) is left over. That isn't allowed: say how to
// write it, with the code as it was written.
func (p *Parser) failLeftOverAfterCall(left ast.Expression, line ast.Expression) bool {
	call, isCall := left.(*ast.CallExpression)
	if !isCall || !call.UsesParens || !isNameOrField(call.Function) {
		return false
	}
	name := call.Function.String()
	end := line.NodeRange().End.Offset
	whole := strings.TrimSpace(p.lexer.Text(call.Function.NodeRange().End.Offset, end))
	leftOver := strings.TrimSpace(p.lexer.Text(call.End.Offset, end))
	p.fail(line.NodeRange(), fmt.Sprintf("%s(...) is a whole call already, so the %s after it is left over", name, leftOver),
		fmt.Sprintf("to give %s all of it, put it all in the call's parens: write %s(%s)", name, name, whole))
	return true
}

// spaceBeforeParen says whether a call was written with a space between the
// function and its (: `cmd_print (3)` rather than `cmd_print(3)`. It means
// the same, but in the REPL it tells a call without parens that went wrong
// from a value to show.
func (p *Parser) spaceBeforeParen(call *ast.CallExpression) bool {
	if !call.UsesParens {
		return false
	}
	end := call.Function.NodeRange().End.Offset
	return p.lexer.Text(end, end+1) == " " || p.lexer.Text(end, end+1) == "\t"
}

// firstCall finds the call a line starts with, under what comes after it:
// in `cmd_print (x).name == ""` it's cmd_print (x). nil if the line doesn't
// start with a call.
func firstCall(expression ast.Expression) *ast.CallExpression {
	for {
		switch e := expression.(type) {
		case *ast.CallExpression:
			return e
		case *ast.InfixExpression:
			expression = e.Left
		case *ast.IndexExpression:
			expression = e.Left
		case *ast.FieldExpression:
			expression = e.Left
		default:
			return nil
		}
	}
}
