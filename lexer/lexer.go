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

	// How many ( are open. Inside parens a newline doesn't end the statement,
	// so a call can be spread over several lines.
	parenDepth int
	// How many { are open, so we can tell which } ends a ${ }.
	braceDepth int

	// One entry per ${ that is still open. They can nest: "${"${x}"}".
	interpolations []interpolation

	// A token to hand out on the next call, before reading anything new. When
	// a string has a mistake, the error goes out first and the string itself
	// next, so the parser still sees a whole string and the rest of the line
	// parses normally (no confusing follow-up errors).
	pending *Token
}

// interpolation remembers the depths at the moment a ${ opened. The } that
// brings braceDepth back to this value is the one that closes it.
type interpolation struct {
	braceDepth int
	parenDepth int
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
		l.parenDepth++
		return l.makeToken(LPAREN, "(", start)
	case ')':
		if l.parenDepth > 0 {
			l.parenDepth--
		}
		return l.makeToken(RPAREN, ")", start)
	case '{':
		l.braceDepth++
		return l.makeToken(LBRACE, "{", start)
	case '}':
		if open := len(l.interpolations); open > 0 && l.interpolations[open-1].braceDepth == l.braceDepth {
			// This } ends a ${ }: carry on reading the string.
			l.parenDepth = l.interpolations[open-1].parenDepth
			l.interpolations = l.interpolations[:open-1]
			return l.stringPiece(start, STRING_END, STRING_MIDDLE)
		}
		if l.braceDepth > 0 {
			l.braceDepth--
		}
		return l.makeToken(RBRACE, "}", start)
	case '+':
		return l.makeToken(PLUS, "+", start)
	case '-':
		return l.makeToken(MINUS, "-", start)
	case '*':
		return l.makeToken(STAR, "*", start)
	case '%':
		return l.makeToken(PERCENT, "%", start)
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
			// Inside parens a newline is just space, but never inside a ${ }:
			// a string can't continue onto the next line.
			if l.parenDepth == 0 || len(l.interpolations) > 0 {
				return
			}
			l.advance()
		default:
			return
		}
	}
}

// abandonInterpolations is called at a newline. Any ${ still open there was
// never closed (the parser reports it), so forget it and go back to the
// depths from before the string.
func (l *Lexer) abandonInterpolations() {
	if len(l.interpolations) > 0 {
		l.braceDepth = l.interpolations[0].braceDepth
		l.parenDepth = l.interpolations[0].parenDepth
		l.interpolations = nil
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
			if len(l.interpolations) > 0 && closed == STRING {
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
			l.interpolations = append(l.interpolations,
				interpolation{braceDepth: l.braceDepth, parenDepth: l.parenDepth})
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
	return l.makeToken(IDENT, string(l.source[start.Offset:l.pos]), start)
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
