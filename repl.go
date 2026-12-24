package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"ezlang/check"
	"ezlang/interpreter"
	"ezlang/lexer"
	"ezlang/parser"
	"ezlang/report"

	"golang.org/x/term"
)

// The REPL (`ezlang` with no file): type code, see what it does. A line that
// works out a value shows it. Code over several lines (an open { or ( ) is
// read until it's complete. Commands start with a colon.

const replHelp = `Type ezlang code and press Enter to run it. A value on its own shows it: 1 + 2
Code with an open { or ( goes on to the next line until it's closed.
  help          what ezlang has (help cmd_print, help list, help repeat, ...)
  :vars         show your variables
  :tokens code  show the tokens of some code
  :ast code     show the tree of some code
  :quit         leave (or Ctrl+D)
`

// lineReader reads one line of input, showing a prompt first.
type lineReader interface {
	readLine(prompt string) (string, error)
}

func runREPL(input *os.File, out, errOut io.Writer) int {
	in := interpreter.New(out)
	in.Input = input

	var lines lineReader = &plainLines{reader: bufio.NewReader(input)}
	interactive := term.IsTerminal(int(input.Fd()))
	if file, isFile := out.(*os.File); isFile && term.IsTerminal(int(file.Fd())) {
		enableTerminalColors(file)
		setUpTerminal(in, file)
		defer in.RestoreTerminal()
		if interactive {
			lines = newTerminalLines(input, file)
		}
	}
	if interactive {
		fmt.Fprintln(out, "ezlang. Type code to run it, :help for help, :quit to leave.")
	}
	repl(in, lines, out, errOut)
	return 0
}

// repl is the loop itself, apart from the terminal, so it can be tested.
func repl(in *interpreter.Interpreter, lines lineReader, out, errOut io.Writer) {
	for {
		source, err := readInput(lines)
		if err != nil {
			fmt.Fprintln(out)
			return // Ctrl+D, or the input ended
		}
		trimmed := strings.TrimSpace(source)
		switch {
		case trimmed == "":
			continue
		case trimmed == ":quit" || trimmed == ":q" || trimmed == "exit" || trimmed == "quit":
			return
		case trimmed == ":help":
			fmt.Fprint(out, replHelp)
			continue
		case trimmed == ":vars":
			fmt.Fprint(out, in.ShowVariables())
			continue
		case strings.HasPrefix(trimmed, ":tokens "):
			printTokens(strings.TrimPrefix(trimmed, ":tokens "), out)
			continue
		case strings.HasPrefix(trimmed, ":ast "):
			printTree(strings.TrimPrefix(trimmed, ":ast "), out, errOut)
			continue
		case strings.HasPrefix(trimmed, ":"):
			fmt.Fprintf(errOut, "unknown command %s (type :help to see the commands)\n", trimmed)
			continue
		}
		runInput(in, source, errOut)
	}
}

// readInput reads one complete input: one line, or more while the code is
// unfinished (an open bracket, or a line ending in a comma or an operator).
func readInput(lines lineReader) (string, error) {
	source, err := lines.readLine("> ")
	if err != nil {
		return "", err
	}
	for needsMore(source) {
		more, err := lines.readLine("... ")
		if err != nil {
			return source, nil // run what there is; it will say what's missing
		}
		source += "\n" + more
	}
	return source, nil
}

// needsMore says whether code is unfinished: a ( [ { still open, or the last
// token is one that the code must go on after.
func needsMore(source string) bool {
	lex := lexer.New(source)
	depth := 0
	var last lexer.TokenType
	for {
		token := lex.NextToken()
		switch token.Type {
		case lexer.EOF:
			if depth > 0 {
				return true
			}
			switch last {
			case lexer.COMMA, lexer.ASSIGN, lexer.ARROW, lexer.WITH, lexer.AND, lexer.OR,
				lexer.PLUS, lexer.MINUS, lexer.STAR, lexer.SLASH, lexer.DOUBLE_SLASH, lexer.PERCENT, lexer.CARET:
				return true
			}
			return false
		case lexer.ILLEGAL:
			return false // a broken string: run it, so the error shows
		case lexer.LPAREN, lexer.LBRACKET, lexer.LBRACE:
			depth++
		case lexer.RPAREN, lexer.RBRACKET, lexer.RBRACE:
			depth--
		}
		if token.Type != lexer.NEWLINE && token.Type != lexer.COMMENT {
			last = token.Type
		}
	}
}

// runInput parses, checks and runs one input, and shows any errors.
// Warnings aren't shown in the REPL: a variable set now is often used later.
func runInput(in *interpreter.Interpreter, source string, errOut io.Writer) {
	program, errors := parser.ParseInteractive(source)
	if len(errors) > 0 {
		printErrors(source, errors, errOut)
		return
	}
	if problems, _ := check.Program(program, in.CanFailBuiltins()); len(problems) > 0 {
		printErrors(source, problems, errOut)
		return
	}
	if err := in.RunInteractive(program); err != nil {
		printErrors(source, []*report.Error{err}, errOut)
	}
}

// plainLines reads lines from input that isn't a terminal (like a file piped
// in). There's no prompt: nobody is typing.
type plainLines struct {
	reader *bufio.Reader
}

func (p *plainLines) readLine(prompt string) (string, error) {
	line, err := p.reader.ReadString('\n')
	if err == io.EOF && line != "" {
		return strings.TrimRight(line, "\r\n"), nil
	}
	return strings.TrimRight(line, "\r\n"), err
}

// terminalLines reads lines typed at a terminal, with editing and history
// (arrow keys) from golang.org/x/term. The terminal is only in raw mode
// while a line is being typed, so programs run in the normal mode.
type terminalLines struct {
	fd       int
	terminal *term.Terminal
}

func newTerminalLines(input, output *os.File) *terminalLines {
	screen := struct {
		io.Reader
		io.Writer
	}{input, output}
	return &terminalLines{fd: int(input.Fd()), terminal: term.NewTerminal(screen, "> ")}
}

func (t *terminalLines) readLine(prompt string) (string, error) {
	state, err := term.MakeRaw(t.fd)
	if err != nil {
		return "", err
	}
	defer func() { _ = term.Restore(t.fd, state) }()
	t.terminal.SetPrompt(prompt)
	return t.terminal.ReadLine()
}
