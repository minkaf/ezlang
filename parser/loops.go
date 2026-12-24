package parser

import (
	"fmt"

	"ezlang/ast"
	"ezlang/lexer"
)

// parseRepeat parses every loop form (design.md §6). They all start with
// `repeat`, and the word after it says which kind it is:
//
//	repeat 3 times { }                 repeat forever { }
//	repeat while x < 10 { }            repeat until done { }
//	repeat for n from 1 to 10 { }      repeat for n from 10 down to 1 by 2 { }
//	repeat for each x in things { }    repeat for each key, value in dict { }
//
// `times`, `from`, `to`, `down` and `by` are contextual words (design.md
// §11): plain names everywhere else, so `repeat times times` works when
// `times` is a variable.
func (p *Parser) parseRepeat() ast.Statement {
	start := p.current.Start
	p.advance() // the repeat

	switch p.current.Type {
	case lexer.FOREVER:
		p.advance()
		if !p.expectBrace("repeat forever") {
			return nil
		}
		body := p.parseLoopBody()
		if body == nil {
			return nil
		}
		return &ast.RepeatForever{Range: ast.Range{Start: start, End: body.End}, Body: body}

	case lexer.WHILE, lexer.UNTIL:
		until := p.current.Type == lexer.UNTIL
		keyword := "repeat " + p.current.Literal
		p.advance()
		condition := p.parseExpression(LOWEST)
		if condition == nil || !p.expectBlockAfter(keyword, condition) {
			return nil
		}
		body := p.parseLoopBody()
		if body == nil {
			return nil
		}
		return &ast.RepeatWhile{
			Range: ast.Range{Start: start, End: body.End}, Until: until, Condition: condition, Body: body,
		}

	case lexer.FOR:
		return p.parseRepeatFor(start)

	case lexer.NEWLINE, lexer.EOF, lexer.LBRACE:
		p.fail(tokenRange(p.current), "repeat needs to know how long to go on",
			"for example: repeat 3 times { ... }, repeat while x < 10 { ... }, or repeat forever { ... }")
		return nil
	}

	count := p.parseExpression(LOWEST)
	if count == nil || !p.expectWord("times", "write repeat N times { ... }") || !p.expectBrace("repeat ... times") {
		return nil
	}
	body := p.parseLoopBody()
	if body == nil {
		return nil
	}
	return &ast.RepeatTimes{Range: ast.Range{Start: start, End: body.End}, Count: count, Body: body}
}

// parseRepeatFor parses what comes after `repeat for`: either counting
// (`count from 1 to 10`) or going through something (`each x in things`).
func (p *Parser) parseRepeatFor(start lexer.Position) ast.Statement {
	p.advance() // the for
	if p.current.Type == lexer.EACH {
		return p.parseRepeatEach(start)
	}

	// `repeat for x in things` is a common slip: the each is missing.
	if p.current.Type == lexer.IDENT && p.next.Type == lexer.IN {
		p.fail(tokenRange(p.current), "to go through each item, the word each is needed",
			fmt.Sprintf("write repeat for each %s in ...", p.current.Literal))
		return nil
	}

	variable := p.expectName("a name for the counter", "for example: repeat for count from 1 to 10 { ... }")
	if variable == nil || !p.expectWord("from", fmt.Sprintf("write repeat for %s from 1 to 10 { ... }", variable.Name)) {
		return nil
	}
	loop := &ast.RepeatCount{Variable: variable}
	loop.Start = start

	if loop.From = p.parseExpression(LOWEST); loop.From == nil {
		return nil
	}
	if p.current.Type == lexer.IDENT && p.current.Literal == "down" {
		loop.Down = true
		p.advance()
	}
	if !p.expectWord("to", "write from 1 to 10, or from 10 down to 1") {
		return nil
	}
	if loop.To = p.parseExpression(LOWEST); loop.To == nil {
		return nil
	}
	if p.current.Type == lexer.IDENT && p.current.Literal == "by" {
		p.advance()
		if loop.By = p.parseExpression(LOWEST); loop.By == nil {
			return nil
		}
	}

	if !p.expectBrace("repeat for") {
		return nil
	}
	if loop.Body = p.parseLoopBody(); loop.Body == nil {
		return nil
	}
	loop.End = loop.Body.End
	return loop
}

// parseRepeatEach parses `each x in things { }` and `each key, value in dict { }`.
func (p *Parser) parseRepeatEach(start lexer.Position) ast.Statement {
	p.advance() // the each
	example := "for example: repeat for each item in things { ... }"

	loop := &ast.RepeatEach{}
	loop.Start = start
	if loop.Item = p.expectName("a name for each item", example); loop.Item == nil {
		return nil
	}
	if p.current.Type == lexer.COMMA {
		p.advance()
		loop.Key = loop.Item
		if loop.Item = p.expectName("a second name, for the value", "for example: repeat for each name, score in scores { ... }"); loop.Item == nil {
			return nil
		}
	}
	if p.current.Type != lexer.IN {
		p.failWithHint(fmt.Sprintf("expected 'in', but found %s", describe(p.current)), example)
		return nil
	}
	p.advance()

	if loop.Collection = p.parseExpression(LOWEST); loop.Collection == nil {
		return nil
	}
	if !p.expectBrace("repeat for each") {
		return nil
	}
	if loop.Body = p.parseLoopBody(); loop.Body == nil {
		return nil
	}
	loop.End = loop.Body.End
	return loop
}

// parseLoopBody parses a loop's { } block. Inside it, stop and skip are allowed.
func (p *Parser) parseLoopBody() *ast.Block {
	p.loopDepth++
	body := p.parseBlock()
	p.loopDepth--
	return body
}

func (p *Parser) parseStopOrSkip() ast.Statement {
	token := p.current
	p.advance()
	if p.loopDepth == 0 {
		p.fail(tokenRange(token), fmt.Sprintf("%s only works inside a repeat loop", token.Literal), "")
		return nil
	}
	if token.Type == lexer.STOP {
		return &ast.StopStatement{Range: tokenRange(token)}
	}
	return &ast.SkipStatement{Range: tokenRange(token)}
}

// expectBrace checks that a { comes next (or on the next line), to start the
// block of `what`.
func (p *Parser) expectBrace(what string) bool {
	if p.current.Type == lexer.NEWLINE && p.next.Type == lexer.LBRACE {
		p.advance()
	}
	if p.current.Type == lexer.LBRACE {
		return true
	}
	p.failWithHint(fmt.Sprintf("expected '{' to start the block of %s, but found %s", what, describe(p.current)),
		"the code to repeat goes in a block: { ... }")
	return false
}

// expectWord checks for a contextual word like `times` or `from`, and moves past it.
func (p *Parser) expectWord(word, hint string) bool {
	if p.current.Type == lexer.IDENT && p.current.Literal == word {
		p.advance()
		return true
	}
	p.failWithHint(fmt.Sprintf("expected '%s', but found %s", word, describe(p.current)), hint)
	return false
}

// expectName reads a name (for a loop variable), or explains what's wrong.
func (p *Parser) expectName(what, hint string) *ast.Identifier {
	if lexer.IsKeyword(p.current.Type) {
		p.failWithHint(keywordAsName(p.current))
		return nil
	}
	if p.current.Type != lexer.IDENT {
		p.failWithHint(fmt.Sprintf("expected %s, but found %s", what, describe(p.current)), hint)
		return nil
	}
	name := &ast.Identifier{Range: tokenRange(p.current), Name: p.current.Literal}
	p.advance()
	return name
}

// failWithHint reports an error at the current token.
func (p *Parser) failWithHint(message, hint string) {
	p.fail(tokenRange(p.current), message, hint)
}
