package parser

import (
	"fmt"

	"ezlang/ast"
	"ezlang/lexer"
)

// parseDefine parses a function definition (design.md §7):
//
//	define greet(name, times = 1) { ... }
//	define add(a, b) -> a + b
func (p *Parser) parseDefine() ast.Statement {
	start := p.current.Start
	p.advance() // the define

	name := p.expectName("the function's name after define", "for example: define greet(name) { ... }")
	if name == nil {
		return nil
	}
	if p.current.Type != lexer.LPAREN {
		p.failWithHint(fmt.Sprintf("expected '(' after %s, but found %s", name.Name, describe(p.current)),
			fmt.Sprintf("the parameters go in parens, even when there are none: define %s() { ... }", name.Name))
		return nil
	}
	parameters, ok := p.parseParameters()
	if !ok {
		return nil
	}

	statement := &ast.DefineStatement{Name: name, Parameters: parameters}
	statement.Start = start

	switch p.current.Type {
	case lexer.ARROW:
		p.advance()
		if statement.Arrow = p.parseValueOrBareCall(); statement.Arrow == nil {
			return nil
		}
		statement.End = statement.Arrow.NodeRange().End
		return statement
	case lexer.NEWLINE:
		if p.next.Type == lexer.LBRACE {
			p.advance() // the { may go on the next line
		}
	}
	if p.current.Type != lexer.LBRACE {
		p.failWithHint(fmt.Sprintf("expected '{' or '->' after define %s(...), but found %s", name.Name, describe(p.current)),
			fmt.Sprintf("write define %s(...) { ... }, or on one line: define %s(...) -> value", name.Name, name.Name))
		return nil
	}

	// A function body is a fresh start: loops around the define don't count
	// (a `stop` in the body can't stop them), and `output` is allowed.
	savedLoopDepth := p.loopDepth
	p.loopDepth = 0
	p.functionDepth++
	statement.Body = p.parseBlock()
	p.functionDepth--
	p.loopDepth = savedLoopDepth

	if statement.Body == nil {
		return nil
	}
	statement.End = statement.Body.End
	return statement
}

// parseParameters parses `(name, times = 1)`. current is the (.
func (p *Parser) parseParameters() ([]*ast.Parameter, bool) {
	openParen := p.current
	p.advance()

	var parameters []*ast.Parameter
	seen := map[string]bool{}
	for p.current.Type != lexer.RPAREN {
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(openParen), "this ( is never closed", "add a ) after the last parameter")
			return nil, false
		}
		name := p.expectName("a parameter name", "parameters are names, for example: define greet(name, times = 1)")
		if name == nil {
			return nil, false
		}
		if seen[name.Name] {
			p.fail(name.Range, fmt.Sprintf("the parameter '%s' appears twice", name.Name), "give each parameter its own name")
			return nil, false
		}
		seen[name.Name] = true

		parameter := &ast.Parameter{Name: name}
		if p.current.Type == lexer.ASSIGN {
			p.advance()
			if parameter.Default = p.parseExpression(LOWEST); parameter.Default == nil {
				return nil, false
			}
		} else if len(parameters) > 0 && parameters[len(parameters)-1].Default != nil {
			// define f(a = 1, b): f(5) can't tell whether 5 is a or b.
			p.fail(name.Range, fmt.Sprintf("'%s' has no default, so it can't come after a parameter that has one", name.Name),
				"put the parameters with defaults last")
			return nil, false
		}
		parameters = append(parameters, parameter)

		if p.current.Type == lexer.COMMA {
			p.advance()
			continue
		}
		if p.current.Type != lexer.RPAREN {
			p.failUnexpected("',' or ')'")
			return nil, false
		}
	}
	p.advance() // the )
	return parameters, true
}

// parseOutput parses `output value`, or a bare `output`.
func (p *Parser) parseOutput() ast.Statement {
	token := p.current
	p.advance()
	if p.functionDepth == 0 {
		p.fail(tokenRange(token), "output only works inside a define",
			"output gives a value back from a function: define double(x) { output x * 2 }")
		return nil
	}

	statement := &ast.OutputStatement{Range: tokenRange(token)}
	if p.atEndOfStatement() || p.atEndOfBlock() {
		return statement
	}
	// Like after =, a call without parens is fine here: `output list_size numbers`.
	if statement.Value = p.parseValueOrBareCall(); statement.Value == nil {
		return nil
	}
	statement.End = statement.Value.NodeRange().End
	return statement
}
