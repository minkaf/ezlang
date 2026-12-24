package parser

import (
	"fmt"

	"ezlang/ast"
	"ezlang/lexer"
)

// Failures (design.md §12): `can_fail`, `fail`, `attempt`.

// function is one function being parsed, for the rules about fail and
// attempt: fail only works in a function that can_fail, and a plain attempt
// (passing a failure on) only in one that can_fail, or at the top level.
type function struct {
	name      string
	canFail   bool
	isLiteral bool // a (p) -> function, which has no name and can't be can_fail
}

// insideFunction says whether we're in a function, and gives the innermost.
func (p *Parser) insideFunction() (function, bool) {
	if len(p.functions) == 0 {
		return function{}, false
	}
	return p.functions[len(p.functions)-1], true
}

func (p *Parser) parseFail() ast.Statement {
	token := p.current
	p.advance()

	current, inFunction := p.insideFunction()
	switch {
	case !inFunction:
		p.fail(tokenRange(token), "fail only works inside a define that can_fail",
			`for example: define read_age(text) can_fail { fail "not a number" }`)
		return nil
	case !current.canFail:
		p.fail(tokenRange(token), fmt.Sprintf("fail only works in a function that can_fail, and %s can't", current.name),
			fmt.Sprintf("add can_fail to it: define %s(...) can_fail { ... }", current.name))
		return nil
	}

	message := p.parseExpression(LOWEST)
	if message == nil {
		return nil
	}
	return &ast.FailStatement{Range: ast.Range{Start: token.Start, End: message.NodeRange().End}, Message: message}
}

// parseAttempt parses `attempt f(x)`, with `else value` or
// `handle problem { ... }` after it, or nothing.
func (p *Parser) parseAttempt() ast.Expression {
	token := p.current
	p.advance() // the attempt

	// Like after =, a call without parens is fine: `attempt program_run "ls"`.
	// It stops at else and handle. Otherwise it binds tighter than any
	// operator, so `attempt f() + 1` is (attempt f()) + 1.
	operand := p.parseBareCall(PREFIX)
	if operand == nil {
		return nil
	}
	call, isCall := operand.(*ast.CallExpression)
	if !isCall {
		p.fail(operand.NodeRange(), "attempt needs a call to a function that can fail",
			"attempt goes right before a call: attempt read_age(answer)")
		return nil
	}
	call.Attempted = true
	attempt := &ast.AttemptExpression{Range: ast.Range{Start: token.Start, End: call.End}, Call: call}

	// `then { ... }`: what to do when it worked. `then` is a contextual word:
	// a keyword only here, right after the call (design.md §12).
	if p.current.Type == lexer.IDENT && p.current.Literal == "then" {
		p.advance()
		if !p.expectBrace("then") {
			return nil
		}
		if attempt.Then = p.parseBlock(); attempt.Then == nil {
			return nil
		}
		attempt.End = attempt.Then.End
		// A handle may follow, on the same line as the } or the next.
		if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.HANDLE {
			p.advance()
		}
		if p.current.Type == lexer.ELSE {
			p.failWithHint("after then { ... }, use handle for the failure, not else",
				"write: attempt ... then { ... } handle problem { ... }")
			return nil
		}
	}

	switch p.current.Type {
	case lexer.ELSE:
		p.advance()
		if attempt.Else = p.parseExpression(LOWEST); attempt.Else == nil {
			return nil
		}
		attempt.End = attempt.Else.NodeRange().End
		return attempt

	case lexer.HANDLE:
		p.advance()
		example := "for example: attempt read_age(x) handle problem { cmd_print problem.message }"
		if attempt.ProblemName = p.expectName("a name for the problem after handle", example); attempt.ProblemName == nil {
			return nil
		}
		if !p.expectBrace("handle") {
			return nil
		}
		if attempt.Handler = p.parseBlock(); attempt.Handler == nil {
			return nil
		}
		attempt.End = attempt.Handler.End
		return attempt
	}

	// A plain attempt passes the failure on, so the function it's in must
	// admit it can fail too (design.md §12 rule 3). At the top level an
	// unhandled failure stops the program, which is fine.
	if current, inFunction := p.insideFunction(); inFunction && !current.canFail {
		if current.isLiteral {
			p.fail(attempt.Range, "this attempt passes a failure on, but a (...) -> function can't fail",
				"handle it here: attempt ... else value")
			return nil
		}
		p.fail(attempt.Range,
			fmt.Sprintf("this attempt passes a failure on, so %s must be can_fail too", current.name),
			fmt.Sprintf("handle it here (attempt ... else value), or add can_fail: define %s(...) can_fail { ... }", current.name))
		return nil
	}
	return attempt
}

// atThen says whether current is the contextual word `then` starting a
// block: `attempt save x then { ... }`.
func (p *Parser) atThen() bool {
	return p.current.Type == lexer.IDENT && p.current.Literal == "then" && p.next.Type == lexer.LBRACE
}
