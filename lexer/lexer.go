// Package lexer turns source text into tokens: the "words" of the language.
package lexer

import (
	"fmt"
	"unicode"
)

type Lexer struct {
	// The source as characters (runes), so columns count characters, not bytes:
	// "héllo" is 5 columns wide.
	source []rune
	pos    int // index of the character we're looking at
	line   int
	column int

	// What is open right now, innermost last: '(' for parens, '[' for lists,
	// '{' for braces
	// (blocks), '$' for a ${ inside a string. It decides two things:
	//   - a newline is just space when the innermost thing is a '(' or '[' (so a
	//     call can be spread over several lines), but it ends a statement
	//     inside a { } block, even a block inside parens;
	//   - a } closes either a block or a ${, whichever is innermost.
	open []rune

	// A token to hand out on the next call, before reading anything new. When
	// a string has a mistake, the error goes out first and the string itself
	// next, so the parser still sees a whole string and the rest of the line
	// parses normally (no confusing follow-up errors).
	pending *Token
}

func New(source string) *Lexer {
	return &Lexer{source: []rune(source), line: 1, column: 1}
}

// NextToken reads and returns the next token. After the end of the source it
// keeps returning EOF.
func (l *Lexer) NextToken() Token {
	if l.pending != nil {
		token := *l.pending
		l.pending = nil
		return token
	}

	l.skipSpaces()
	start := l.position()

	if l.atEnd() {
		return Token{Type: EOF, Start: start, End: start}
	}

	ch := l.current()
	switch {
	case ch == '\n':
		l.abandonInterpolations()
		l.advance()
		return l.makeToken(NEWLINE, "\n", start)
	case ch == '-' && l.peek() == '-':
		return l.comment(start)
	case ch == '"':
		l.advance()
		return l.stringPiece(start, STRING, STRING_START)
	case isDigit(ch):
		return l.number(start)
	case isLetter(ch):
		return l.identifier(start)
	}

	// Everything else is one or two characters.
	l.advance()
	switch ch {
	case ',':
		return l.makeToken(COMMA, ",", start)
	case ';':
		return l.makeToken(SEMICOLON, ";", start)
	case '(':
		l.open = append(l.open, '(')
		return l.makeToken(LPAREN, "(", start)
	case ')':
		l.close('(')
		return l.makeToken(RPAREN, ")", start)
	case '[':
		l.open = append(l.open, '[')
		return l.makeToken(LBRACKET, "[", start)
	case ']':
		l.close('[')
		return l.makeToken(RBRACKET, "]", start)
	case ':':
		return l.makeToken(COLON, ":", start)
	case '.':
		return l.makeToken(DOT, ".", start)
	case '{':
		l.open = append(l.open, '{')
		return l.makeToken(LBRACE, "{", start)
	case '}':
		if l.innermost() == '$' {
			// This } ends a ${ }: carry on reading the string.
			l.close('$')
			return l.stringPiece(start, STRING_END, STRING_MIDDLE)
		}
		l.close('{')
		return l.makeToken(RBRACE, "}", start)
	case '+':
		return l.makeToken(PLUS, "+", start)
	case '-':
		if l.match('>') {
			return l.makeToken(ARROW, "->", start)
		}
		return l.makeToken(MINUS, "-", start)
	case '*':
		return l.makeToken(STAR, "*", start)
	case '%':
		return l.makeToken(PERCENT, "%", start)
	case '@':
		return l.makeToken(AT, "@", start)
	case '^':
		return l.makeToken(CARET, "^", start)
	case '/':
		if l.match('/') {
			return l.makeToken(DOUBLE_SLASH, "//", start)
		}
		return l.makeToken(SLASH, "/", start)
	case '=':
		if l.match('=') {
			return l.makeToken(EQUAL, "==", start)
		}
		return l.makeToken(ASSIGN, "=", start)
	case '!':
		if l.match('=') {
			return l.makeToken(NOT_EQUAL, "!=", start)
		}
	case '<':
		if l.match('=') {
			return l.makeToken(LESS_EQUAL, "<=", start)
		}
		return l.makeToken(LESS, "<", start)
	case '>':
		if l.match('=') {
			return l.makeToken(GREATER_EQUAL, ">=", start)
		}
		return l.makeToken(GREATER, ">", start)
	}
	return l.makeToken(ILLEGAL, fmt.Sprintf("'%c' isn't something ezlang understands", ch), start)
}

func (l *Lexer) skipSpaces() {
	for !l.atEnd() {
		switch l.current() {
		case ' ', '\t', '\r': // '\r' so Windows line endings (\r\n) just work
			l.advance()
		case '\n':
			// Inside ( ) and [ ] a newline is just space, but never inside a
			// ${ }: a string can't continue onto the next line.
			if (l.innermost() != '(' && l.innermost() != '[') || l.inInterpolation() {
				return
			}
			l.advance()
		default:
			return
		}
	}
}

// innermost is what was opened last and not closed yet, or 0 if nothing is.
func (l *Lexer) innermost() rune {
	if len(l.open) == 0 {
		return 0
	}
	return l.open[len(l.open)-1]
}

// close forgets the innermost open thing if it's the expected kind. A
// mismatched ) or } is left for the parser to report.
func (l *Lexer) close(kind rune) {
	if l.innermost() == kind {
		l.open = l.open[:len(l.open)-1]
	}
}

func (l *Lexer) inInterpolation() bool {
	for _, kind := range l.open {
		if kind == '$' {
			return true
		}
	}
	return false
}

// abandonInterpolations is called at a newline. Any ${ still open there was
// never closed (the parser reports it), so forget it, and everything opened
// inside it.
func (l *Lexer) abandonInterpolations() {
	for i, kind := range l.open {
		if kind == '$' {
			l.open = l.open[:i]
			return
		}
	}
}

// comment reads `-- ...` up to (not including) the end of the line.
func (l *Lexer) comment(start Position) Token {
	for !l.atEnd() && l.current() != '\n' {
		l.advance()
	}
	return l.makeToken(COMMENT, string(l.source[start.Offset:l.pos]), start)
}

// stringPiece reads text after an opening " or after the } that ends a ${ }.
// It stops at the closing " (giving the `closed` type: STRING or STRING_END)
// or at the next ${ (giving `interrupted`: STRING_START or STRING_MIDDLE).
func (l *Lexer) stringPiece(start Position, closed, interrupted TokenType) Token {
	var text []rune
	// If we find a bad escape we remember it but keep reading, so the string
	// still ends in the right place.
	var badEscape *Token
	var tokenType TokenType

	for tokenType == "" {
		if l.atEnd() || l.current() == '\n' {
			message := `this text is missing its closing "`
			if l.inInterpolation() && closed == STRING {
				// "age ${age": the last " started a new text inside the ${ }.
				message += " (is a } missing before it?)"
			}
			problem := l.makeToken(ILLEGAL, message, start)
			rest := l.makeToken(closed, string(text), start)
			l.pending = &rest
			return problem
		}

		ch := l.current()
		switch {
		case ch == '"':
			l.advance()
			tokenType = closed
		case ch == '$' && l.peek() == '{':
			l.advance()
			l.advance()
			l.open = append(l.open, '$')
			tokenType = interrupted
		case ch == '\\':
			escapeStart := l.position()
			l.advance() // the backslash
			if l.atEnd() || l.current() == '\n' {
				continue // reported as a missing closing quote on the next loop
			}
			escaped := l.current()
			l.advance()
			switch escaped {
			case 'n':
				text = append(text, '\n')
			case 't':
				text = append(text, '\t')
			case '"':
				text = append(text, '"')
			case '\\':
				text = append(text, '\\')
			case '$': // so "\${x}" can show the characters ${x}
				text = append(text, '$')
			default:
				if badEscape == nil {
					message := fmt.Sprintf(`unknown escape '\%c' in text. Known escapes: \n \t \" \\ \$`, escaped)
					token := l.makeToken(ILLEGAL, message, escapeStart)
					badEscape = &token
				}
			}
		default:
			text = append(text, ch)
			l.advance()
		}
	}

	token := l.makeToken(tokenType, string(text), start)
	if badEscape != nil {
		l.pending = &token
		return *badEscape
	}
	return token
}

// number reads 42 or 3.5. The parser turns the text into an actual number.
func (l *Lexer) number(start Position) Token {
	for !l.atEnd() && isDigit(l.current()) {
		l.advance()
	}
	if !l.atEnd() && l.current() == '.' && isDigit(l.peek()) {
		l.advance() // the .
		for !l.atEnd() && isDigit(l.current()) {
			l.advance()
		}
	}
	return l.makeToken(NUMBER, string(l.source[start.Offset:l.pos]), start)
}

func (l *Lexer) identifier(start Position) Token {
	for !l.atEnd() && (isLetter(l.current()) || isDigit(l.current())) {
		l.advance()
	}
	word := string(l.source[start.Offset:l.pos])
	if keyword, isKeyword := keywords[word]; isKeyword {
		return l.makeToken(keyword, word, start)
	}
	return l.makeToken(IDENT, word, start)
}

// --- small helpers ---

func (l *Lexer) makeToken(tokenType TokenType, literal string, start Position) Token {
	return Token{Type: tokenType, Literal: literal, Start: start, End: l.position()}
}

func (l *Lexer) position() Position {
	return Position{Line: l.line, Column: l.column, Offset: l.pos}
}

func (l *Lexer) atEnd() bool {
	return l.pos >= len(l.source)
}

func (l *Lexer) current() rune {
	return l.source[l.pos]
}

// peek looks one character ahead without moving. Returns 0 at the end.
func (l *Lexer) peek() rune {
	if l.pos+1 >= len(l.source) {
		return 0
	}
	return l.source[l.pos+1]
}

// match moves past the current character if it's the expected one. Used for
// two-character operators like == and <=.
func (l *Lexer) match(expected rune) bool {
	if l.atEnd() || l.current() != expected {
		return false
	}
	l.advance()
	return true
}

func (l *Lexer) advance() {
	if l.source[l.pos] == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
	l.pos++
}

func isDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

func isLetter(ch rune) bool {
	return ch == '_' || unicode.IsLetter(ch)
}

// Text gives a piece of the source, from one offset to another (both in
// characters, like Position.Offset). Errors use it to show a fix with the
// code as it was written.
func (l *Lexer) Text(from, to int) string {
	from, to = max(from, 0), min(to, len(l.source))
	if from >= to {
		return ""
	}
	return string(l.source[from:to])
}
