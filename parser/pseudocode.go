package parser

import (
	"fmt"

	"ezlang/ast"
	"ezlang/lexer"
)

// The pseudocode expressions (design.md §9). Their words are contextual
// (design.md §11): `keep`, `max`, `sort`... are only special here, so a
// variable can still be called max.
//
//	keep each p in people where p.age >= 18
//	transform each n in numbers into n * 2
//	find each p in people where p.name == "Ana"
//	sort each p in people by p.name        sort numbers
//	max of each p in people by p.age       max of numbers   (also min, sum)

// atPseudocode says whether current starts one of the pseudocode expressions.
func (p *Parser) atPseudocode() bool {
	if p.current.Type != lexer.IDENT {
		return false
	}
	switch p.current.Literal {
	case "keep", "transform", "find":
		return p.next.Type == lexer.EACH
	case "sort":
		return p.next.Type == lexer.EACH || startsExpression(p.next.Type) || p.nextIsBareListOrDict()
	case "max", "min", "sum":
		return p.next.Type == lexer.IDENT && p.next.Literal == "of"
	}
	return false
}

func (p *Parser) parseEach() ast.Expression {
	start := p.current
	kind := start.Literal
	p.advance() // keep, transform, find, sort, max, min or sum
	of := ""
	if kind == "max" || kind == "min" || kind == "sum" {
		p.advance() // the of
		of = " of"
	}

	e := &ast.EachExpression{Kind: kind}
	e.Start = start.Start

	if p.current.Type != lexer.EACH {
		// The short form: `max of numbers`, `sort numbers`. It binds tightly,
		// so `sum of numbers + 1` is (sum of numbers) + 1.
		if e.Collection = p.parseExpression(PREFIX); e.Collection == nil {
			return nil
		}
		e.End = e.Collection.NodeRange().End
		return e
	}
	p.advance() // the each

	example := fmt.Sprintf("write %s%s each item in things %s ...", kind, of, e.ClauseWord())
	if e.Item = p.expectName("a name for each item", example); e.Item == nil {
		return nil
	}
	if p.current.Type != lexer.IN {
		p.failWithHint(fmt.Sprintf("expected 'in', but found %s", describe(p.current)), example)
		return nil
	}
	p.advance()
	if e.Collection = p.parseExpression(LOWEST); e.Collection == nil {
		return nil
	}
	if !p.expectWord(e.ClauseWord(), example) {
		return nil
	}
	if e.Clause = p.parseExpression(LOWEST); e.Clause == nil {
		return nil
	}
	e.End = e.Clause.NodeRange().End
	return e
}

// parseFunctionLiteral parses the rest of `(p) -> p.age >= 18`, after the ).
// names are what was inside the parens; current is the ->.
func (p *Parser) parseFunctionLiteral(open lexer.Token, names []ast.Expression) ast.Expression {
	define := &ast.DefineStatement{
		Name: &ast.Identifier{Range: tokenRange(open), Name: fmt.Sprintf("the function on line %d", open.Start.Line)},
	}
	seen := map[string]bool{}
	for _, n := range names {
		name, isName := n.(*ast.Identifier)
		if !isName {
			p.fail(n.NodeRange(), "the parameters of a (...) -> function must be names",
				"for example: (person) -> person.age >= 18")
			return nil
		}
		if seen[name.Name] {
			p.fail(name.Range, fmt.Sprintf("the parameter name '%s' appears twice", name.Name), "give each parameter its own name")
			return nil
		}
		seen[name.Name] = true
		define.Parameters = append(define.Parameters, &ast.Parameter{Name: name})
	}

	// A (p) -> function can't be can_fail, so a plain attempt in it is caught.
	p.functions = append(p.functions, function{isLiteral: true})
	defer func() { p.functions = p.functions[:len(p.functions)-1] }()

	p.advance() // the ->
	if define.Arrow = p.parseExpression(LOWEST); define.Arrow == nil {
		return nil
	}
	define.Range = ast.Range{Start: open.Start, End: define.Arrow.NodeRange().End}
	return &ast.FunctionLiteral{Range: define.Range, Define: define}
}
