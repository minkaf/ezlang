package interpreter

import (
	"bytes"
	"strings"
	"testing"

	"ezlang/parser"
)

// runWithKeys runs code as if at a terminal where these keys are typed (as
// a terminal sends them: "\x1b[B" is the down arrow, "\r" is Enter). It
// gives what the program printed with cmd_print "RESULT ...", and whether
// raw mode was switched off again at the end.
func runWithKeys(t *testing.T, code, typed string) (result string, rawLeftOn bool) {
	t.Helper()
	program, errors := parser.Parse(code)
	if len(errors) > 0 {
		t.Fatalf("doesn't parse: %s", errors[0].Message)
	}
	var out bytes.Buffer
	in := New(&out)
	in.Terminal = true
	in.Input = strings.NewReader(typed)
	raw := false
	in.RawMode = func() func() {
		raw = true
		return func() { raw = false }
	}
	if err := in.Run(program); err != nil {
		t.Fatalf("fails: %s\noutput:\n%s", err.Message, out.String())
	}
	for _, line := range strings.Split(out.String(), "\n") {
		if _, after, found := strings.Cut(line, "RESULT "); found {
			result = strings.TrimRight(after, "\r")
		}
	}
	return result, raw && in.keyboard == nil
}

func TestPromptsAtATerminal(t *testing.T) {
	tests := []struct{ name, code, typed, want string }{
		{"choose: down, down, up, Enter",
			`cmd_print "RESULT ${cmd_choose("?", ["a", "b", "c"])}"`, "\x1b[B\x1b[B\x1b[A\r", "b"},
		{"choose: j and k, space",
			`cmd_print "RESULT ${cmd_choose("?", ["a", "b", "c"])}"`, "jjjk ", "b"},
		{"choose: a digit jumps",
			`cmd_print "RESULT ${cmd_choose("?", [10, 20, 30])}"`, "3\r", "30"},
		{"choose: not past the ends",
			`cmd_print "RESULT ${cmd_choose("?", ["a", "b"])}"`, "kk\r", "a"},
		{"confirm: other keys are ignored",
			`cmd_print "RESULT ${cmd_confirm("?")}"`, "x\rN", "false"},
		{"secret: backspace and space",
			`cmd_print "RESULT [${cmd_ask_secret("?")}]"`, "ab\x7fc d\r", "[ac d]"},
		{"ask still reads lines after a menu",
			"x = cmd_choose(\"?\", [1, 2])\ncmd_print \"RESULT ${x} ${cmd_ask(\"?\")}\"", "\rhello\n", "1 hello"},
		{"ask after game keys",
			"k = cmd_wait_key()\ncmd_print \"RESULT ${k} ${cmd_ask(\"?\")}\"", "qBo\x7fob\r", "q Bob"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, rawLeftOn := runWithKeys(t, test.code, test.typed)
			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
			if rawLeftOn {
				t.Error("the keyboard was left key by key, so cmd_ask would stop working")
			}
		})
	}
}

func TestTextWidth(t *testing.T) {
	tests := map[string]int{"abc": 3, "café": 4, "cafe\u0301": 4, "日本": 4, "🙂": 2, "": 0}
	for text, want := range tests {
		if got := textWidth(text); got != want {
			t.Errorf("textWidth(%q) = %d, want %d", text, got, want)
		}
	}
	if got := cutToWidth("hello world", 6); got != "hello…" {
		t.Errorf("cutToWidth gave %q", got)
	}
	if got := cutToWidth("日本語", 4); got != "日…" {
		t.Errorf("cutToWidth gave %q", got)
	}
}
