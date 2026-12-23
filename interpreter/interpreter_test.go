package interpreter

import (
	"bytes"
	"testing"

	"ezlang/parser"
)

// Every builtin's help example must run without an error, so `help` never
// shows a broken example.
func TestBuiltinExamplesRun(t *testing.T) {
	seen := map[*Builtin]bool{}
	for _, b := range New(&bytes.Buffer{}).builtins {
		if seen[b] { // the map has an entry per alias too
			continue
		}
		seen[b] = true

		t.Run(b.Name, func(t *testing.T) {
			if b.Example == "" {
				t.Fatal("has no example")
			}
			program, errors := parser.Parse(b.Example)
			if len(errors) > 0 {
				t.Fatalf("example doesn't parse: %s", errors[0].Message)
			}
			if err := New(&bytes.Buffer{}).Run(program); err != nil {
				t.Fatalf("example fails: %s", err.Message)
			}
		})
	}
}

func TestShowNumbers(t *testing.T) {
	tests := []struct {
		value Number
		want  string
	}{
		{Number{Int: 42}, "42"},
		{Number{Int: -7}, "-7"},
		{Number{IsDecimal: true, Float: 3.5}, "3.5"},
		{Number{IsDecimal: true, Float: 3.0}, "3"}, // whole numbers print without .0
		{Number{IsDecimal: true, Float: 0.1}, "0.1"},
	}
	for _, test := range tests {
		if got := Show(test.value); got != test.want {
			t.Errorf("Show(%+v) = %q, want %q", test.value, got, test.want)
		}
	}
}
