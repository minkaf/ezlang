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
