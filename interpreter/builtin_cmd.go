package interpreter

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The cmd_ family: everything that works with the terminal (design.md §10).
//
// When the output isn't a real terminal (it goes to a file, or a test),
// there are no colors, and clearing, moving the cursor and beeping do
// nothing, so the file gets just the text.
func cmdBuiltins() []*Builtin {
	return []*Builtin{
		{
			Name: "cmd_print",
			Doc: "Shows a value in the cmd window (the terminal), then moves to the next line " +
				"(new_line = false stays on the same line). It can add color and style.",
			Params: []Param{
				{Name: "text", Aliases: []string{"text_to_show"}, Doc: "what to show; any value works"},
				{Name: "color", Doc: `the text color: a name like "red", or hex like "#ff8800"`, Default: Null{}},
				{Name: "background", Doc: "the color behind the text", Default: Null{}},
				{Name: "bold", Doc: "true for thick letters", Default: Boolean{Value: false}},
				{Name: "underline", Doc: "true to draw a line under the text", Default: Boolean{Value: false}},
				// Last, so adding it didn't change what plain (unnamed) values mean.
				{Name: "new_line", Doc: "false to stay on the same line, so the next print carries on there", Default: Boolean{Value: true}},
			},
			Example: "cmd_print \"hello world\"\ncmd_print \"careful!\", color = \"red\", bold = true\n" +
				"cmd_print \"Loading\", new_line = false\ncmd_print \"...done\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				style, err := in.style("cmd_print", args[1], args[2], args[3], args[4])
				if err != nil {
					return nil, err
				}
				newLine, isBoolean := args[5].(Boolean)
				if !isBoolean {
					return nil, wrongType("cmd_print", "new_line", "true or false", args[5])
				}
				in.writeStyled(Show(args[0]), style)
				if newLine.Value {
					fmt.Fprintln(in.out)
				}
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_print_rainbow",
			Doc:     "Shows text with every letter in the next color of the rainbow.",
			Params:  []Param{{Name: "text", Doc: "what to show"}},
			Example: `cmd_print_rainbow "hello world"`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				rainbow := []string{"red", "orange", "yellow", "green", "blue", "purple"}
				i := 0
				for _, letter := range Show(args[0]) {
					if unicode.IsSpace(letter) {
						fmt.Fprint(in.out, string(letter))
						continue
					}
					in.writeStyled(string(letter), in.colorCode(namedColors[rainbow[i%len(rainbow)]], false))
					i++
				}
				fmt.Fprintln(in.out)
				return Null{}, nil
			},
		},
		{
			Name: "cmd_ask",
			Doc: "Shows a question and waits for a line to be typed. Gives back what was typed, as text. " +
				"With a default, pressing Enter alone gives the default.",
			Params: []Param{
				{Name: "question", Doc: "what to ask", Default: String{Text: ""}},
				{Name: "default", Doc: "the answer when nothing is typed; it's shown after the question", Default: Null{}},
			},
			Example: "name = cmd_ask(\"What's your name?\", default = \"Ana\")\ncmd_print \"Hello ${name}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				question := args[0]
				_, noDefault := args[1].(Null)
				if !noDefault {
					question = String{Text: strings.TrimRight(Show(question), " ") + " (" + Show(args[1]) + ")"}
				}
				answer, err := in.ask("cmd_ask", question)
				if err != nil {
					return nil, err
				}
				if answer == "" && !noDefault {
					return String{Text: Show(args[1])}, nil
				}
				return String{Text: answer}, nil
			},
		},
		{
			Name:    "cmd_ask_number",
			Doc:     "Shows a question and waits for a number to be typed. It asks again until what's typed is a number.",
			Params:  []Param{{Name: "question", Doc: "what to ask", Default: String{Text: ""}}},
			Example: "age = cmd_ask_number(\"How old are you?\")\ncmd_print \"Next year you'll be ${age + 1}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				for {
					answer, err := in.ask("cmd_ask_number", args[0])
					if err != nil {
						return nil, err
					}
					trimmed := strings.TrimSpace(answer)
					if whole, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
						return Number{Int: whole}, nil
					}
					if decimal, err := strconv.ParseFloat(trimmed, 64); err == nil {
						return Number{IsDecimal: true, Float: decimal}, nil
					}
					fmt.Fprintln(in.out, "That isn't a number. Please type a number, like 42.")
				}
			},
		},
		{
			Name:    "cmd_clear",
			Doc:     "Clears the cmd window and puts the cursor at the top left.",
			Example: "cmd_clear()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if in.screen != nil {
					in.clearScreen() // a screen of cmd_screen_start: an empty frame
					return Null{}, nil
				}
				in.control("\x1b[2J\x1b[H")
				return Null{}, nil
			},
		},
		{
			Name: "cmd_move_cursor",
			Doc:  "Moves the cursor, so the next print starts there. x = 0, y = 0 is the top left. For terminal games.",
			Params: []Param{
				{Name: "x", Aliases: []string{"column"}, Doc: "how far from the left, starting at 0"},
				{Name: "y", Aliases: []string{"row"}, Doc: "how far from the top, starting at 0"},
			},
			Example: "cmd_move_cursor x = 0, y = 0\ncmd_print \"top left\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				x, err := asWhole("cmd_move_cursor", "x", args[0])
				if err != nil {
					return nil, err
				}
				y, err := asWhole("cmd_move_cursor", "y", args[1])
				if err != nil {
					return nil, err
				}
				if x < 0 || y < 0 {
					return nil, fmt.Errorf("cmd_move_cursor: x and y start at 0, so they can't be negative")
				}
				in.control(fmt.Sprintf("\x1b[%d;%dH", y+1, x+1)) // the terminal counts from 1
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_hide_cursor",
			Doc:     "Hides the blinking cursor, so a game doesn't flicker. It comes back when the program ends.",
			Example: "cmd_hide_cursor()\ncmd_show_cursor()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				in.control("\x1b[?25l")
				in.cursorHidden = in.Terminal
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_show_cursor",
			Doc:     "Shows the cursor again, after cmd_hide_cursor.",
			Example: "cmd_show_cursor()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				in.control("\x1b[?25h")
				in.cursorHidden = false
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_wait",
			Aliases: []string{"cmd_sleep"},
			Doc:     "Waits a while before going on. Decimals work: cmd_wait 0.5 is half a second.",
			Params:  []Param{{Name: "seconds", Doc: "how long to wait"}},
			Example: "cmd_wait 0.01",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				seconds, err := asNumber("cmd_wait", "seconds", args[0])
				if err != nil {
					return nil, err
				}
				if seconds.asFloat() < 0 {
					return nil, fmt.Errorf("cmd_wait can't wait a negative time (%s seconds)", Show(seconds))
				}
				time.Sleep(time.Duration(seconds.asFloat() * float64(time.Second)))
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_size",
			Doc:     "The size of the cmd window, in letters: size.width across and size.height down.",
			Example: "size = cmd_size()\ncmd_print \"${size.width} by ${size.height}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				width, height := in.windowSize()
				return &Data{Group: in.sizeGroup, Values: []Value{Number{Int: int64(width)}, Number{Int: int64(height)}}}, nil
			},
		},
		{
			Name: "cmd_read_key",
			Doc: "The key pressed since the last look, as text (\"a\", \"space\", \"up\", ...), or null if none was. " +
				"It doesn't wait, so a game can keep going.",
			Example: "key = cmd_read_key()\nif key == \"q\" { cmd_print \"bye\" }",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if err := in.startKeys("cmd_read_key"); err != nil {
					return nil, err
				}
				if key, pressed, _ := in.keyboard.nextKey(false); pressed {
					return String{Text: in.mouseFromKey(key)}, nil
				}
				return Null{}, nil
			},
		},
		{
			Name: "cmd_wait_key",
			Doc: "Waits for a key to be pressed, and gives it as text: \"a\", \"A\", \"7\", \"space\", \"enter\", " +
				"\"escape\", \"tab\", \"backspace\", \"up\", \"down\", \"left\", \"right\", \"ctrl+a\" ...",
			Example: "cmd_print \"Press a key\"\nkey = cmd_wait_key()\ncmd_print \"You pressed ${key}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if err := in.startKeys("cmd_wait_key"); err != nil {
					return nil, err
				}
				key, pressed, _ := in.keyboard.nextKey(true)
				if !pressed {
					return nil, fmt.Errorf("cmd_wait_key: the input ended, so no key can come")
				}
				return String{Text: in.mouseFromKey(key)}, nil
			},
		},
		{
			Name:    "cmd_beep",
			Doc:     "Makes the terminal beep (if its sound is on).",
			Example: "cmd_beep()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				in.control("\a")
				return Null{}, nil
			},
		},
	}
}

// style turns cmd_print's color, background, bold and underline into
// escape codes ("" for plain text).
func (in *Interpreter) style(builtin string, color, background, bold, underline Value) (string, error) {
	var codes strings.Builder
	for _, layer := range []struct {
		value      Value
		param      string
		background bool
	}{{color, "color", false}, {background, "background", true}} {
		if _, isNull := layer.value.(Null); isNull {
			continue
		}
		c, err := parseColor(builtin, layer.param, layer.value)
		if err != nil {
			return "", err
		}
		codes.WriteString(in.colorCode(c, layer.background))
	}
	for _, flag := range []struct {
		value Value
		param string
		code  string
	}{{bold, "bold", "\x1b[1m"}, {underline, "underline", "\x1b[4m"}} {
		on, isBoolean := flag.value.(Boolean)
		if !isBoolean {
			return "", wrongType(builtin, flag.param, "true or false", flag.value)
		}
		if on.Value {
			codes.WriteString(flag.code)
		}
	}
	return codes.String(), nil
}

// writeStyled writes text in a style, and resets the style after it. On
// something that isn't a terminal, the style is left out.
func (in *Interpreter) writeStyled(text, style string) {
	if style == "" || !in.Terminal || in.NoColor {
		fmt.Fprint(in.out, text)
		return
	}
	fmt.Fprint(in.out, style+text+resetStyle)
}

// control writes a terminal control code, only to a real terminal.
func (in *Interpreter) control(code string) {
	if in.Terminal {
		fmt.Fprint(in.out, code)
	}
}

// ask shows a question and reads one line of input.
func (in *Interpreter) ask(builtin string, question Value) (string, error) {
	text := Show(question)
	if text != "" && !strings.HasSuffix(text, " ") {
		text += " " // so the answer doesn't stick to the question
	}
	fmt.Fprint(in.out, text)

	if in.keyboard != nil && in.keyboard.keys != nil {
		// A game reads the keyboard key by key now, so the line is put
		// together from its keys, showing them as they're typed.
		var line string
		_, err := in.withKeys(builtin, func(next func() (string, error)) error {
			var err error
			line, err = in.lineFromKeys(next, false)
			return err
		})
		return line, err
	}
	if in.Input == nil {
		return "", fmt.Errorf("%s: this program has no input to read from", builtin)
	}
	if in.inputReader == nil {
		in.inputReader = bufio.NewReader(in.Input)
	}
	line, err := in.inputReader.ReadString('\n')
	if err == io.EOF && line == "" {
		fmt.Fprintln(in.out) // so the error doesn't start right after the question
		return "", fmt.Errorf("%s: the input ended, so there's nothing more to read", builtin)
	}
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("%s couldn't read the input: %v", builtin, err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// RestoreTerminal puts the terminal back the way it was: the cursor shown,
// colors reset. main calls it when the program ends, even on Ctrl+C.
func (in *Interpreter) RestoreTerminal() {
	in.leaveScreen()
	if in.rawRestore != nil { // the keyboard back to reading whole lines
		in.rawRestore()
		in.rawRestore = nil
		if lines, isWrapped := in.out.(*newLineWriter); isWrapped {
			in.out = lines.to
		}
	}
	if in.cursorHidden {
		in.control("\x1b[?25h")
		in.cursorHidden = false
	}
	if in.Terminal {
		fmt.Fprint(in.out, resetStyle)
	}
}
