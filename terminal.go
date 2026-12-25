package main

import (
	"os"
	"os/signal"

	"ezlang/interpreter"

	"golang.org/x/term"
)

// setUpTerminal tells the interpreter what the terminal can do, and makes
// Ctrl+C leave the terminal tidy (design.md §13): a game that hid the
// cursor or left a color on would otherwise leave the terminal that way.
func setUpTerminal(in *interpreter.Interpreter, terminal *os.File) {
	in.Terminal = true
	colorTerm := os.Getenv("COLORTERM")
	in.TrueColor = colorTerm == "truecolor" || colorTerm == "24bit"
	in.NoColor = os.Getenv("NO_COLOR") != "" // https://no-color.org
	in.TerminalSize = func() (int, int, bool) {
		width, height, err := term.GetSize(int(terminal.Fd()))
		return width, height, err == nil
	}

	// Key-by-key reading, for cmd_read_key (only when the keyboard is a
	// terminal too). Raw mode turns Ctrl+C into a key, so the interpreter
	// calls OnInterrupt for it, which puts everything back and stops.
	if isTerminal(os.Stdin) {
		keyboard := int(os.Stdin.Fd())
		var rawState *term.State
		in.RawMode = func() func() {
			state, err := term.MakeRaw(keyboard)
			if err != nil {
				return nil
			}
			rawState = state
			return func() { _ = term.Restore(keyboard, state) }
		}
		in.OnInterrupt = func() {
			in.RestoreTerminal() // also leaves a full screen and turns the mouse off
			if rawState != nil {
				_ = term.Restore(keyboard, rawState)
			}
			_, _ = terminal.WriteString("\x1b[0m\x1b[?25h\r\n") // colors off, cursor back
			os.Exit(130)
		}
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	go func() {
		<-stop
		in.RestoreTerminal()
		_, _ = terminal.WriteString("\n")
		os.Exit(130) // the usual exit code after Ctrl+C
	}()
}

func isTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}
