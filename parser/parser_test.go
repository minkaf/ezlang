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

		{"repeat times", `repeat 3 times { f 1 }`, `repeat 3 times { f(1) }`},
		{"repeat times with an expression", `repeat n * 2 times { }`, `repeat (n * 2) times { }`},
		{"times can be a variable", `repeat times times { }`, `repeat times times { }`},
		{"repeat forever", "repeat forever {\n  stop\n}", `repeat forever { stop }`},
		{"repeat while", `repeat while x < 3 { skip }`, `repeat while (x < 3) { skip }`},
		{"repeat until", `repeat until done { }`, `repeat until done { }`},
		{"repeat for", `repeat for i from 1 to 10 { }`, `repeat for i from 1 to 10 { }`},
		{"repeat for down by", `repeat for i from n down to 0 by 2 { }`, `repeat for i from n down to 0 by 2 { }`},
		{"repeat for with expressions", `repeat for i from a + 1 to b - 1 { }`, `repeat for i from (a + 1) to (b - 1) { }`},
		{"repeat for each", `repeat for each x in things { f x }`, `repeat for each x in things { f(x) }`},
		{"repeat for each with two names", `repeat for each k, v in d { }`, `repeat for each k, v in d { }`},
		{"stop inside an if inside a loop", "repeat forever {\n  if a { stop }\n}", `repeat forever { if a { stop } }`},
		{"loop brace on the next line", "repeat 2 times\n{\n  f 1\n}", `repeat 2 times { f(1) }`},

		{"define", "define add(a, b) {\n  output a + b\n}", `define add(a, b) { output (a + b) }`},
		{"define with no parameters", `define hello() { cmd_print "hi" }`, `define hello() { cmd_print("hi") }`},
		{"define with a default", `define greet(name, times = 1) { }`, `define greet(name, times = 1) { }`},
		{"arrow form", `define add(a, b) -> a + b`, `define add(a, b) -> (a + b)`},
		{"arrow with a call without parens", `define shout(t) -> cmd_print t`, `define shout(t) -> cmd_print(t)`},
		{"bare output", `define f() { output }`, `define f() { output }`},
		{"output a call without parens", `define f(x) { output size x }`, `define f(x) { output size(x) }`},
		{"parameters over several lines", "define f(\n  a,\n  b\n) { }", `define f(a, b) { }`},
		{"output inside a loop inside a define", "define f() {\n  repeat forever { output 1 }\n}", `define f() { repeat forever { output 1 } }`},
		{"nested define", "define outer() {\n  define inner() -> 1\n  output inner()\n}", `define outer() { define inner() -> 1; output inner() }`},

		{"named arguments", `add a=10, b=20`, `add(a = 10, b = 20)`},
		{"named arguments in parens", `x = add(1, b = 2)`, `x = add(1, b = 2)`},
		{"with", `add with a = 1, b = 2`, `add(a = 1, b = 2)`},
		{"with over several lines", "window_open with\n    title = \"Game\",\n    width = 800", `window_open(title = "Game", width = 800)`},
		{"named comparison is still a comparison", `f(a == 1)`, `f((a == 1))`},
		{"aka", `define greet(name aka person_name, times aka how_many_times = 1) { }`, `define greet(name aka person_name, times aka how_many_times = 1) { }`},
		{"alias", "@alias say_hi, greet_person\n@alias hello\ndefine greet() { }", `@alias say_hi, greet_person, hello; define greet() { }`},

		{"data group", "data_group Player {\n  name\n  health = 100\n  position_x aka x = 0\n}", `data_group Player { name; health = 100; position_x aka x = 0 }`},
		{"data group on one line", `data_group Point { x; y }`, `data_group Point { x; y }`},
		{"make", `hero = make Player with name = "Ana", health = 30`, `hero = (make Player with name = "Ana", health = 30)`},
		{"make without with", `p = make Point`, `p = (make Point)`},
		{"make over several lines", "hero = make Player with\n  name = \"Ana\",\n  health = 30", `hero = (make Player with name = "Ana", health = 30)`},
		{"field", `cmd_print hero.health`, `cmd_print(hero.health)`},
		{"field assignment", `hero.health = hero.health - 10`, `hero.health = (hero.health - 10)`},
		{"fields and positions", `team[0].name = "Bo"`, `team[0].name = "Bo"`},
		{"make in a list", `team = [make P with a = 1, make P with a = 2]`, `team = [(make P with a = 1), (make P with a = 2)]`},
		{"make inside a call", `list_add team, make P with a = 1, b = 2`, `list_add(team, (make P with a = 1, b = 2))`},
		{"make then a plain value", `f(make P with a = 1, 2)`, `f((make P with a = 1), 2)`},

		{"keep", `adults = keep each p in people where p.age >= 18`, `adults = (keep each p in people where (p.age >= 18))`},
		{"transform", `doubled = transform each n in numbers into n * 2`, `doubled = (transform each n in numbers into (n * 2))`},
		{"find", `found = find each p in people where p.name == "Ana"`, `found = (find each p in people where (p.name == "Ana"))`},
		{"sort by", `s = sort each p in people by p.name`, `s = (sort each p in people by p.name)`},
		{"max of by", `oldest = max of each p in people by p.age`, `oldest = (max of each p in people by p.age)`},
		{"short forms", `x = max of numbers; y = sort numbers; z = sum of [1, 2]`, "x = (max of numbers)\ny = (sort numbers)\nz = (sum of [1, 2])"},
		{"short form binds tightly", `x = sum of numbers + 1`, `x = ((sum of numbers) + 1)`},
		{"pseudocode inside a call", `cmd_print keep each n in ns where n > 1`, `cmd_print((keep each n in ns where (n > 1)))`},
		{"max is still a name", `max = 5; cmd_print max + 1`, "max = 5\ncmd_print((max + 1))"},
		{"function literal", `f = (p) -> p.age >= 18`, `f = ((p) -> (p.age >= 18))`},
		{"function literal with two parameters", `f = (a, b) -> a + b`, `f = ((a, b) -> (a + b))`},
		{"function literal without parameters", `f = () -> 5`, `f = (() -> 5)`},
		{"function literal as an argument", `adults = list_keep people, where = (p) -> p.age >= 18`, `adults = list_keep(people, where = ((p) -> (p.age >= 18)))`},

		{"can_fail", "define read(t) can_fail {\n  fail \"no\"\n}", `define read(t) can_fail { fail "no" }`},
		{"attempt else", `x = attempt read(t) else 0`, `x = (attempt read(t) else 0)`},
		{"attempt handle", "x = attempt read(t) handle problem {\n  cmd_print problem.message\n}", `x = (attempt read(t) handle problem { cmd_print(problem.message) })`},
		{"plain attempt at the top level", `x = attempt read(t)`, `x = (attempt read(t))`},
		{"plain attempt in a can_fail function", "define f() can_fail {\n  output attempt read(1)\n}", `define f() can_fail { output (attempt read(1)) }`},
		{"attempt binds tightly", `x = attempt read(t) + 1`, `x = ((attempt read(t)) + 1)`},
		{"attempt a call without parens", `attempt write "a.txt", text else null`, `(attempt write("a.txt", text) else null)`},
		{"attempt a call without parens, with then", "attempt write \"a.txt\", text then { f 1 }", `(attempt write("a.txt", text) then { f(1) })`},
		{"attempt a call without parens, with handle", "x = attempt read t handle p {\n  f p\n}", `x = (attempt read(t) handle p { f(p) })`},
		{"attempt with then and handle", "attempt save(x) then {\n  f 1\n} handle p {\n  f 2\n}", `(attempt save(x) then { f(1) } handle p { f(2) })`},
		{"then is still a name elsewhere", `then = 5`, `then = 5`},

		{"use", `use "tools/my_tools.ez"`, `use "tools/my_tools.ez"`},
		{"a module's function", `my_tools.draw_board(8)`, `my_tools.draw_board(8)`},
		{"a module's function without parens", `my_tools.draw_board 8, 9`, `my_tools.draw_board(8, 9)`},
		{"a module's function after =", `x = my_tools.area 3, 4`, `x = my_tools.area(3, 4)`},
		{"a module's variable in an expression", `x = my_tools.size + 1`, `x = (my_tools.size + 1)`},
		{"a module's function with a list", `my_tools.draw [1, 2]`, `my_tools.draw([1, 2])`},
		{"make from a module", `p = make my_tools.Point with x = 1`, `p = (make my_tools.Point with x = 1)`},
		{"attempt a module's function without parens", `attempt my_tools.save x else null`, `(attempt my_tools.save(x) else null)`},
		{"help for a module's function", `help my_tools.draw_board`, `help my_tools.draw_board`},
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
		{"stray character", `cmd_print 1 ~`, "'~' isn't something ezlang understands"},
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
		{"repeat without times", `repeat 3 { }`, "expected 'times', but found '{'"},
		{"repeat with nothing", `repeat { }`, "repeat needs to know how long to go on"},
		{"stop outside a loop", `stop`, "stop only works inside a repeat loop"},
		{"skip outside a loop", `if a { skip }`, "skip only works inside a repeat loop"},
		{"for without each", `repeat for x in xs { }`, "to go through each item, the word each is needed"},
		{"for without from", `repeat for i 1 to 10 { }`, "expected 'from', but found the number 1"},
		{"for without to", `repeat for i from 1 10 { }`, "expected 'to', but found the number 10"},
		{"each without in", `repeat for each x of xs { }`, "expected 'in', but found the name 'of'"},
		{"each with a keyword as the name", `repeat for each if in xs { }`, "expected a name for each item, but found the keyword 'if'"},
		{"while without a block", `repeat while x`, "expected '{' after the repeat while condition"},
		{"output outside a define", `output 5`, "output only works inside a define"},
		{"define without parens", `define greet { }`, "expected '(' after greet, but found '{'"},
		{"define without a body", `define greet()`, "expected '{' or '->' after define greet(...)"},
		{"repeated parameter", `define f(a, a) { }`, "the parameter name 'a' appears twice"},
		{"required after default", `define f(a = 1, b) { }`, "'b' has no default, so it can't come after a parameter that has one"},
		{"stop in a define inside a loop", "repeat forever {\n  define f() { stop }\n}", "stop only works inside a repeat loop"},
		{"keyword as a parameter", `define f(if) { }`, "expected a parameter name, but found the keyword 'if'"},
		{"plain value after a named one", `f(a = 1, 2)`, "a value without a name can't come after named ones"},
		{"plain value after with", `f with 1`, "a value without a name can't come after named ones"},
		{"aka without a name", `define f(a aka) { }`, "expected another name after aka, but found ')'"},
		{"aka name repeated", `define f(a aka b, b) { }`, "the parameter name 'b' appears twice"},
		{"unknown attribute", "@inline\ndefine f() { }", "unknown attribute: expected alias after @"},
		{"alias without a define", "@alias g\nx = 1", "@alias must be right above a define"},
		{"make with a plain value", `x = make Player with "Ana"`, "expected a name = value after make Player with"},
		{"data group without braces", `data_group Player name`, "expected '{' after data_group Player"},
		{"data group field twice", `data_group P { a; a }`, "the data name 'a' appears twice"},
		{"dot without a name", `x = a.5`, "expected a name after the dot"},
		{"keep without where", `x = keep each p in people`, "expected 'where', but found the end of the file"},
		{"transform with where", `x = transform each n in ns where n > 1`, "expected 'into', but found the name 'where'"},
		{"each without in", `x = keep each p of people where p`, "expected 'in', but found the name 'of'"},
		{"sort on its own line", `sort numbers`, "this line works out a value, but doesn't do anything with it"},
		{"group of several", `x = (1, 2)`, "( ) groups one value, but here are several"},
		{"function literal with a non-name", `f = (1) -> 2`, "the parameters of a (...) -> function must be names"},
		{"fail at the top level", `fail "no"`, "fail only works inside a define that can_fail"},
		{"fail in a function that can't fail", "define f() {\n  fail \"no\"\n}", "fail only works in a function that can_fail, and f can't"},
		{"plain attempt in a function that can't fail", "define f() {\n  x = attempt read(1)\n}", "this attempt passes a failure on, so f must be can_fail too"},
		{"plain attempt in a function literal", `g = (x) -> attempt read(x)`, "but a (...) -> function can't fail"},
		{"use inside a block", `if x { use "a.ez" }`, "use goes at the top level of a file"},
		{"use inside a function", "define f() {\n  use \"a.ez\"\n}", "use goes at the top level of a file"},
		{"use without quotes", `use tools`, "expected the file to use, in quotes"},
		{"use of a file that isn't .ez", `use "tools.txt"`, "a module is an .ez file"},
		{"a module name that can't be a name", `use "my-tools.ez"`, `the module would be called "my-tools"`},
		{"a module named like a keyword", `use "repeat.ez"`, "but that's a keyword"},
		{"attempt without a call", `x = attempt 5`, "attempt needs a call to a function that can fail"},
		{"attempt a number", `x = attempt 5 + 1`, "attempt needs a call to a function that can fail"},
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
