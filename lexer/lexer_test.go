package lexer

import (
	"fmt"
	"strings"
	"testing"
)

// describe turns the tokens of input into readable lines like `IDENT "cmd_print"`,
// so a test failure shows exactly what the lexer produced.
func describe(input string) string {
	var lines []string
	lex := New(input)
	for {
		token := lex.NextToken()
		lines = append(lines, fmt.Sprintf("%s %q", token.Type, token.Literal))
		if token.Type == EOF {
			break
		}
	}
	return strings.Join(lines, "\n")
}

func TestTokens(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "a call",
			input: `cmd_print "hello"`,
			want:  []string{`IDENT "cmd_print"`, `STRING "hello"`, `EOF ""`},
		},
		{
			name:  "numbers",
			input: `42 3.5`,
			want:  []string{`NUMBER "42"`, `NUMBER "3.5"`, `EOF ""`},
		},
		{
			name:  "comments are kept as tokens",
			input: "cmd_print 1 -- a note\ncmd_print 2",
			want: []string{
				`IDENT "cmd_print"`, `NUMBER "1"`, `COMMENT "-- a note"`, `NEWLINE "\n"`,
				`IDENT "cmd_print"`, `NUMBER "2"`, `EOF ""`,
			},
		},
		{
			name:  "semicolons",
			input: `a; b`,
			want:  []string{`IDENT "a"`, `SEMICOLON ";"`, `IDENT "b"`, `EOF ""`},
		},
		{
			name:  "newlines inside parens don't end the statement",
			input: "f(1,\n2)",
			want: []string{
				`IDENT "f"`, `LPAREN "("`, `NUMBER "1"`, `COMMA ","`, `NUMBER "2"`, `RPAREN ")"`, `EOF ""`,
			},
		},
		{
			name:  "escapes are decoded",
			input: `"a\nb\"c\\\td"`,
			want:  []string{`STRING "a\nb\"c\\\td"`, `EOF ""`},
		},
		{
			name:  "windows line endings",
			input: "a\r\nb",
			want:  []string{`IDENT "a"`, `NEWLINE "\n"`, `IDENT "b"`, `EOF ""`},
		},
		{
			name:  "names can use any letters",
			input: `héllo_2`,
			want:  []string{`IDENT "héllo_2"`, `EOF ""`},
		},
		{
			name:  "missing closing quote",
			input: `"abc`,
			want:  []string{`ILLEGAL "this text is missing its closing \""`, `STRING "abc"`, `EOF ""`},
		},
		{
			name:  "unknown escape, and the lexer carries on after the string",
			input: `"a\qb" x`,
			want: []string{
				`ILLEGAL "unknown escape '\\q' in text. Known escapes: \\n \\t \\\" \\\\ \\$"`, `STRING "ab"`, `IDENT "x"`, `EOF ""`,
			},
		},
		{
			name:  "operators",
			input: `= + - * / // % ^ == != < > <= >= ->`,
			want: []string{
				`ASSIGN "="`, `PLUS "+"`, `MINUS "-"`, `STAR "*"`, `SLASH "/"`, `DOUBLE_SLASH "//"`,
				`PERCENT "%"`, `CARET "^"`, `EQUAL "=="`, `NOT_EQUAL "!="`, `LESS "<"`, `GREATER ">"`,
				`LESS_EQUAL "<="`, `GREATER_EQUAL ">="`, `ARROW "->"`, `EOF ""`,
			},
		},
		{
			name:  "operators without spaces",
			input: `a-1`,
			want:  []string{`IDENT "a"`, `MINUS "-"`, `NUMBER "1"`, `EOF ""`},
		},
		{
			name:  "interpolation comes in pieces",
			input: `"a ${x} b ${y + 1} c"`,
			want: []string{
				`STRING_START "a "`, `IDENT "x"`, `STRING_MIDDLE " b "`,
				`IDENT "y"`, `PLUS "+"`, `NUMBER "1"`, `STRING_END " c"`, `EOF ""`,
			},
		},
		{
			name:  "a string inside ${ }",
			input: `"${"in" + "side"}!"`,
			want: []string{
				`STRING_START ""`, `STRING "in"`, `PLUS "+"`, `STRING "side"`, `STRING_END "!"`, `EOF ""`,
			},
		},
		{
			name:  "nested interpolation",
			input: `"a${"b${x}"}"`,
			want: []string{
				`STRING_START "a"`, `STRING_START "b"`, `IDENT "x"`, `STRING_END ""`, `STRING_END ""`, `EOF ""`,
			},
		},
		{
			name:  "an escaped dollar doesn't start an interpolation",
			input: `"\${x}"`,
			want:  []string{`STRING "${x}"`, `EOF ""`},
		},
		{
			name:  "a lone $ is just text",
			input: `"$5"`,
			want:  []string{`STRING "$5"`, `EOF ""`},
		},
		{
			name:  "an unclosed ${ is abandoned at the end of the line",
			input: "f(\"${x\n)",
			want: []string{
				`IDENT "f"`, `LPAREN "("`, `STRING_START ""`, `IDENT "x"`, `NEWLINE "\n"`, `RPAREN ")"`, `EOF ""`,
			},
		},
		{
			name:  "keywords, and contextual words stay names",
			input: `if else and or not true false null max times`,
			want: []string{
				`IF "if"`, `ELSE "else"`, `AND "and"`, `OR "or"`, `NOT "not"`,
				`TRUE "true"`, `FALSE "false"`, `NULL "null"`, `IDENT "max"`, `IDENT "times"`, `EOF ""`,
			},
		},
		{
			name:  "a keyword inside a longer name is just a name",
			input: `if_ready iffy`,
			want:  []string{`IDENT "if_ready"`, `IDENT "iffy"`, `EOF ""`},
		},
		{
			name:  "newlines inside a block end statements",
			input: "{\na\n}",
			want:  []string{`LBRACE "{"`, `NEWLINE "\n"`, `IDENT "a"`, `NEWLINE "\n"`, `RBRACE "}"`, `EOF ""`},
		},
		{
			name:  "newlines inside a block inside parens still end statements",
			input: "f({\na\n},\n1)",
			want: []string{
				`IDENT "f"`, `LPAREN "("`, `LBRACE "{"`, `NEWLINE "\n"`, `IDENT "a"`, `NEWLINE "\n"`,
				`RBRACE "}"`, `COMMA ","`, `NUMBER "1"`, `RPAREN ")"`, `EOF ""`,
			},
		},
		{
			name:  "a } inside ${ } inside a block",
			input: `{ "${x}" }`,
			want:  []string{`LBRACE "{"`, `STRING_START ""`, `IDENT "x"`, `STRING_END ""`, `RBRACE "}"`, `EOF ""`},
		},
		{
			name:  "lists and dictionaries",
			input: "[1,\n2] {\"a\": 1}",
			want: []string{
				`LBRACKET "["`, `NUMBER "1"`, `COMMA ","`, `NUMBER "2"`, `RBRACKET "]"`,
				`LBRACE "{"`, `STRING "a"`, `COLON ":"`, `NUMBER "1"`, `RBRACE "}"`, `EOF ""`,
			},
		},
		{
			name:  "unknown character",
			input: `~`,
			want:  []string{`ILLEGAL "'~' isn't something ezlang understands"`, `EOF ""`},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := describe(test.input)
			want := strings.Join(test.want, "\n")
			if got != want {
				t.Errorf("input: %q\n--- got ---\n%s\n--- want ---\n%s", test.input, got, want)
			}
		})
	}
}

func TestPositions(t *testing.T) {
	lex := New("cmd_print \"hé\"\nx")

	name := lex.NextToken()
	if name.Start != (Position{Line: 1, Column: 1, Offset: 0}) || name.End.Column != 10 {
		t.Errorf("cmd_print: got start %+v end %+v", name.Start, name.End)
	}

	text := lex.NextToken()
	// "hé" with its quotes takes columns 11-14, so it ends just before column 15.
	if text.Start.Column != 11 || text.End.Column != 15 {
		t.Errorf(`"hé": got start %+v end %+v`, text.Start, text.End)
	}

	lex.NextToken() // newline
	x := lex.NextToken()
	if x.Start.Line != 2 || x.Start.Column != 1 {
		t.Errorf("x: got start %+v", x.Start)
	}
}
