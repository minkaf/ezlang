package interpreter

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// The program_ family: other programs, and this program's own arguments
// (design.md §10). Running a program can fail (it may not be installed, or
// end with an error), so program_run and program_output need attempt.
func programBuiltins() []*Builtin {
	commandParam := Param{Name: "command", Doc: `the program and its words, like "git status", or a list: ["git", "status"]`}

	return []*Builtin{
		{
			Name:    "program_run",
			CanFail: true,
			Doc: "Runs another program. What it prints shows as it runs. It fails if the program isn't there, " +
				"or ends with an error (an exit code other than 0).",
			Params:  []Param{commandParam},
			Example: "attempt program_run \"go version\" else null",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				command, err := in.command("program_run", args[0])
				if err != nil {
					return nil, err
				}
				command.Stdin = in.Input
				command.Stdout = in.out
				command.Stderr = in.ErrOut // nil throws it away
				return Null{}, programProblem(command.Run(), command, "")
			},
		},
		{
			Name:    "program_output",
			CanFail: true,
			Doc: "Runs another program and gives back what it printed, as text (without the last newline). " +
				"It fails like program_run.",
			Params:  []Param{commandParam},
			Example: "version = attempt program_output(\"go version\") else \"no Go here\"\ncmd_print version",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				command, err := in.command("program_output", args[0])
				if err != nil {
					return nil, err
				}
				var output, errorOutput bytes.Buffer
				command.Stdout = &output
				command.Stderr = &errorOutput
				if err := programProblem(command.Run(), command, errorOutput.String()); err != nil {
					return nil, err
				}
				return String{Text: strings.TrimRight(output.String(), "\r\n")}, nil
			},
		},
		{
			Name:    "program_args",
			Aliases: []string{"program_arguments"},
			Doc:     "The words typed after the script's name: ezlang tool.ez a b gives [\"a\", \"b\"].",
			Example: "words = program_args()\ncmd_print \"got ${list_size(words)} words\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list := &List{}
				for _, arg := range in.Args {
					list.Items = append(list.Items, String{Text: arg})
				}
				return list, nil
			},
		},
		{
			Name:    "program_env",
			Doc:     "An environment variable, like \"HOME\" or \"PATH\", as text. Gives null if it isn't set.",
			Params:  []Param{{Name: "name", Doc: "the variable's name"}},
			Example: "home = program_env(\"HOME\")\ncmd_print home != null",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				name, err := asText("program_env", "name", args[0])
				if err != nil {
					return nil, err
				}
				if value, found := os.LookupEnv(name); found {
					return String{Text: value}, nil
				}
				return Null{}, nil
			},
		},
	}
}

// command makes the program to run from text ("git commit -m \"hi\"") or a
// list of words (["git", "commit", "-m", "hi"]). No shell is used, so it
// works the same on every OS.
func (in *Interpreter) command(builtin string, value Value) (*exec.Cmd, error) {
	var words []string
	switch v := value.(type) {
	case String:
		var err error
		if words, err = splitWords(v.Text); err != nil {
			return nil, fmt.Errorf("%s: %v", builtin, err)
		}
	case *List:
		for _, item := range v.Items {
			word, isText := item.(String)
			if !isText {
				return nil, fmt.Errorf("%s: every word in the list must be text, but one is %s", builtin, aType(item))
			}
			words = append(words, word.Text)
		}
	default:
		return nil, wrongType(builtin, "command", `text like "git status", or a list of words`, value)
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("%s needs a program to run, but the command is empty", builtin)
	}
	return exec.Command(words[0], words[1:]...), nil
}

// splitWords splits a command into words at spaces. Quotes ("..." or '...')
// keep spaces inside one word: `git commit -m "hi there"` is 4 words.
func splitWords(command string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune // the quote we're inside, or 0
	for _, ch := range command {
		switch {
		case quote != 0 && ch == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(ch)
		case ch == '"' || ch == '\'':
			quote, inWord = ch, true
		case ch == ' ' || ch == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(ch)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("a %c in the command is never closed", quote)
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}

// programProblem turns what happened when running a program into a failure
// in plain words (nil if it went fine). errorOutput is what it printed on
// stderr, if that was caught.
func programProblem(err error, command *exec.Cmd, errorOutput string) error {
	if err == nil {
		return nil
	}
	name := command.Args[0]
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		message := fmt.Sprintf("%s ended with exit code %d", name, exit.ExitCode())
		if said := strings.TrimSpace(errorOutput); said != "" {
			message += ": " + said
		}
		return failed("%s", message)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return failed("there's no program called %q here (is it installed?)", name)
	}
	return failed("couldn't run %s: %v", name, err)
}
