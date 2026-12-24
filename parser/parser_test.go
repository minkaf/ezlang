package parser

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string // the program's String(): one statement per line, calls with parens
	}{
		{"call without parens", `cmd_print "hi"`, `cmd_print("hi")`},
		{"call with parens", `cmd_print("hi")`, `cmd_print("hi")`},
		{"several arguments", `cmd_print 1, 2.5`, `cmd_print(1, 2.5)`},
		{"no arguments", `cmd_clear()`, `cmd_clear()`},
		{"nested call with parens", `cmd_print size(numbers)`, `cmd_print(size(numbers))`},
		{"calls inside calls", `f(g(1), h())`, `f(g(1), h())`},
		{"parens call over several lines", "cmd_print(\n  1,\n  2\n)", `cmd_print(1, 2)`},
		{"continue after a comma", "cmd_print 1,\n  2", `cmd_print(1, 2)`},
		{"semicolons end statements", `a; b;`, "a\nb"},
		{"blank lines", "\n\na\n\n\nb\n", "a\nb"},
		{"comments are skipped", "-- hello\na -- trailing", "a"},
		{"assignment", `age = 10`, `age = 10`},
		{"assignment with a call without parens", `x = f 1, 2`, `x = f(1, 2)`},
		{"times before plus", `x = 1 + 2 * 3`, `x = (1 + (2 * 3))`},
		{"left to right", `x = 10 - 3 - 2`, `x = ((10 - 3) - 2)`},
		{"power groups from the right", `x = 2 ^ 3 ^ 2`, `x = (2 ^ (3 ^ 2))`},
		{"power before minus in front", `x = -2 ^ 2`, `x = (-(2 ^ 2))`},
		{"minus in front of a power", `x = 2 ^ -1`, `x = (2 ^ (-1))`},
		{"all the products", `x = a * b / c // d % e`, `x = ((((a * b) / c) // d) % e)`},
		{"comparisons come last", `x = a + 1 < b * 2`, `x = ((a + 1) < (b * 2))`},
		{"parens group", `x = (1 + 2) * 3`, `x = ((1 + 2) * 3)`},
		{"name minus number is subtraction", `x = y -5`, `x = (y - 5)`},
		{"operators inside a call", `cmd_print 1 + 2, f(3 * 4)`, `cmd_print((1 + 2), f((3 * 4)))`},
		{"continue after an operator", "x = 1 +\n  2", `x = (1 + 2)`},
		{"interpolation", `cmd_print "a ${x + 1} b ${y}"`, `cmd_print("a ${(x + 1)} b ${y}")`},
		{"interpolation with nothing around it", `x = "${y}"`, `x = "${y}"`},
		{"a string inside interpolation", `x = "${"in"}"`, `x = "${"in"}"`},

		{"true false null", `x = true; y = false; z = null`, "x = true\ny = false\nz = null"},
		{"and before or", `x = a or b and c`, `x = (a or (b and c))`},
		{"comparisons before and", `x = a < 1 and b > 2`, `x = ((a < 1) and (b > 2))`},
		{"not after comparisons", `x = not a == b`, `x = (not (a == b))`},
		{"not before and", `x = not a and b`, `x = ((not a) and b)`},
		{"continue after and", "x = a and\n  b", `x = (a and b)`},
		{"if", "if a {\n  f 1\n}", `if a { f(1) }`},
		{"if on one line", `if a { f 1 }`, `if a { f(1) }`},
		{"empty if", `if a { }`, `if a { }`},
		{"if else", "if a {\n  f 1\n} else {\n  f 2\n}", `if a { f(1) } else { f(2) }`},
		{"else if", "if a { f 1 } else if b { f 2 } else { f 3 }", `if a { f(1) } else if b { f(2) } else { f(3) }`},
		{"else on the next line", "if a {\n  f 1\n}\nelse {\n  f 2\n}", `if a { f(1) } else { f(2) }`},
		{"brace on the next line", "if a\n{\n  f 1\n}", `if a { f(1) }`},
		{"nested ifs", "if a {\n  if b {\n    f 1\n  }\n  f 2\n}", `if a { if b { f(1) }; f(2) }`},
		{"several statements in a block", "if a {\n x = 1\n f x\n}", `if a { x = 1; f(x) }`},
		{"a statement after an if", "if a { f 1 }\nf 2", "if a { f(1) }\nf(2)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program, errors := Parse(test.input)
			if len(errors) > 0 {
				t.Fatalf("unexpected error: %s", errors[0].Message)
			}
			if got := program.String(); got != test.want {
				t.Errorf("input: %q\ngot:  %q\nwant: %q", test.input, got, test.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string // part of the first error message
	}{
		{"call without parens inside another", `cmd_print list_size numbers`, "to use 'list_size' inside another call, it needs parens"},
		{"missing comma", `cmd_print 1 2`, "expected ',' or the end of the line, but found the number 2"},
		{"unclosed paren", `cmd_print(1`, "this ( is never closed"},
		{"missing value after comma", `cmd_print 1,`, "expected a value, but found the end of the file"},
		{"unclosed text", `cmd_print "abc`, `this text is missing its closing "`},
		{"number too big", `cmd_print 99999999999999999999`, "this number is too big"},
		{"stray character", `cmd_print 1 @`, "'@' isn't something ezlang understands"},
		{"a value on its own line", `count + 1`, "this line works out a value, but doesn't do anything with it"},
		{"chained comparison", `x = 1 < y < 10`, "can't compare twice in a row"},
		{"empty interpolation", `x = "a ${} b"`, "this ${ } is empty"},
		{"unclosed interpolation", `x = "a ${y`, "this ${ is never closed"},
		{"a quote inside an unclosed interpolation starts a new text", `x = "a ${y"`, `this text is missing its closing "`},
		{"unclosed group", `x = (1 + 2`, "this ( is never closed"},
		{"operator with nothing after it", `x = 1 +`, "expected a value, but found the end of the file"},
		{"assigning nothing", `x =`, "expected a value, but found the end of the file"},
		{"if without a block", `if a`, "expected '{' after the if condition, but found the end of the file"},
		{"if with = instead of ==", `if a = 1 { }`, "a single = stores a value, it doesn't compare"},
		{"bare call in a condition", `if list_has n, 5 { }`, "to use 'list_has' here, it needs parens"},
		{"unclosed block", "if a {\n f 1\n", "this { is never closed"},
		{"stray else", `else { }`, "this else doesn't belong to an if"},
		{"stray close brace", `}`, "this } doesn't close anything"},
		{"keyword as a variable", `repeat = 5`, "'repeat' is a keyword, so it can't be used as a variable name"},
		{"keyword where a value goes", `x = if`, "expected a value, but found the keyword 'if'"},
		{"else without a block", `if a { } else f 1`, "expected '{' or 'if' after else"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, errors := Parse(test.input)
			if len(errors) == 0 {
				t.Fatalf("input %q: expected an error containing %q, got none", test.input, test.want)
			}
			if !strings.Contains(errors[0].Message, test.want) {
				t.Errorf("input %q:\ngot:  %q\nwant it to contain: %q", test.input, errors[0].Message, test.want)
			}
		})
	}
}

func TestParserKeepsGoingAfterAnError(t *testing.T) {
	program, errors := Parse("cmd_print 1 2\ncmd_print \"ok\"\ncmd_print 3 4")
	if len(errors) != 2 {
		t.Fatalf("want 2 errors (lines 1 and 3), got %d", len(errors))
	}
	if errors[0].Start.Line != 1 || errors[1].Start.Line != 3 {
		t.Errorf("errors on lines %d and %d, want 1 and 3", errors[0].Start.Line, errors[1].Start.Line)
	}
	if program.String() != `cmd_print("ok")` {
		t.Errorf("the good line should still be parsed, got %q", program.String())
	}
}

func TestErrorPointsAtTheRightPlace(t *testing.T) {
	_, errors := Parse(`cmd_print list_size numbers`)
	if len(errors) == 0 {
		t.Fatal("expected an error")
	}
	if errors[0].Start.Column != 11 || errors[0].End.Column != 20 {
		t.Errorf("want columns 11-20 (list_size), got %d-%d", errors[0].Start.Column, errors[0].End.Column)
	}
}

func TestChainedComparisonHint(t *testing.T) {
	_, errors := Parse(`x = 1 < y < 10`)
	if len(errors) != 1 {
		t.Fatalf("want 1 error, got %d", len(errors))
	}
	if want := "write 1 < y and y < 10"; errors[0].Hint != want {
		t.Errorf("hint %q, want %q", errors[0].Hint, want)
	}
}

// An error inside a block must not break the block: the lines after it, and
// the code after the block, are still checked.
func TestErrorsInsideBlocks(t *testing.T) {
	program, errors := Parse("if a {\n  f 1 2\n  f 3\n}\nf 4 5\nf 6")
	if len(errors) != 2 {
		for _, e := range errors {
			t.Log(e.Start.Line, e.Message)
		}
		t.Fatalf("want 2 errors (lines 2 and 5), got %d", len(errors))
	}
	if errors[0].Start.Line != 2 || errors[1].Start.Line != 5 {
		t.Errorf("errors on lines %d and %d, want 2 and 5", errors[0].Start.Line, errors[1].Start.Line)
	}
	if got, want := program.String(), "if a { f(3) }\nf(6)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBrokenIfSkipsItsWholeBlock(t *testing.T) {
	_, errors := Parse("if a b {\n  f 1\n  f 2\n}\nf 3")
	if len(errors) != 1 {
		for _, e := range errors {
			t.Log(e.Start.Line, e.Message)
		}
		t.Fatalf("want 1 error, got %d", len(errors))
	}
}

func TestOneLineBlockWithAnError(t *testing.T) {
	_, errors := Parse("if a { f 1 2 }\nf 3")
	if len(errors) != 1 {
		for _, e := range errors {
			t.Log(e.Start.Line, e.Message)
		}
		t.Fatalf("want 1 error, got %d", len(errors))
	}
}
