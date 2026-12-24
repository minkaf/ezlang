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

// parseDataGroup parses a data group (design.md §8):
//
//	data_group Player {
//	    name
//	    health = 100
//	    position_x aka x = 0
//	}
//
// Fields go one per line (or are separated by ; or ,).
func (p *Parser) parseDataGroup() ast.Statement {
	start := p.current.Start
	p.advance() // the data_group

	example := "for example: data_group Player { name; health = 100 }"
	name := p.expectName("a name for the data group", example)
	if name == nil {
		return nil
	}
	if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.LBRACE {
		p.advance()
	}
	if p.current.Type != lexer.LBRACE {
		p.failWithHint(fmt.Sprintf("expected '{' after data_group %s, but found %s", name.Name, describe(p.current)),
			"the names of the data go in { }, one per line")
		return nil
	}
	open := p.current
	p.advance()

	group := &ast.DataGroupStatement{Name: name}
	group.Start = start
	seen := map[string]bool{}
	for {
		for p.current.Type == lexer.NEWLINE || p.current.Type == lexer.SEMICOLON || p.current.Type == lexer.COMMA {
			p.advance()
		}
		if p.current.Type == lexer.RBRACE {
			break
		}
		if p.current.Type == lexer.EOF {
			p.fail(tokenRange(open), "this { is never closed", "add a } after the last name")
			return nil
		}
		field := p.parseParameter("data", seen, example)
		if field == nil {
			return nil
		}
		group.Fields = append(group.Fields, field)
		switch p.current.Type {
		case lexer.NEWLINE, lexer.SEMICOLON, lexer.COMMA, lexer.RBRACE:
		default:
			p.failUnexpected("the end of the line")
			return nil
		}
	}
	group.End = p.current.End
	p.advance() // the }
	return group
}

// parseMake parses `make Player`, or `make Player with name = "Ana", health = 30`.
// After a comma, the make goes on only if a `name =` follows (or a new
// line), so `[make P with a = 1, make P with a = 2]` is a list of two.
func (p *Parser) parseMake() ast.Expression {
	start := p.current.Start
	p.advance() // the make

	name := p.expectName("the name of a data group after make", `for example: make Player with name = "Ana"`)
	if name == nil {
		return nil
	}
	var group ast.Expression = name
	for p.current.Type == lexer.DOT { // a data group in a module: make my_tools.Point
		if group = p.parseFieldAccess(group); group == nil {
			return nil
		}
	}
	made := &ast.MakeExpression{Group: group}
	made.Start, made.End = start, group.NodeRange().End
	if p.current.Type != lexer.WITH {
		return made
	}
	p.advance()
	p.skipNewlines() // the values may start on the next line

	for {
		if p.current.Type != lexer.IDENT || p.next.Type != lexer.ASSIGN {
			p.failWithHint(fmt.Sprintf("expected a name = value after make %s with, but found %s", group, describe(p.current)),
				fmt.Sprintf(`give each value its name: make %s with name = "Ana"`, group))
			return nil
		}
		name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
		p.advance() // the name
		p.advance() // the =
		value := p.parseExpression(LOWEST)
		if value == nil {
			return nil
		}
		made.Fields = append(made.Fields, &ast.NamedArgument{Name: name, Value: value})
		made.End = value.NodeRange().End

		if p.current.Type != lexer.COMMA {
			return made
		}
		namedNext := p.next.Type == lexer.IDENT && p.afterNext.Type == lexer.ASSIGN
		if !namedNext && p.next.Type != lexer.NEWLINE {
			return made // the comma belongs to whatever the make is inside
		}
		p.advance()
		p.skipNewlines()
	}
}

// parseFieldAccess parses the `.health` of `hero.health`.
func (p *Parser) parseFieldAccess(left ast.Expression) ast.Expression {
	p.advance() // the .
	field := p.expectName("a name after the dot", "for example: hero.health")
	if field == nil {
		return nil
	}
	return &ast.FieldExpression{Range: ast.Range{Start: left.NodeRange().Start, End: field.End}, Left: left, Field: field}
}
