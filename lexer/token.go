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
	STRING TokenType = "STRING" // "hello" (a string without ${ })

	// A string with ${ } comes in pieces, with the tokens of each expression
	// in between. "a ${x} b ${y} c" is:
	//   STRING_START "a "   IDENT x   STRING_MIDDLE " b "   IDENT y   STRING_END " c"
	STRING_START  TokenType = "STRING_START"  // from the opening " up to the first ${
	STRING_MIDDLE TokenType = "STRING_MIDDLE" // from a } up to the next ${
	STRING_END    TokenType = "STRING_END"    // from the last } up to the closing "

	COMMA    TokenType = "COMMA"
	LPAREN   TokenType = "LPAREN"
	RPAREN   TokenType = "RPAREN"
	LBRACE   TokenType = "LBRACE"
	RBRACE   TokenType = "RBRACE"
	LBRACKET TokenType = "LBRACKET" // [ (lists, and positions: numbers[0])
	RBRACKET TokenType = "RBRACKET"
	COLON    TokenType = "COLON" // : (in dictionaries: {"Ana": 20})
	DOT      TokenType = "DOT"   // . (data in a data group: hero.health)

	ASSIGN        TokenType = "ASSIGN"        // =
	PLUS          TokenType = "PLUS"          // +
	MINUS         TokenType = "MINUS"         // -
	STAR          TokenType = "STAR"          // *
	SLASH         TokenType = "SLASH"         // /
	DOUBLE_SLASH  TokenType = "DOUBLE_SLASH"  // // (whole-number division)
	PERCENT       TokenType = "PERCENT"       // %
	CARET         TokenType = "CARET"         // ^
	ARROW         TokenType = "ARROW"         // -> (one-line function: define add(a, b) -> a + b)
	AT            TokenType = "AT"            // @ (attributes: @alias greet_person)
	EQUAL         TokenType = "EQUAL"         // ==
	NOT_EQUAL     TokenType = "NOT_EQUAL"     // !=
	LESS          TokenType = "LESS"          // <
	GREATER       TokenType = "GREATER"       // >
	LESS_EQUAL    TokenType = "LESS_EQUAL"    // <=
	GREATER_EQUAL TokenType = "GREATER_EQUAL" // >=
)

// Position is a place in the source code.
type Position struct {
	Line   int // starts at 1
	Column int // starts at 1, counted in characters (runes), not bytes
	Offset int // index into the source, counted in characters
}

type Token struct {
	Type TokenType
	// The token's text. For strings and string pieces it's the text with
	// escapes already decoded (no quotes, no ${ or }). For ILLEGAL it's the
	// error message.
	Literal string
	Start   Position
	End     Position // just after the last character
}

// Reserved keywords (design.md §11). They can't be used as names.
// Contextual words like `times`, `from` and `max` are NOT here: they stay
// IDENT tokens, and the parser treats them as keywords only where the grammar
// expects them, so people can still have a variable called `max`.
const (
	IF         TokenType = "IF"
	ELSE       TokenType = "ELSE"
	REPEAT     TokenType = "REPEAT"
	FOR        TokenType = "FOR"
	EACH       TokenType = "EACH"
	IN         TokenType = "IN"
	WHILE      TokenType = "WHILE"
	UNTIL      TokenType = "UNTIL"
	FOREVER    TokenType = "FOREVER"
	STOP       TokenType = "STOP"
	SKIP       TokenType = "SKIP"
	DEFINE     TokenType = "DEFINE"
	OUTPUT     TokenType = "OUTPUT"
	DATA_GROUP TokenType = "DATA_GROUP"
	MAKE       TokenType = "MAKE"
	WITH       TokenType = "WITH"
	AKA        TokenType = "AKA"
	AND        TokenType = "AND"
	OR         TokenType = "OR"
	NOT        TokenType = "NOT"
	TRUE       TokenType = "TRUE"
	FALSE      TokenType = "FALSE"
	NULL       TokenType = "NULL"
	ATTEMPT    TokenType = "ATTEMPT"
	HANDLE     TokenType = "HANDLE"
	FAIL       TokenType = "FAIL"
	USE        TokenType = "USE"
)

var keywords = map[string]TokenType{
	"if": IF, "else": ELSE, "repeat": REPEAT, "for": FOR, "each": EACH, "in": IN,
	"while": WHILE, "until": UNTIL, "forever": FOREVER, "stop": STOP, "skip": SKIP,
	"define": DEFINE, "output": OUTPUT, "data_group": DATA_GROUP, "make": MAKE,
	"with": WITH, "aka": AKA, "and": AND, "or": OR, "not": NOT,
	"true": TRUE, "false": FALSE, "null": NULL,
	"attempt": ATTEMPT, "handle": HANDLE, "fail": FAIL, "use": USE,
}

// IsKeyword says whether a token is a reserved keyword.
func IsKeyword(t TokenType) bool {
	return keywordTypes[t]
}

// keywordTypes is keywords the other way round, built once at startup.
var keywordTypes = func() map[TokenType]bool {
	types := map[TokenType]bool{}
	for _, t := range keywords {
		types[t] = true
	}
	return types
}()
