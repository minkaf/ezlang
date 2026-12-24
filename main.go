// ezlang runs .ez scripts.
//
//	ezlang file.ez            run a script
//	ezlang --tokens file.ez   show the tokens (debugging the lexer)
//	ezlang --ast file.ez      show the tree (debugging the parser)
//	ezlang --trace file.ez    show each statement as it runs
//	ezlang --no-warnings f.ez don't show warnings
//	ezlang build file.ez      make a program that runs it without ezlang (--for windows: for another OS)
//	ezlang fmt file.ez        write it in the one ezlang style (--check: only say if it isn't)
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"ezlang/ast"
	"ezlang/check"
	"ezlang/interpreter"
	"ezlang/lexer"
	"ezlang/parser"
	"ezlang/report"
)

// version is the release this is. Change it when making a release.
const version = "0.1.0"

func main() {
	// A program made with `ezlang build` carries a script: it runs that.
	if script, found := embeddedScript(); found {
		os.Exit(runBuilt(script, os.Stdout, os.Stderr))
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main without the os.Exit, so it can be tested. Returns the exit code:
// 0 = fine, 1 = the script had an error, 2 = ezlang was used wrongly.
func run(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "build" {
		return buildCommand(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "fmt" {
		return fmtCommand(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "run" {
		args = args[1:] // ezlang run file.ez is ezlang file.ez
	}

	flags := flag.NewFlagSet("ezlang", flag.ContinueOnError)
	flags.SetOutput(errOut)
	showTokens := flags.Bool("tokens", false, "show the tokens instead of running")
	showTree := flags.Bool("ast", false, "show the parsed tree instead of running")
	trace := flags.Bool("trace", false, "show each statement as it runs")
	noWarnings := flags.Bool("no-warnings", false, "don't show warnings (like variables that are never used)")
	showVersion := flags.Bool("version", false, "show which version of ezlang this is")
	flags.Usage = func() {
		fmt.Fprintln(errOut, "usage: ezlang [--tokens | --ast | --trace | --no-warnings] file.ez")
		fmt.Fprintln(errOut, "       ezlang build [--for windows|linux|mac] [--arch amd64|arm64] [-o name] file.ez")
		fmt.Fprintln(errOut, "       ezlang fmt [--check] file.ez folder ...")
		fmt.Fprintln(errOut, "       ezlang                (the REPL)")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(out, "ezlang", version)
		return 0
	}

	if flags.NArg() == 0 {
		return runREPL(os.Stdin, out, errOut)
	}

	path := flags.Arg(0)
	content, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(errOut, "can't read %s: %v\n", path, err)
		return 1
	}
	source := string(content)

	switch {
	case *showTokens:
		printTokens(source, out)
		return 0
	case *showTree:
		return printTree(source, out, errOut)
	}

	options := runOptions{showWarnings: !*noWarnings, input: os.Stdin, args: flags.Args()[1:], path: path}
	if *trace {
		options.trace = errOut
	}
	// Colors and cursor control only when the output really is a terminal
	// (not a file), so a file gets just the text.
	options.terminal = terminalOf(out)
	return runSource(source, out, errOut, options)
}

// runOptions are the settings of one run. The zero value is a plain run:
// no tracing, no warnings, no input, not a terminal.
type runOptions struct {
	trace        io.Writer // where --trace goes (nil: no tracing)
	showWarnings bool
	input        io.Reader                         // what cmd_ask reads (nil: nothing)
	terminal     *os.File                          // the terminal the output goes to (nil: not a terminal)
	args         []string                          // the words after the script's name, for program_args
	path         string                            // the script's file, so its uses are found from its folder
	readModule   func(path string) ([]byte, error) // how modules are read (nil: from disk)
}

// runSource parses, checks and runs a whole script.
func runSource(source string, out, errOut io.Writer, options runOptions) (exitCode int) {
	// A Go panic means a bug in ezlang itself. Say so clearly, so nobody
	// spends time looking for a mistake in their script.
	defer func() {
		if problem := recover(); problem != nil {
			fmt.Fprintln(errOut, "internal error: this is a bug in ezlang, not your code")
			fmt.Fprintf(errOut, "details: %v\n", problem)
			if os.Getenv("EZ_DEBUG") == "1" {
				fmt.Fprintf(errOut, "%s", debug.Stack())
			} else {
				fmt.Fprintln(errOut, "(run with EZ_DEBUG=1 to see the Go stack trace)")
			}
			exitCode = 1
		}
	}()

	program, errors := parser.Parse(source)
	if len(errors) > 0 {
		printErrors(source, errors, errOut)
		return 1
	}

	in := interpreter.New(out)
	in.Trace = options.trace
	in.Input = options.input
	in.ErrOut = errOut
	in.Args = options.args
	in.MainFile = options.path
	in.UserAgent = "ezlang/" + version
	in.ShowError = func(err *report.Error) { printRunError(in, source, err, errOut) }
	if options.readModule != nil {
		in.ReadModule = options.readModule
	}
	if options.terminal != nil {
		setUpTerminal(in, options.terminal)
		defer in.RestoreTerminal()
	}

	problems, warnings := check.Program(program, in.CanFailBuiltins())
	if options.showWarnings && len(warnings) > 0 {
		printErrors(source, warnings, errOut)
		fmt.Fprintln(errOut)
	}
	if len(problems) > 0 {
		printErrors(source, problems, errOut)
		return 1
	}

	if err := in.Run(program); err != nil {
		printRunError(in, source, err, errOut)
		return 1
	}
	return 0
}

func printErrors(source string, errors []*report.Error, errOut io.Writer) {
	for i, err := range errors {
		if i > 0 {
			fmt.Fprintln(errOut)
		}
		fmt.Fprint(errOut, report.Format(source, err))
	}
}

// printTokens shows one token per line: position, type, text.
func printTokens(source string, out io.Writer) {
	lex := lexer.New(source)
	for {
		token := lex.NextToken()
		position := fmt.Sprintf("%d:%d", token.Start.Line, token.Start.Column)
		fmt.Fprintf(out, "%-7s %-13s %q\n", position, token.Type, token.Literal)
		if token.Type == lexer.EOF {
			return
		}
	}
}

// printTree shows the parsed tree, even when there are errors (the tree is
// then missing the broken statements), followed by the errors.
func printTree(source string, out, errOut io.Writer) int {
	program, errors := parser.Parse(source)
	fmt.Fprint(out, ast.Tree(program))
	if len(errors) > 0 {
		fmt.Fprintln(errOut)
		printErrors(source, errors, errOut)
		return 1
	}
	return 0
}

// printRunError shows an error that happened while running: in the file
// being run (source), or in one of the modules it uses.
func printRunError(in *interpreter.Interpreter, source string, err *report.Error, errOut io.Writer) {
	if err.File != "" {
		if moduleSource, found := in.SourceOf(err.File); found {
			source = moduleSource
		}
	}
	printErrors(source, []*report.Error{err}, errOut)
}
