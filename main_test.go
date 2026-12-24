package main

import (
	"bufio"
	"bytes"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ezlang/interpreter"
)

var update = flag.Bool("update", false, "rewrite the .out files with the actual output")

// yourTurnMarker on the first line of a test script skips it. It marks a
// "your turn" task (see docs/your_turn.md) that isn't done yet.
const yourTurnMarker = "-- your_turn: skip"

// TestScripts runs every tests/scripts/**/*.ez file and compares what it
// prints (output and errors together) with the .out file next to it.
//
// To add a test: write name.ez, run `make update` to create name.out, then
// read name.out to check it's really what you expect. A name.in file gives
// the script input to read, as if typed.
func TestScripts(t *testing.T) {
	var scripts []string
	err := filepath.WalkDir("tests/scripts", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".ez") {
			scripts = append(scripts, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, script := range scripts {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(script), "tests/scripts/"), ".ez")
		t.Run(name, func(t *testing.T) {
			source, err := os.ReadFile(script)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(string(source), yourTurnMarker) {
				t.Skip("your turn task, not done yet (see docs/your_turn.md)")
			}

			// name.in next to the script is what's "typed" while it runs (cmd_ask).
			var input io.Reader
			if typed, err := os.ReadFile(strings.TrimSuffix(script, ".ez") + ".in"); err == nil {
				input = bytes.NewReader(typed)
			}

			var output bytes.Buffer
			runSource(string(source), &output, &output, runOptions{showWarnings: true, input: input, path: script})

			expectedFile := strings.TrimSuffix(script, ".ez") + ".out"
			if *update {
				if err := os.WriteFile(expectedFile, output.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}

			expected, err := os.ReadFile(expectedFile)
			if err != nil {
				t.Fatalf("no expected output yet: run `make update` to create %s", expectedFile)
			}
			if output.String() != string(expected) {
				t.Errorf("output differs from %s\n--- got ---\n%s--- want ---\n%s",
					expectedFile, output.String(), expected)
			}
		})
	}
}

func TestInternalErrorsAreReportedAsEzlangBugs(t *testing.T) {
	var output bytes.Buffer
	// A nil writer makes cmd_print panic inside Go, standing in for a real bug.
	code := runSource(`cmd_print "x"`, nil, &output, runOptions{})
	if code != 1 || !strings.Contains(output.String(), "this is a bug in ezlang, not your code") {
		t.Errorf("got exit code %d and output:\n%s", code, output.String())
	}
}

func TestNoWarnings(t *testing.T) {
	var output bytes.Buffer
	runSource("unused = 1\ncmd_print \"ok\"", &output, &output, runOptions{})
	if output.String() != "ok\n" {
		t.Errorf("with warnings off, want only the output, got:\n%s", output.String())
	}
}

func TestREPL(t *testing.T) {
	typed := strings.Join([]string{
		`x = 5`,
		`x + 1`,          // a value on its own is shown
		`"text"`,         // with quotes, so it's clear it's text
		`cmd_print "hi"`, // gives nothing, so nothing extra is shown
		`define double(n) {`,
		`    output n * 2`,
		`}`,
		`double(x)`,
		`numbers = [1,`,
		`  2]`,
		`cmd_print numbers`,
		`y = nope`, // an error doesn't end the REPL
		`:vars`,
		`cmd_print (3+2) * 3`, // a call without parens gone wrong: an error, and nothing runs
		`math_abs(-2) * 3`,    // no space: a value to show
		`help math_abs`,
		`:quit`,
		`cmd_print "never runs"`,
	}, "\n")

	var out, errOut bytes.Buffer
	in := interpreter.New(&out)
	repl(in, &plainLines{reader: bufio.NewReader(strings.NewReader(typed))}, &out, &errOut)

	want := strings.Join([]string{
		`6`,
		`"text"`,
		`hi`,
		`10`,
		`[1, 2]`,
		`double = <function double>`,
		`numbers = [1, 2]`,
		`x = 5`,
		`6`, // math_abs(-2) * 3 (and nothing from cmd_print (3+2) * 3)
		`math_abs x`,
	}, "\n")
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("output:\n%s\nwant it to start with:\n%s", out.String(), want)
	}
	if strings.Contains(out.String(), "never runs") {
		t.Error(":quit should end the REPL")
	}
	if !strings.Contains(errOut.String(), "'nope' isn't defined") {
		t.Errorf("errors:\n%s", errOut.String())
	}
	if !strings.Contains(errOut.String(), "write cmd_print((3+2) * 3)") {
		t.Errorf("the left-over call isn't explained:\n%s", errOut.String())
	}
}

func TestNeedsMore(t *testing.T) {
	tests := map[string]bool{
		"x = 1":           false,
		"if x {":          true,
		"f(1,":            true,
		"total = 1 +":     true,
		"if x { f 1 }":    false,
		`cmd_print "a {"`: false, // a { inside text doesn't count
	}
	for source, want := range tests {
		if got := needsMore(source); got != want {
			t.Errorf("needsMore(%q) = %v, want %v", source, got, want)
		}
	}
}

// Every example in examples/ must keep working. Left out: the modules in lib/
// folders (they're used by the examples), and examples whose first line says
// what they need that a test doesn't have, like `-- needs: the network`.
func TestExamplesRun(t *testing.T) {
	var examples []string
	err := filepath.WalkDir("examples", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() && entry.Name() == "lib" {
			return filepath.SkipDir
		}
		if err == nil && strings.HasSuffix(path, ".ez") {
			examples = append(examples, path)
		}
		return err
	})
	if err != nil || len(examples) < 20 {
		t.Fatalf("found only %d examples (%v)", len(examples), err)
	}
	for _, example := range examples {
		t.Run(filepath.ToSlash(example), func(t *testing.T) {
			source, err := os.ReadFile(example)
			if err != nil {
				t.Fatal(err)
			}
			if first, _, _ := strings.Cut(string(source), "\n"); strings.HasPrefix(first, "-- needs:") {
				t.Skip(strings.TrimPrefix(first, "-- "))
			}
			var output bytes.Buffer
			if code := runSource(string(source), &output, &output, runOptions{showWarnings: true, path: example}); code != 0 {
				t.Errorf("exit code %d:\n%s", code, output.String())
			}
			if strings.Contains(output.String(), "warning") {
				t.Errorf("an example should have no warnings:\n%s", output.String())
			}
		})
	}
}

func TestProgramArgs(t *testing.T) {
	var output bytes.Buffer
	runSource(`cmd_print program_args()`, &output, &output, runOptions{args: []string{"a", "b c"}})
	if got := output.String(); got != "[\"a\", \"b c\"]\n" {
		t.Errorf("got %q", got)
	}
}

func TestFmtCommand(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.ez")
	if err := os.WriteFile(file, []byte("x=1;cmd_print x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := fmtCommand([]string{"--check", dir}, &out, &errOut); code != 1 || !strings.Contains(out.String(), "a.ez") {
		t.Errorf("--check: code %d, output %q", code, out.String())
	}
	if code := fmtCommand([]string{dir}, &out, &errOut); code != 0 {
		t.Errorf("fmt: code %d, errors %q", code, errOut.String())
	}
	formatted, _ := os.ReadFile(file)
	if string(formatted) != "x = 1\ncmd_print x\n" {
		t.Errorf("got %q", formatted)
	}
	if code := fmtCommand([]string{"--check", file}, &out, &errOut); code != 0 {
		t.Errorf("--check after fmt: code %d", code)
	}
}
