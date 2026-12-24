package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"spaces and semicolons", "x=1;y   =x+2*3", "x = 1\ny = x + 2 * 3\n"},
		{"parens only where needed", "x = (a + b) * c\ny = (a * b) + c\nz = a - (b - c)\nw = (2 ^ 3) ^ 2\nv = 2 ^ (3 ^ 2)",
			"x = (a + b) * c\ny = a * b + c\nz = a - (b - c)\nw = (2 ^ 3) ^ 2\nv = 2 ^ 3 ^ 2\n"},
		{"minus and not", "x = - (a + b)\ny = not (a == b)\nz = -(-a)", "x = -(a + b)\ny = not a == b\nz = - -a\n"},
		{"blocks", "if x>1 {\ncmd_print 1\n}else{\n  cmd_print 2 }", "if x > 1 {\n    cmd_print 1\n} else {\n    cmd_print 2\n}\n"},
		{"one-line block stays", "if done { f 1 }", "if done { f 1 }\n"},
		{"empty block", "repeat forever {\n}", "repeat forever { }\n"},
		{"blank lines: at most one", "a = 1\n\n\n\nb = 2", "a = 1\n\nb = 2\n"},
		{"no blank line at the start of a block", "if x {\n\n  f 1\n}", "if x {\n    f 1\n}\n"},
		{"comments stay", "-- top\na = 1 -- after\n\n-- before b\nb = 2", "-- top\na = 1 -- after\n\n-- before b\nb = 2\n"},
		{"comment before a closing brace", "if x {\n  f 1\n  -- the end\n}", "if x {\n    f 1\n    -- the end\n}\n"},
		{"calls keep their style", "f(1,2)\nf 1,2\nf with a=1", "f(1, 2)\nf 1, 2\nf with a = 1\n"},
		{"a list over several lines", "x = [1,\n2, -- two\n3]", "x = [\n    1,\n    2, -- two\n    3,\n]\n"},
		{"a dictionary over several lines", "d = {\"a\": 1,\n\"b\": 2}", "d = {\n    \"a\": 1,\n    \"b\": 2,\n}\n"},
		{"with over several lines", "make_window with\ntitle = \"x\",\nwidth = 8", "make_window with\n    title = \"x\",\n    width = 8\n"},
		{"loops", "repeat 3 times{skip}\nrepeat for i from 1 to 9 by 2 { }\nrepeat for each k,v in d { }",
			"repeat 3 times { skip }\nrepeat for i from 1 to 9 by 2 { }\nrepeat for each k, v in d { }\n"},
		{"define", "@alias hi\ndefine greet(name aka person_name,times=1) can_fail{\noutput name}", "@alias hi\ndefine greet(name aka person_name, times = 1) can_fail {\n    output name\n}\n"},
		{"data group", "data_group P { x = 0; y }", "data_group P {\n    x = 0\n    y\n}\n"},
		{"text escapes", `x = "a\"b\\c\n\${y} ${y + 1}"`, `x = "a\"b\\c\n\${y} ${y + 1}"` + "\n"},
		{"pseudocode", "x = keep each p in ps where p.age>18\ny = sum of xs + 1", "x = keep each p in ps where p.age > 18\ny = sum of xs + 1\n"},
		{"attempt", "x = attempt f(1) else 0\ny = attempt f(1) handle p {\ncmd_print p }", "x = attempt f(1) else 0\ny = attempt f(1) handle p {\n    cmd_print p\n}\n"},
		{"function literal", "f = (a,b)->a+b", "f = (a, b) -> a + b\n"},
		{"attempt then handle", "attempt save(x) then {\nf 1 }\nhandle p { f 2 }", "attempt save(x) then {\n    f 1\n} handle p { f 2 }\n"},
		{"a call without parens can't start with (", "x = f((a + b) * 2)", "x = f((a + b) * 2)\n"},
		{"else on its own line comes back", "if a {\n  f 1\n}\nelse {\n  f 2\n}", "if a {\n    f 1\n} else {\n    f 2\n}\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, problems, err := Source(test.input)
			if err != nil || len(problems) > 0 {
				t.Fatalf("err %v, problems %v", err, problems)
			}
			if got != test.want {
				t.Errorf("input:\n%s\n--- got ---\n%s--- want ---\n%s", test.input, got, test.want)
			}
		})
	}
}

// Every .ez file in the project must format safely, and formatting it again
// must change nothing. This runs the formatter over a lot of real code.
func TestFormatEveryFile(t *testing.T) {
	var files []string
	for _, pattern := range []string{"../tests/scripts/*.ez", "../tests/scripts/*/*.ez", "../examples/*.ez"} {
		matches, _ := filepath.Glob(pattern)
		files = append(files, matches...)
	}
	if len(files) < 50 {
		t.Fatalf("found only %d files", len(files))
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		once, problems, err := Source(string(source))
		if len(problems) > 0 {
			continue // a test of syntax errors: nothing to format
		}
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		twice, _, err := Source(once)
		if err != nil || twice != once {
			t.Errorf("%s: formatting again changed it:\n--- once ---\n%s--- twice ---\n%s", file, once, twice)
		}
		if strings.Contains(once, ";") && !strings.Contains(string(source), "\";") {
			// semicolons only inside text are fine
			for _, line := range strings.Split(once, "\n") {
				if strings.HasSuffix(strings.TrimSpace(strings.SplitN(line, "--", 2)[0]), ";") {
					t.Errorf("%s: a semicolon is left: %q", file, line)
				}
			}
		}
	}
}

func TestSyntaxErrorsAreNotFormatted(t *testing.T) {
	_, problems, _ := Source("x = ")
	if len(problems) == 0 {
		t.Error("want the syntax error back")
	}
}
