package interpreter

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"strings"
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
			in := New(&bytes.Buffer{})
			in.Input = strings.NewReader("y\n1\n42\n") // answers for the examples of cmd_ask, cmd_confirm, cmd_choose, ...
			in.webClient = noNetwork                   // the web_ examples must not go to the real internet
			if err := in.Run(program); err != nil {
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
		{Number{IsDecimal: true, Float: 0.1 + 0.2}, "0.3"}, // rounded to 15 digits
		{Number{IsDecimal: true, Float: 1.0 / 3}, "0.333333333333333"},
		{Number{IsDecimal: true, Float: -1.5}, "-1.5"},
		{Number{IsDecimal: true, Float: math.Copysign(0, -1)}, "0"}, // not "-0"
		{Number{IsDecimal: true, Float: 1e21}, "1e+21"},
		{Number{IsDecimal: true, Float: 0.0000001}, "1e-07"},
		{Number{IsDecimal: true, Float: 123456.789}, "123456.789"},
	}
	for _, test := range tests {
		if got := Show(test.value); got != test.want {
			t.Errorf("Show(%+v) = %q, want %q", test.value, got, test.want)
		}
	}
}

// help shows every builtin's doc and every parameter's meaning, so none may
// be empty.
func TestBuiltinsAreDocumented(t *testing.T) {
	for name, b := range New(&bytes.Buffer{}).builtins {
		if b.Doc == "" {
			t.Errorf("%s has no Doc", name)
		}
		for _, p := range b.Params {
			if p.Doc == "" {
				t.Errorf("%s: the parameter %s has no Doc", name, p.Name)
			}
		}
	}
}

// noNetwork is a web client that never reaches anything, for tests.
var noNetwork = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
	return nil, errors.New("no network in tests")
})}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
