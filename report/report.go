// Package report holds the one error type used by the parser and the
// interpreter, and formats errors so they point at the code that caused them.
package report

import (
	"fmt"
	"strings"

	"ezlang/lexer"
)

type Error struct {
	Message string
	Hint    string // optional: how to fix it
	Start   lexer.Position
	End     lexer.Position

	// Extra lines shown after the hint, like which function call the error
	// happened in.
	Notes []string
	// File is the module the error is in, like "tools/my_tools.ez"; "" means
	// the file being run. FileKnown says File has been worked out: an error
	// gets its file where it leaves a function or a module (the first one
	// wins), so code from one file called by another still shows its own.
	File      string
	FileKnown bool

	// Failure marks a failure (design.md §12): the world didn't cooperate,
	// and `attempt` may handle it. Every other error is a mistake, which always
	// stops the program. FailedIn is the function that failed.
	Failure  bool
	FailedIn string
	// Warning marks something worth fixing that doesn't stop the program
	// (like a variable that is never used).
	Warning bool
}

func (e *Error) Error() string {
	return e.Message
}

// Format shows the error like this:
//
//	error on line 4:
//	    cmd_print helth
//	              ^^^^^
//	'helth' isn't defined.
//	hint: check the spelling
func Format(source string, e *Error) string {
	var b strings.Builder

	if e.Start.Line == 0 { // no position known
		fmt.Fprintf(&b, "%s: %s\n", e.kind(), e.Message)
	} else {
		line := sourceLine(source, e.Start.Line)
		// Tabs are shown as 4 spaces in both lines, so the ^^^ marker lines up.
		before := expandTabs(firstRunes(line, e.Start.Column-1))

		if e.File != "" {
			fmt.Fprintf(&b, "%s in %s on line %d:\n", e.kind(), e.File, e.Start.Line)
		} else {
			fmt.Fprintf(&b, "%s on line %d:\n", e.kind(), e.Start.Line)
		}
		fmt.Fprintf(&b, "    %s\n", expandTabs(line))
		fmt.Fprintf(&b, "    %s%s\n", strings.Repeat(" ", len([]rune(before))), strings.Repeat("^", markerWidth(line, e)))
		fmt.Fprintf(&b, "%s\n", e.Message)
	}

	if e.Hint != "" {
		fmt.Fprintf(&b, "hint: %s\n", e.Hint)
	}
	for _, note := range e.Notes {
		fmt.Fprintf(&b, "%s\n", note)
	}
	return b.String()
}

func sourceLine(source string, lineNumber int) string {
	lines := strings.Split(source, "\n")
	if lineNumber > len(lines) {
		return ""
	}
	return strings.TrimRight(lines[lineNumber-1], "\r")
}

// markerWidth is how many ^ to draw. An error that continues onto later lines
// is underlined to the end of its first line.
func markerWidth(line string, e *Error) int {
	width := 1
	if e.End.Line == e.Start.Line {
		width = e.End.Column - e.Start.Column
	} else if e.End.Line > e.Start.Line {
		width = len([]rune(line)) - e.Start.Column + 1
	}
	return max(width, 1)
}

func firstRunes(s string, n int) string {
	runes := []rune(s)
	if n > len(runes) {
		n = len(runes)
	}
	if n < 0 {
		n = 0
	}
	return string(runes[:n])
}

func expandTabs(s string) string {
	return strings.ReplaceAll(s, "\t", "    ")
}

// kind is the first word of the message: "error" or "warning".
func (e *Error) kind() string {
	if e.Warning {
		return "warning"
	}
	return "error"
}

// InFile records which file an error is in, unless that's known already.
func (e *Error) InFile(file string) {
	if !e.FileKnown {
		e.File, e.FileKnown = file, true
	}
}
