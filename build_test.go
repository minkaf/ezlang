package main

import (
	"bytes"
	"testing"
)

func TestAttachScript(t *testing.T) {
	program := []byte("pretend this is the ezlang program")
	script := []byte(`cmd_print "hi"`)

	built := attachScript(program, script)
	got, found := attachedScript(built)
	if !found || string(got) != string(script) {
		t.Fatalf("attached script: got %q (found: %v), want %q", got, found, script)
	}
	if !bytes.HasPrefix(built, program) {
		t.Error("the program itself must stay unchanged at the start")
	}

	// Building from a built program replaces the script, it doesn't add one.
	rebuilt := attachScript(built, []byte("x = 1"))
	if got, _ := attachedScript(rebuilt); string(got) != "x = 1" {
		t.Errorf("rebuilt: got %q", got)
	}
	if len(rebuilt) != len(program)+len("x = 1")+footerSize {
		t.Errorf("rebuilt is %d bytes: the old script wasn't removed", len(rebuilt))
	}

	if _, found := attachedScript(program); found {
		t.Error("a plain program has no script")
	}
}

func TestMoveFlagsFirst(t *testing.T) {
	got := moveFlagsFirst([]string{"game.ez", "--for", "windows", "-o=out"})
	want := []string{"--for", "windows", "-o=out", "game.ez"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

// ezlang build must find every module a script uses, under the names the
// interpreter will look them up with.
func TestCollectModules(t *testing.T) {
	var errOut bytes.Buffer
	modules, ok := collectModules("tests/scripts/modules.ez", &errOut)
	if !ok {
		t.Fatalf("errors: %s", errOut.String())
	}
	for _, want := range []string{"../modules/geometry.ez", "../modules/tools/text_tools.ez"} {
		if _, found := modules[want]; !found {
			t.Errorf("missing %s; got %v", want, keys(modules))
		}
	}
	if len(modules) != 2 {
		t.Errorf("want 2 modules (geometry.ez is used twice, but packed once), got %v", keys(modules))
	}
}

func keys(m map[string]string) []string {
	var names []string
	for name := range m {
		names = append(names, name)
	}
	return names
}
