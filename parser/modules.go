package parser

import (
	"fmt"
	"strings"
	"unicode"

	"ezlang/ast"
	"ezlang/lexer"
)

// parseUse parses `use "tools/my_tools.ez"` (design.md §7).
func (p *Parser) parseUse() ast.Statement {
	token := p.current
	p.advance() // the use

	if p.blockDepth > 0 || len(p.functions) > 0 {
		p.fail(tokenRange(token), "use goes at the top level of a file, not inside a block or a function",
			"move it to the top of the file")
		return nil
	}
	if p.current.Type != lexer.STRING {
		p.failWithHint(fmt.Sprintf("expected the file to use, in quotes, but found %s", describe(p.current)),
			`for example: use "my_tools.ez"`)
		return nil
	}
	path := p.current
	p.advance()

	name, problem, hint := moduleName(path.Literal)
	if problem != "" {
		p.fail(tokenRange(path), problem, hint)
		return nil
	}
	return &ast.UseStatement{Range: ast.Range{Start: token.Start, End: path.End}, Path: path.Literal, Name: name}
}

// moduleName is the name a module gets: its file's name without .ez. It
// gives a problem (and a hint) if that isn't a name ezlang can use.
func moduleName(path string) (name, problem, hint string) {
	file := path[strings.LastIndexAny(path, `/\`)+1:]
	if !strings.HasSuffix(file, ".ez") {
		return "", fmt.Sprintf("a module is an .ez file, but %q isn't", path), `for example: use "my_tools.ez"`
	}
	name = strings.TrimSuffix(file, ".ez")

	valid := name != ""
	suggestion := []rune(name)
	for i, ch := range suggestion {
		allowed := ch == '_' || unicode.IsLetter(ch) || (i > 0 && unicode.IsDigit(ch)) // like any name
		if !allowed {
			valid = false
			suggestion[i] = '_'
		}
	}
	if !valid {
		return "", fmt.Sprintf("the module would be called %q, but that can't be a name in ezlang", name),
			fmt.Sprintf("rename the file to %s.ez (names are letters, digits and _)", string(suggestion))
	}
	if token := lexer.New(name).NextToken(); lexer.IsKeyword(token.Type) {
		_, why := keywordAsName(token)
		return "", fmt.Sprintf("the module would be called %q, but that's a keyword", name),
			fmt.Sprintf("%s; rename the file, for example to my_%s.ez", why, name)
	}
	return name, "", ""
}
