package interpreter

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Interactive scripts, in the cmd_ family: cmd_choose, cmd_confirm,
// cmd_ask_secret, cmd_show_table and cmd_progress (design.md §10). They read
// top to bottom like cmd_ask; there's no screen to manage.
//
// At a terminal, cmd_choose, cmd_confirm and cmd_ask_secret read the
// keyboard key by key, but only while they wait (withKeys), so cmd_ask still
// works after them. Otherwise (a file, a pipe, a test) they read lines.
func promptBuiltins() []*Builtin {
	questionParam := Param{Name: "question", Doc: "what to ask"}
	return []*Builtin{
		{
			Name: "cmd_choose",
			Doc: "Shows a menu of options under a question: up and down (or k and j) move, Enter chooses. " +
				"Gives back the option chosen.",
			Params: []Param{
				questionParam,
				{Name: "options", Doc: "a list of what to choose from"},
			},
			Example: "color = cmd_choose(\"Which color?\", [\"red\", \"green\", \"blue\"])\ncmd_print \"You chose ${color}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				options, err := asList("cmd_choose", "options", args[1])
				if err != nil {
					return nil, err
				}
				if len(options.Items) == 0 {
					return nil, fmt.Errorf("cmd_choose needs at least one option to choose from, but the list is empty")
				}
				question := Show(args[0])
				var labels []string
				for _, option := range options.Items {
					labels = append(labels, Show(option))
				}
				var chosen int
				atTerminal, err := in.withKeys("cmd_choose", func(next func() (string, error)) error {
					chosen, err = in.menu(question, labels, next)
					return err
				})
				if !atTerminal {
					chosen, err = in.chooseByLine(question, labels)
				}
				if err != nil {
					return nil, err
				}
				return options.Items[chosen], nil
			},
		},
		{
			Name:    "cmd_confirm",
			Doc:     "Asks a yes-or-no question: y gives true, n gives false.",
			Params:  []Param{questionParam},
			Example: "if cmd_confirm(\"Start again?\") {\n    cmd_print \"Here we go\"\n}",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				question := Show(args[0]) + " (y/n)"
				var answer bool
				atTerminal, err := in.withKeys("cmd_confirm", func(next func() (string, error)) error {
					fmt.Fprint(in.out, question+" ")
					for {
						key, err := next()
						if err != nil {
							fmt.Fprintln(in.out)
							return err
						}
						if key == "y" || key == "Y" || key == "n" || key == "N" {
							answer = key == "y" || key == "Y"
							fmt.Fprintln(in.out, map[bool]string{true: "yes", false: "no"}[answer])
							return nil
						}
					}
				})
				if atTerminal {
					return Boolean{Value: answer}, err
				}
				for {
					typed, err := in.ask("cmd_confirm", String{Text: question})
					if err != nil {
						return nil, err
					}
					switch strings.ToLower(strings.TrimSpace(typed)) {
					case "y", "yes":
						return Boolean{Value: true}, nil
					case "n", "no":
						return Boolean{Value: false}, nil
					}
					fmt.Fprintln(in.out, "Please type y or n.")
				}
			},
		},
		{
			Name:    "cmd_ask_secret",
			Doc:     "Like cmd_ask, for a password: every letter typed shows as *. Gives back what was typed.",
			Params:  []Param{questionParam},
			Example: "password = cmd_ask_secret(\"Password:\")\ncmd_print \"${string_size(password)} letters\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				var typed string
				atTerminal, err := in.withKeys("cmd_ask_secret", func(next func() (string, error)) error {
					question := Show(args[0])
					if question != "" && !strings.HasSuffix(question, " ") {
						question += " "
					}
					fmt.Fprint(in.out, question)
					var err error
					typed, err = in.lineFromKeys(next, true)
					return err
				})
				if atTerminal {
					return String{Text: typed}, err
				}
				line, err := in.ask("cmd_ask_secret", args[0])
				if err != nil {
					return nil, err
				}
				return String{Text: line}, nil
			},
		},
		{
			Name: "cmd_show_table",
			Doc: "Shows rows as a table with lined-up columns. Rows can be a list of dictionaries (or of data), " +
				"a list of lists (the first is the header), or one dictionary.",
			Params: []Param{
				{Name: "rows", Doc: "the rows: a list of dictionaries, of data or of lists; or a dictionary"},
				{Name: "header", Doc: "for a list of lists: false if the first row isn't a header", Default: Boolean{Value: true}},
			},
			Example: "cmd_show_table [{\"name\": \"Ana\", \"age\": 20}, {\"name\": \"Bo\", \"age\": 7}]",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				hasHeader, isBoolean := args[1].(Boolean)
				if !isBoolean {
					return nil, wrongType("cmd_show_table", "header", "true or false", args[1])
				}
				header, rows, err := tableOf(args[0], hasHeader.Value)
				if err != nil {
					return nil, err
				}
				in.showTable(header, rows)
				return Null{}, nil
			},
		},
		{
			Name: "cmd_progress",
			Doc: "Shows a progress bar on one line, redrawn in place at each call: Copying [████░░░░] 50%. " +
				"When done reaches total, it moves on to the next line.",
			Params: []Param{
				{Name: "done", Doc: "how much is done so far"},
				{Name: "total", Doc: "how much there is to do"},
				{Name: "label", Doc: "text in front of the bar", Default: String{Text: ""}},
			},
			Example: "repeat for i from 1 to 5 {\n    cmd_progress i, 5, label = \"Working\"\n}",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				done, err := asNumber("cmd_progress", "done", args[0])
				if err != nil {
					return nil, err
				}
				total, err := asNumber("cmd_progress", "total", args[1])
				if err != nil {
					return nil, err
				}
				if total.asFloat() <= 0 {
					return nil, fmt.Errorf("cmd_progress needs a total above 0, but got %s", Show(total))
				}
				label := Show(args[2])
				fraction := min(1, max(0, done.asFloat()/total.asFloat()))

				width, _ := in.windowSize()
				barWidth := min(40, max(10, width-textWidth(label)-8))
				filled := int(fraction * float64(barWidth))
				line := fmt.Sprintf("[%s%s] %d%%", strings.Repeat("█", filled), strings.Repeat("░", barWidth-filled), int(fraction*100))
				if label != "" {
					line = label + " " + line
				}
				finished := fraction >= 1
				if in.Terminal {
					fmt.Fprint(in.out, "\r\x1b[2K"+line) // back to the start of the line, and clear it
					if finished {
						fmt.Fprintln(in.out)
					}
				} else if finished {
					fmt.Fprintln(in.out, line) // a file gets only the last line
				}
				return Null{}, nil
			},
		},
	}
}

// withKeys runs do with a way to read keys one at a time, at a terminal. It
// gives false, without running do, when keys can't be read one by one (the
// input or output isn't a terminal): the caller then reads lines instead.
func (in *Interpreter) withKeys(builtin string, do func(next func() (string, error)) error) (bool, error) {
	if !in.Terminal {
		return false, nil
	}
	ended := fmt.Errorf("%s: the input ended, so no key can come", builtin)
	if in.keyboard != nil && in.keyboard.keys != nil {
		// A game already reads the keys in the background: take them from there.
		return true, do(func() (string, error) {
			key, pressed, _ := in.keyboard.nextKey(true)
			if !pressed {
				return "", ended
			}
			return in.mouseFromKey(key), nil
		})
	}
	if in.RawMode == nil || in.Input == nil {
		return false, nil
	}
	restore := in.RawMode()
	if restore == nil {
		return false, nil
	}
	if in.inputReader == nil {
		in.inputReader = bufio.NewReader(in.Input)
	}
	// Key by key only while it waits. As for games, every "\n" written needs
	// a "\r" meanwhile. rawRestore is set so an error or Ctrl+C puts the
	// keyboard back too.
	in.rawRestore = restore
	out := in.out
	in.out = &newLineWriter{to: out}
	defer func() {
		restore()
		in.rawRestore = nil
		in.out = out
	}()
	return true, do(func() (string, error) {
		key, err := readKey(in.inputReader)
		if err != nil {
			return "", ended
		}
		if key == "ctrl+c" && in.OnInterrupt != nil {
			in.OnInterrupt() // raw mode turns Ctrl+C into a key; it must still end the program
		}
		return in.mouseFromKey(key), nil
	})
}

// menu draws cmd_choose's menu and lets the keys move through it. It gives
// the position chosen.
func (in *Interpreter) menu(question string, labels []string, next func() (string, error)) (int, error) {
	width, height := in.windowSize()
	visible := min(len(labels), max(3, height-2)) // the rows shown; a longer list scrolls
	highlight := in.colorCode(namedColors["cyan"], false) + "\x1b[1m"
	question = cutToWidth(question, width-1) // one line, so moving back up works

	in.writeStyled(question, "\x1b[1m")
	fmt.Fprintln(in.out)
	fmt.Fprint(in.out, "\x1b[?25l") // no blinking cursor in the menu
	defer func() {
		if !in.cursorHidden {
			fmt.Fprint(in.out, "\x1b[?25h")
		}
	}()

	selected, top := 0, 0
	for drawn := false; ; drawn = true {
		top = min(top, selected)
		top = max(top, selected-visible+1)
		if drawn {
			fmt.Fprintf(in.out, "\x1b[%dA", visible) // back up, to draw over the menu
		}
		for row := top; row < top+visible; row++ {
			mark := "  "
			switch {
			case row == selected:
				mark = "> "
			case row == top && top > 0:
				mark = "↑ " // more above
			case row == top+visible-1 && row < len(labels)-1:
				mark = "↓ " // more below
			}
			fmt.Fprint(in.out, "\r\x1b[2K")
			line := mark + cutToWidth(labels[row], width-3)
			if row == selected {
				in.writeStyled(line, highlight)
			} else {
				fmt.Fprint(in.out, line)
			}
			fmt.Fprintln(in.out)
		}

		key, err := next()
		if err != nil {
			return 0, err
		}
		switch {
		case key == "up" || key == "k":
			selected = max(0, selected-1)
		case key == "down" || key == "j":
			selected = min(len(labels)-1, selected+1)
		case len(key) == 1 && key >= "1" && key <= "9":
			if n := int(key[0] - '0'); n <= len(labels) {
				selected = n - 1
			}
		case key == "enter" || key == "space":
			// The menu gives way to the answer, next to the question.
			fmt.Fprintf(in.out, "\x1b[%dA\r\x1b[J", visible+1)
			in.writeStyled(question, "\x1b[1m")
			fmt.Fprint(in.out, " ")
			in.writeStyled(labels[selected], highlight)
			fmt.Fprintln(in.out)
			return selected, nil
		}
	}
}

// chooseByLine is cmd_choose when keys can't be read one by one: numbered
// options, and a line with a number (or an option's text).
func (in *Interpreter) chooseByLine(question string, labels []string) (int, error) {
	fmt.Fprintln(in.out, question)
	for i, label := range labels {
		fmt.Fprintf(in.out, "  %d. %s\n", i+1, label)
	}
	for {
		typed, err := in.ask("cmd_choose", String{Text: fmt.Sprintf("Choose 1 to %d:", len(labels))})
		if err != nil {
			return 0, err
		}
		typed = strings.TrimSpace(typed)
		if n, err := strconv.Atoi(typed); err == nil && n >= 1 && n <= len(labels) {
			return n - 1, nil
		}
		for i, label := range labels {
			if strings.EqualFold(label, typed) {
				return i, nil
			}
		}
		fmt.Fprintf(in.out, "Please type a number from 1 to %d.\n", len(labels))
	}
}

// tableOf turns what cmd_show_table got into a header (nil for none) and
// rows of cells. A missing cell is nil.
func tableOf(value Value, hasHeader bool) ([]string, [][]Value, error) {
	if dict, isDict := value.(*Dict); isDict {
		var rows [][]Value
		keys, values := dict.Keys(), dict.Values()
		for i := range keys {
			rows = append(rows, []Value{keys[i], values[i]})
		}
		return nil, rows, nil
	}
	list, isList := value.(*List)
	if !isList {
		return nil, nil, wrongType("cmd_show_table", "rows", "a list (or a dictionary)", value)
	}
	if len(list.Items) == 0 {
		return nil, nil, nil
	}
	mixed := fmt.Errorf("cmd_show_table needs every row to be the same kind (all dictionaries, all data, or all lists), "+
		"but the first is %s", describeValue(list.Items[0]))

	switch list.Items[0].(type) {
	case *Dict, *Data:
		// The columns are the keys (or fields), in the order they first appear.
		var header []string
		column := map[string]int{}
		var rows [][]Value
		for _, item := range list.Items {
			var names []string
			var values []Value
			switch row := item.(type) {
			case *Dict:
				for i, key := range row.Keys() {
					names = append(names, Show(key))
					values = append(values, row.Values()[i])
				}
			case *Data:
				for i, field := range row.Group.Fields {
					names = append(names, field.Name)
					values = append(values, row.Values[i])
				}
			default:
				return nil, nil, mixed
			}
			cells := make([]Value, len(header))
			for i, name := range names {
				at, known := column[name]
				if !known {
					at = len(header)
					column[name] = at
					header = append(header, name)
					cells = append(cells, nil)
				}
				cells[at] = values[i]
			}
			rows = append(rows, cells)
		}
		return header, rows, nil
	case *List:
		var rows [][]Value
		for _, item := range list.Items {
			row, isList := item.(*List)
			if !isList {
				return nil, nil, mixed
			}
			rows = append(rows, row.Items)
		}
		if !hasHeader {
			return nil, rows, nil
		}
		var header []string
		for _, cell := range rows[0] {
			header = append(header, Show(cell))
		}
		return header, rows[1:], nil
	}
	// A list of plain values: one column.
	var rows [][]Value
	for _, item := range list.Items {
		rows = append(rows, []Value{item})
	}
	return nil, rows, nil
}

// showTable writes a table: columns lined up, numbers on the right, the
// header bold with a line under it.
func (in *Interpreter) showTable(header []string, rows [][]Value) {
	columns := len(header)
	for _, row := range rows {
		columns = max(columns, len(row))
	}
	if columns == 0 {
		fmt.Fprintln(in.out, "(no rows)")
		return
	}
	widths := make([]int, columns)
	for i, title := range header {
		widths[i] = textWidth(title)
	}
	for _, row := range rows {
		for i, cell := range row {
			if cell != nil {
				widths[i] = max(widths[i], textWidth(Show(cell)))
			}
		}
	}

	// line puts the cells of one row together. Trailing spaces are left off.
	line := func(cells []string, right []bool) string {
		var parts []string
		for i := range columns {
			text := ""
			if i < len(cells) {
				text = cells[i]
			}
			padding := strings.Repeat(" ", widths[i]-textWidth(text))
			if i < len(right) && right[i] {
				parts = append(parts, padding+text)
			} else {
				parts = append(parts, text+padding)
			}
		}
		return strings.TrimRight(strings.Join(parts, "  "), " ")
	}

	if header != nil {
		in.writeStyled(line(header, nil), "\x1b[1m")
		fmt.Fprintln(in.out)
		var rules []string
		for _, width := range widths {
			rules = append(rules, strings.Repeat("─", width))
		}
		fmt.Fprintln(in.out, line(rules, nil))
	}
	for _, row := range rows {
		cells := make([]string, len(row))
		right := make([]bool, len(row))
		for i, cell := range row {
			if cell != nil {
				cells[i] = Show(cell)
			}
			_, right[i] = cell.(Number)
		}
		fmt.Fprintln(in.out, line(cells, right))
	}
}

// windowSize is the size of the terminal, in letters: 80 by 24 when it
// isn't one.
func (in *Interpreter) windowSize() (width, height int) {
	if in.TerminalSize != nil {
		if w, h, ok := in.TerminalSize(); ok && w > 0 && h > 0 {
			return w, h
		}
	}
	return 80, 24
}

// lineFromKeys puts a line of text together from keys, until Enter, showing
// each letter as it's typed (or as * when secret). Backspace takes the last
// letter back. Keys that aren't letters, like "up", are left out.
func (in *Interpreter) lineFromKeys(next func() (string, error), secret bool) (string, error) {
	var typed []rune
	for {
		key, err := next()
		if err != nil {
			fmt.Fprintln(in.out)
			return "", err
		}
		letter := ""
		switch {
		case key == "enter":
			fmt.Fprintln(in.out)
			return string(typed), nil
		case key == "backspace":
			if len(typed) > 0 {
				erase := strings.Repeat("\b", letterWidth(typed[len(typed)-1]))
				if secret {
					erase = "\b"
				}
				typed = typed[:len(typed)-1]
				// back, spaces over the letter, back again
				fmt.Fprint(in.out, erase+strings.ReplaceAll(erase, "\b", " ")+erase)
			}
		case key == "space":
			letter = " "
		case utf8.RuneCountInString(key) == 1: // a letter, not a key name like "up"
			letter = key
		}
		if letter != "" {
			typed = append(typed, []rune(letter)[0])
			if secret {
				letter = "*"
			}
			fmt.Fprint(in.out, letter)
		}
	}
}
