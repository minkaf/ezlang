package interpreter

import "fmt"

// The cmd_ family: everything that works with the terminal (design.md §10).
func cmdBuiltins() []*Builtin {
	return []*Builtin{
		{
			Name: "cmd_print",
			Doc:  "Shows a value in the cmd window (the terminal), then moves to the next line.",
			Params: []Param{
				{Name: "text", Aliases: []string{"text_to_show"}, Doc: "what to show; any value works"},
			},
			Example: `cmd_print "hello world"`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				fmt.Fprintln(in.out, Show(args[0]))
				return Null{}, nil
			},
		},
	}
}
