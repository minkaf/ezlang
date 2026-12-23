package interpreter

import "testing"

func TestLevenshtein(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"cmd_prnt", "cmd_print", 1},
		{"cdm_prnt", "cmd_print", 3},
		{"abc", "abc", 0},
		{"", "abc", 3},
		{"abc", "", 3},
		{"xyz", "cmd_print", 9},
	}
	for _, test := range tests {
		got := levenshtein(test.a, test.b)
		if got != test.want {
			t.Errorf("levenshtein(%q, %q) = %d, want %d", test.a, test.b, got, test.want)
		}
	}
}

func TestClosest(t *testing.T) {
	tests := []struct {
		word       string
		candidates []string
		want       string
	}{
		// Nearest wins even when a farther name sorts first.
		{"cmd_prnt", []string{"cmd_paint", "cmd_print"}, "cmd_print"},
		// Ties go to the alphabetically first name, whatever the input order.
		{"cat", []string{"cut", "cot"}, "cot"},
		{"cat", []string{"cot", "cut"}, "cot"},
		// Too far: no suggestion.
		{"xyz", []string{"cmd_print"}, ""},
		{"anything", nil, ""},
	}
	for _, test := range tests {
		got := closest(test.word, test.candidates)
		if got != test.want {
			t.Errorf("closest(%q, %q) = %q, want %q", test.word, test.candidates, got, test.want)
		}
	}
}
