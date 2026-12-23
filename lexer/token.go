package lexer

// TokenType says what kind of token it is. It's a string (not an int) so it
// prints readably in `--tokens` output and in test failures.
type TokenType string

const (
	ILLEGAL   TokenType = "ILLEGAL"   // something the lexer couldn't understand; Literal holds the error message
	EOF       TokenType = "EOF"       // end of the file
	NEWLINE   TokenType = "NEWLINE"   // ends a statement
	SEMICOLON TokenType = "SEMICOLON" // also ends a statement (always optional)
	COMMENT   TokenType = "COMMENT"   // kept (not thrown away) for the future formatter

	IDENT  TokenType = "IDENT"  // a name: cmd_print, age, player_health
	NUMBER TokenType = "NUMBER" // 42, 3.5
	STRING TokenType = "STRING" // "hello"

	COMMA  TokenType = "COMMA"
	LPAREN TokenType = "LPAREN"
	RPAREN TokenType = "RPAREN"
)

// Position is a place in the source code.
type Position struct {
	Line   int // starts at 1
	Column int // starts at 1, counted in characters (runes), not bytes
	Offset int // index into the source, counted in characters
}

type Token struct {
	Type TokenType
	// The token's text. For STRING it's the text with escapes already decoded
	// (no quotes). For ILLEGAL it's the error message.
	Literal string
	Start   Position
	End     Position // just after the last character
}
