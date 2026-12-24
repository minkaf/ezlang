package interpreter

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"ezlang/parser"
)

// runOnTerminal runs code as if the output were a real terminal, and gives
// what was written, with the escape character shown as \e.
func runOnTerminal(t *testing.T, code string, trueColor bool) string {
	t.Helper()
	program, errors := parser.Parse(code)
	if len(errors) > 0 {
		t.Fatalf("doesn't parse: %s", errors[0].Message)
	}
	var out bytes.Buffer
	in := New(&out)
	in.Terminal, in.TrueColor = true, trueColor
	if err := in.Run(program); err != nil {
		t.Fatalf("fails: %s", err.Message)
	}
	in.RestoreTerminal()
	return strings.ReplaceAll(out.String(), "\x1b", `\e`)
}

func TestTerminalOutput(t *testing.T) {
	tests := []struct {
		code      string
		trueColor bool
		want      string
	}{
		{`cmd_print "hi", color = "red"`, false, `\e[31mhi\e[0m` + "\n" + `\e[0m`},
		{`cmd_print "hi", color = "#ff8800"`, true, `\e[38;2;255;136;0mhi\e[0m` + "\n" + `\e[0m`},
		{`cmd_print "hi", background = "red", bold = true`, false, `\e[41m\e[1mhi\e[0m` + "\n" + `\e[0m`},
		{`cmd_print "plain"`, false, "plain\n" + `\e[0m`},
		{`cmd_move_cursor x = 2, y = 0`, false, `\e[1;3H\e[0m`},
		{`cmd_clear()`, false, `\e[2J\e[H\e[0m`},
		// A hidden cursor is shown again when the program ends.
		{`cmd_hide_cursor()`, false, `\e[?25l\e[?25h\e[0m`},
	}
	for _, test := range tests {
		if got := runOnTerminal(t, test.code, test.trueColor); got != test.want {
			t.Errorf("%s\ngot:  %s\nwant: %s", test.code, got, test.want)
		}
	}
}

func TestReadKey(t *testing.T) {
	typed := "wA \r\x1b[A\x1b[D\x1bOB\x1b\x7f\x01é"
	want := []string{"w", "A", "space", "enter", "up", "left", "down", "escape", "backspace", "ctrl+a", "é"}
	input := bufio.NewReader(strings.NewReader(typed))
	for _, expected := range want {
		key, err := readKey(input)
		if err != nil || key != expected {
			t.Fatalf("got %q (%v), want %q", key, err, expected)
		}
	}
	if _, err := readKey(input); err == nil {
		t.Error("want the end of the input")
	}
}

func TestNewLineWriter(t *testing.T) {
	var out bytes.Buffer
	w := &newLineWriter{to: &out}
	_, _ = w.Write([]byte("a\nb\n"))
	if out.String() != "a\r\nb\r\n" {
		t.Errorf("got %q", out.String())
	}
}

func TestImageShow(t *testing.T) {
	// 4 pixels wide, 4 high: two lines of 4 half blocks, top pixel red,
	// bottom pixel blue.
	code := `picture = image_new(4, 4, color = "#ff0000")
image_draw_rectangle picture, x = 0, y = 1, width = 4, height = 1, color = "#0000ff"
image_draw_rectangle picture, x = 0, y = 3, width = 4, height = 1, color = "#0000ff"
image_show picture`
	got := runOnTerminal(t, code, true)
	cell := `\e[38;2;255;0;0m\e[48;2;0;0;255m▀`
	line := strings.Repeat(cell, 4) + `\e[0m` + "\n"
	if got != line+line+`\e[0m` {
		t.Errorf("got:\n%s", got)
	}
}
