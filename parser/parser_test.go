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
