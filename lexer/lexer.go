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
}

func New(source string) *Lexer {
	return &Lexer{source: []rune(source), line: 1, column: 1}
}

// NextToken reads and returns the next token. After the end of the source it
// keeps returning EOF.
func (l *Lexer) NextToken() Token {
	l.skipSpaces()
	start := l.position()

	if l.atEnd() {
		return Token{Type: EOF, Start: start, End: start}
	}

	ch := l.current()
	switch {
	case ch == '\n':
		l.advance()
		return l.makeToken(NEWLINE, "\n", start)
	case ch == '-' && l.peek() == '-':
		return l.comment(start)
	case ch == '"':
		return l.string(start)
	case isDigit(ch):
		return l.number(start)
	case isLetter(ch):
		return l.identifier(start)
	}

	// Everything else is a single character.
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
	}
	return l.makeToken(ILLEGAL, fmt.Sprintf("'%c' isn't something ezlang understands", ch), start)
}

func (l *Lexer) skipSpaces() {
	for !l.atEnd() {
		switch l.current() {
		case ' ', '\t', '\r': // '\r' so Windows line endings (\r\n) just work
			l.advance()
		case '\n':
			if l.parenDepth == 0 {
				return // a real end of statement
			}
			l.advance()
		default:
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

func (l *Lexer) string(start Position) Token {
	l.advance() // the opening "

	var text []rune
	// If we find a bad escape we remember it but keep reading to the closing
	// quote, so the rest of the line is still split into tokens correctly.
	var badEscape *Token

	for {
		if l.atEnd() || l.current() == '\n' {
			return l.makeToken(ILLEGAL, `this text is missing its closing "`, start)
		}

		ch := l.current()
		if ch == '"' {
			l.advance()
			break
		}

		if ch != '\\' {
			text = append(text, ch)
			l.advance()
			continue
		}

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
		default:
			if badEscape == nil {
				message := fmt.Sprintf(`unknown escape '\%c' in text. Known escapes: \n \t \" \\`, escaped)
				token := l.makeToken(ILLEGAL, message, escapeStart)
				badEscape = &token
			}
		}
	}

	if badEscape != nil {
		return *badEscape
	}
	return l.makeToken(STRING, string(text), start)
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
