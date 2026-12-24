package parser

import (
	"fmt"

	"ezlang/ast"
	"ezlang/lexer"
)

// parseList parses `[1, 2, 3]`. Newlines inside [ ] are just space (the
// lexer skips them), so a list can be spread over several lines.
func (p *Parser) parseList() ast.Expression {
	open := p.current
	p.advance()

	list := &ast.ListLiteral{}
	list.Start = open.Start
	for p.current.Type != lexer.RBRACKET {
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(open), "this [ is never closed", "add a ] after the last item")
			return nil
		}
		item := p.parseExpression(LOWEST)
		if item == nil {
			return nil
		}
		list.Items = append(list.Items, item)
		if p.current.Type == lexer.COMMA {
			p.advance()
			continue
		}
		if p.current.Type != lexer.RBRACKET {
			p.failUnexpected("',' or ']'")
			return nil
		}
	}
	list.End = p.current.End
	p.advance() // the ]
	return list
}

// parseDict parses `{"Ana": 20, "Bo": 17}`. Inside { } newlines are real
// tokens (blocks use them), so they're skipped here by hand, which lets a
// dictionary be spread over several lines.
func (p *Parser) parseDict() ast.Expression {
	open := p.current
	p.advance()
	p.skipNewlines()

	dict := &ast.DictLiteral{}
	dict.Start = open.Start
	for p.current.Type != lexer.RBRACE {
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(open), "this { is never closed", "add a } after the last entry")
			return nil
		}
		key := p.parseExpression(LOWEST)
		if key == nil {
			return nil
		}
		if p.current.Type != lexer.COLON {
			p.failWithHint(fmt.Sprintf("expected ':' after the key, but found %s", describe(p.current)),
				`each entry is key: value, like {"Ana": 20}`)
			return nil
		}
		p.advance()
		p.skipNewlines()
		value := p.parseExpression(LOWEST)
		if value == nil {
			return nil
		}
		dict.Keys = append(dict.Keys, key)
		dict.Values = append(dict.Values, value)

		p.skipNewlines()
		if p.current.Type == lexer.COMMA {
			p.advance()
			p.skipNewlines()
			continue
		}
		if p.current.Type != lexer.RBRACE {
			p.failUnexpected("',' or '}'")
			return nil
		}
	}
	dict.End = p.current.End
	p.advance() // the }
	return dict
}

// parseIndex parses the `[0]` of `numbers[0]`. `name[` always means a
// position, like `name(` always means a call (design.md §8).
func (p *Parser) parseIndex(left ast.Expression) ast.Expression {
	open := p.current
	p.advance()
	index := p.parseExpression(LOWEST)
	if index == nil {
		return nil
	}

	switch p.current.Type {
	case lexer.RBRACKET:
		end := p.current.End
		p.advance()
		return &ast.IndexExpression{Range: ast.Range{Start: left.NodeRange().Start, End: end}, Left: left, Index: index}
	case lexer.COMMA:
		// `cmd_print [1, 2]` reads as "position [1, 2] of cmd_print".
		hint := "only one position goes in [ ]"
		if name, isName := left.(*ast.Identifier); isName {
			hint = fmt.Sprintf("if %s is a function, give it the list with parens: %s([...])", name.Name, name.Name)
		}
		p.fail(tokenRange(p.current), "a position in [ ] can't have a comma", hint)
	case lexer.EOF:
		p.fail(tokenRange(open), "this [ is never closed", "add a ] after the position")
	default:
		p.failUnexpected("']'")
	}
	return nil
}
