package main

import (
	"bytes"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		name := strings.TrimSuffix(strings.TrimPrefix(script, "tests/scripts/"), ".ez")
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
			runSource(string(source), &output, &output, runOptions{showWarnings: true, input: input})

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
