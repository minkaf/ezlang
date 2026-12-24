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
	if p.current.Type == lexer.IDENT && p.current.Literal == "can_fail" {
		statement.CanFail = true
		p.advance()
	}
	p.functions = append(p.functions, function{name: name.Name, canFail: statement.CanFail})
	defer func() { p.functions = p.functions[:len(p.functions)-1] }()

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
		parameter := p.parseParameter("parameter", seen,
			"parameters are names, for example: define greet(name aka person_name, times = 1)")
		if parameter == nil {
			return nil, false
		}
		if parameter.Default == nil && len(parameters) > 0 && parameters[len(parameters)-1].Default != nil {
			// define f(a = 1, b): f(5) can't tell whether 5 is a or b.
			p.fail(parameter.Name.Range,
				fmt.Sprintf("'%s' has no default, so it can't come after a parameter that has one", parameter.Name.Name),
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

// parseParameter parses one `name aka other_name = default`: a parameter of
// a define, or a field of a data_group (what says which, for messages). seen
// holds the names used so far, so none is used twice.
func (p *Parser) parseParameter(what string, seen map[string]bool, example string) *ast.Parameter {
	name := p.expectName("a "+what+" name", example)
	if name == nil {
		return nil
	}
	parameter := &ast.Parameter{Name: name}
	// `name aka person_name`: other names for the same thing.
	for p.current.Type == lexer.AKA {
		p.advance()
		alias := p.expectName("another name after aka", "for example: name aka person_name")
		if alias == nil {
			return nil
		}
		parameter.Aliases = append(parameter.Aliases, alias)
	}
	for _, n := range append([]*ast.Identifier{name}, parameter.Aliases...) {
		if seen[n.Name] {
			p.fail(n.Range, fmt.Sprintf("the %s name '%s' appears twice", what, n.Name), "give each "+what+" its own name")
			return nil
		}
		seen[n.Name] = true
	}
	if p.current.Type == lexer.ASSIGN {
		p.advance()
		if parameter.Default = p.parseExpression(LOWEST); parameter.Default == nil {
			return nil
		}
	}
	return parameter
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

// parseAttributes parses `@alias` lines and the define they belong to:
//
//	@alias greet_person, say_hi
//	@alias say_hello
//	define greet(name) { ... }
//
// The aliases are other names for the same function (design.md §7).
func (p *Parser) parseAttributes() ast.Statement {
	start := p.current.Start
	var aliases []*ast.Identifier

	for p.current.Type == lexer.AT {
		p.advance() // the @
		if p.current.Type != lexer.IDENT || p.current.Literal != "alias" {
			p.failWithHint(fmt.Sprintf("unknown attribute: expected alias after @, but found %s", describe(p.current)),
				"the only attribute so far is @alias, for other names of a function: @alias say_hi")
			return nil
		}
		p.advance() // the alias
		for {
			alias := p.expectName("a name after @alias", "for example: @alias say_hi, greet_person")
			if alias == nil {
				return nil
			}
			aliases = append(aliases, alias)
			if p.current.Type != lexer.COMMA {
				break
			}
			p.advance()
		}
		if !p.atEndOfStatement() {
			p.failUnexpected("',' or the end of the line")
			return nil
		}
		p.skipNewlines()
	}

	if p.current.Type != lexer.DEFINE {
		p.failWithHint(fmt.Sprintf("@alias must be right above a define, but found %s", describe(p.current)),
			"put the @alias line just above the define it's for")
		return nil
	}
	statement := p.parseDefine()
	if statement == nil {
		return nil
	}
	define := statement.(*ast.DefineStatement)
	define.Aliases = aliases
	define.Start = start
	return define
}
