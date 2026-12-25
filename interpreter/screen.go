package interpreter

import (
	"fmt"
	"strings"
)

// Full-screen apps, in the cmd_ family (design.md §10): cmd_screen_start,
// cmd_draw_text, cmd_draw_box, cmd_screen_show, cmd_screen_stop, cmd_mouse.
//
// Drawing goes into a frame: a grid of cells, one per letter on the screen.
// cmd_screen_show compares it with what's on the terminal (shown) and writes
// only the cells that changed, which is how TUI programs avoid flicker.

// cell is one place on the screen.
type cell struct {
	text  string // one letter (with any accent marks); "" for the right half of a wide letter
	style string // the escape codes for its color and style; "" for plain
}

var blank = cell{text: " "}

type screen struct {
	width, height int
	frame         [][]cell // what's being drawn
	shown         [][]cell // what's on the terminal; nil means nothing is: draw it all
	mouse         bool
}

func screenBuiltins() []*Builtin {
	xParam := Param{Name: "x", Aliases: []string{"column"}, Doc: "how far from the left, starting at 0"}
	yParam := Param{Name: "y", Aliases: []string{"row"}, Doc: "how far from the top, starting at 0"}
	colorParam := Param{Name: "color", Doc: `the color: a name like "red", or hex like "#ff8800"`, Default: Null{}}
	backgroundParam := Param{Name: "background", Doc: "the color behind it", Default: Null{}}

	return []*Builtin{
		{
			Name: "cmd_screen_start",
			Doc: "Gives the program the whole terminal, for a full-screen app: draw with cmd_draw_text and " +
				"cmd_draw_box, then cmd_screen_show. Keys are read one by one. What was on the terminal comes back at the end.",
			Params:  []Param{{Name: "mouse", Doc: "true to get mouse clicks as keys (\"click\", ...); see cmd_mouse", Default: Boolean{Value: false}}},
			Example: "cmd_screen_start()\ncmd_draw_text 2, 1, \"Hello!\"\ncmd_screen_show()\ncmd_screen_stop()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				mouse, isBoolean := args[0].(Boolean)
				if !isBoolean {
					return nil, wrongType("cmd_screen_start", "mouse", "true or false", args[0])
				}
				if in.screen != nil {
					return Null{}, nil // already started
				}
				width, height := in.windowSize()
				in.screen = &screen{width: width, height: height, frame: newFrame(width, height), mouse: mouse.Value}
				if in.Terminal {
					// The alternate screen (what was there comes back after), no cursor.
					in.control("\x1b[?1049h\x1b[?25l")
					if mouse.Value {
						in.control("\x1b[?1000h\x1b[?1006h") // report mouse presses, with positions as numbers
					}
					if in.Input != nil {
						if err := in.startKeys("cmd_screen_start"); err != nil {
							return nil, err
						}
					}
				}
				return Null{}, nil
			},
		},
		{
			Name:    "cmd_screen_stop",
			Doc:     "Ends cmd_screen_start: the terminal shows again what was there before.",
			Example: "cmd_screen_start()\ncmd_screen_stop()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				in.leaveScreen()
				return Null{}, nil
			},
		},
		{
			Name: "cmd_screen_show",
			Doc: "Puts what was drawn on the screen. Only what changed since the last time is redrawn, " +
				"so nothing flickers.",
			Example: "cmd_screen_start()\ncmd_draw_text 0, 0, \"frame 1\"\ncmd_screen_show()\ncmd_screen_stop()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if err := in.needScreen("cmd_screen_show"); err != nil {
					return nil, err
				}
				in.showScreen()
				return Null{}, nil
			},
		},
		{
			Name: "cmd_draw_text",
			Doc: "Writes text on the screen of cmd_screen_start, at a position (0, 0 is the top left). " +
				"A \\n goes on one row down. It shows at the next cmd_screen_show.",
			Params: []Param{
				xParam, yParam,
				{Name: "text", Doc: "what to write; any value works"},
				colorParam, backgroundParam,
				{Name: "bold", Doc: "true for thick letters", Default: Boolean{Value: false}},
				{Name: "underline", Doc: "true to draw a line under the text", Default: Boolean{Value: false}},
			},
			Example: "cmd_screen_start()\ncmd_draw_text 2, 1, \"Score: 10\", color = \"yellow\", bold = true\ncmd_screen_show()\ncmd_screen_stop()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if err := in.needScreen("cmd_draw_text"); err != nil {
					return nil, err
				}
				x, y, err := position("cmd_draw_text", args[0], args[1])
				if err != nil {
					return nil, err
				}
				style, err := in.screenStyle("cmd_draw_text", args[3], args[4], args[5], args[6])
				if err != nil {
					return nil, err
				}
				in.screen.write(x, y, Show(args[2]), style)
				return Null{}, nil
			},
		},
		{
			Name: "cmd_draw_box",
			Doc:  "Draws a box with lines on the screen of cmd_screen_start, with a title in its top line if given.",
			Params: []Param{
				xParam, yParam,
				{Name: "width", Doc: "how wide, at least 2"},
				{Name: "height", Doc: "how high, at least 2"},
				{Name: "title", Doc: "text in the top line", Default: String{Text: ""}},
				colorParam,
				{Name: "background", Doc: "a color to fill the box with", Default: Null{}},
			},
			Example: "cmd_screen_start()\ncmd_draw_box 0, 0, 20, 5, title = \"Menu\"\ncmd_screen_show()\ncmd_screen_stop()",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				if err := in.needScreen("cmd_draw_box"); err != nil {
					return nil, err
				}
				x, y, err := position("cmd_draw_box", args[0], args[1])
				if err != nil {
					return nil, err
				}
				width, err := asWhole("cmd_draw_box", "width", args[2])
				if err != nil {
					return nil, err
				}
				height, err := asWhole("cmd_draw_box", "height", args[3])
				if err != nil {
					return nil, err
				}
				if width < 2 || height < 2 || width > 10000 || height > 10000 {
					return nil, fmt.Errorf("cmd_draw_box needs a width and height from 2 to 10000 (the corners take 2), but got %d by %d", width, height)
				}
				lines, err := in.screenStyle("cmd_draw_box", args[5], args[6], Boolean{}, Boolean{})
				if err != nil {
					return nil, err
				}
				_, noFill := args[6].(Null)
				in.screen.box(x, y, int(width), int(height), Show(args[4]), lines, !noFill)
				return Null{}, nil
			},
		},
		{
			Name: "cmd_mouse",
			Doc: "Where the last mouse key (\"click\", \"right_click\", \"scroll_up\", ...) was: mouse.x and mouse.y, " +
				"in letters from 0, 0. Needs cmd_screen_start(mouse = true).",
			Example: "position = cmd_mouse()\ncmd_print \"${position.x}, ${position.y}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return &Data{Group: in.mouseGroup, Values: []Value{Number{Int: int64(in.mouseX)}, Number{Int: int64(in.mouseY)}}}, nil
			},
		},
	}
}

func newFrame(width, height int) [][]cell {
	rows := make([][]cell, height)
	for y := range rows {
		rows[y] = make([]cell, width)
		for x := range rows[y] {
			rows[y][x] = blank
		}
	}
	return rows
}

func (in *Interpreter) needScreen(builtin string) error {
	if in.screen == nil {
		return fmt.Errorf("%s draws on a screen of its own: call cmd_screen_start() first", builtin)
	}
	return nil
}

func position(builtin string, xValue, yValue Value) (int, int, error) {
	x, err := asWhole(builtin, "x", xValue)
	if err != nil {
		return 0, 0, err
	}
	y, err := asWhole(builtin, "y", yValue)
	if err != nil {
		return 0, 0, err
	}
	// Far off the screen is the same as just off it; this keeps the numbers small.
	return int(min(max(x, -100000), 100000)), int(min(max(y, -100000), 100000)), nil
}

// screenStyle is the style of a cell: like cmd_print's, or nothing when
// colors are off.
func (in *Interpreter) screenStyle(builtin string, color, background, bold, underline Value) (string, error) {
	style, err := in.style(builtin, color, background, bold, underline)
	if in.NoColor {
		style = ""
	}
	return style, err
}

// clearScreen empties the frame (cmd_clear while a screen is on), first
// making it the size of the window, in case that changed.
func (in *Interpreter) clearScreen() {
	s := in.screen
	width, height := in.windowSize()
	if width != s.width || height != s.height {
		s.width, s.height = width, height
		s.shown = nil // a new size: everything is drawn again
	}
	s.frame = newFrame(s.width, s.height)
}

// write puts text in the frame from x, y. What's off the screen is left out.
func (s *screen) write(x, y int, text, style string) {
	startX := x
	for _, letter := range text {
		if letter == '\n' {
			x, y = startX, y+1
			continue
		}
		width := letterWidth(letter)
		onScreen := y >= 0 && y < s.height && x >= 0 && x+width <= s.width
		switch {
		case width == 0:
			// An accent written as a mark of its own goes on the letter before.
			if y >= 0 && y < s.height && x > 0 && x <= s.width && s.frame[y][x-1].text != "" {
				s.frame[y][x-1].text += string(letter)
			}
		case onScreen:
			s.put(x, y, cell{text: string(letter), style: style}, width)
		}
		x += width
	}
}

// put puts a letter in the frame. A wide letter takes two cells; a wide
// letter that's partly drawn over is taken away whole, so no half is left.
func (s *screen) put(x, y int, c cell, width int) {
	row := s.frame[y]
	for i := x; i < x+width; i++ {
		if row[i].text == "" && i > 0 {
			row[i-1] = blank // the left half of a wide letter we're drawing over
		}
		if i+1 < len(row) && row[i+1].text == "" && textWidth(row[i].text) == 2 {
			row[i+1] = blank // its right half
		}
	}
	row[x] = c
	if width == 2 {
		row[x+1] = cell{text: "", style: c.style}
	}
}

// box draws a box's lines, its title, and (when filled) its inside.
func (s *screen) box(x, y, width, height int, title, style string, filled bool) {
	inside := strings.Repeat("─", width-2)
	s.write(x, y, "┌"+inside+"┐", style)
	s.write(x, y+height-1, "└"+inside+"┘", style)
	for row := y + 1; row < y+height-1; row++ {
		s.write(x, row, "│", style)
		s.write(x+width-1, row, "│", style)
		if filled {
			s.write(x+1, row, strings.Repeat(" ", width-2), style)
		}
	}
	if title != "" && width > 4 {
		s.write(x+2, y, " "+cutToWidth(title, width-6)+" ", style)
	}
}

// showScreen puts the frame on the terminal: only the cells that changed.
// When the output isn't a terminal, it writes the frame as plain text.
func (in *Interpreter) showScreen() {
	s := in.screen
	if !in.Terminal {
		var lines []string
		for _, row := range s.frame {
			var line strings.Builder
			for _, c := range row {
				line.WriteString(c.text)
			}
			lines = append(lines, strings.TrimRight(line.String(), " "))
		}
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		for _, line := range lines {
			fmt.Fprintln(in.out, line)
		}
		return
	}

	var out strings.Builder
	if s.shown == nil || len(s.shown) != s.height || len(s.shown[0]) != s.width {
		out.WriteString("\x1b[2J") // clear it, and draw every cell
		s.shown = newFrame(s.width, s.height)
		for _, row := range s.shown {
			for x := range row {
				row[x] = cell{text: "\x00"} // differs from every real cell
			}
		}
	}
	for y, row := range s.frame {
		// Rewrite the row from its first changed cell to its last.
		first, last := -1, -1
		for x, c := range row {
			if c != s.shown[y][x] {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			continue
		}
		if row[first].text == "" && first > 0 {
			first-- // start at the left half of a wide letter
		}
		fmt.Fprintf(&out, "\x1b[%d;%dH", y+1, first+1) // the terminal counts from 1
		style := ""
		for x := first; x <= last; x++ {
			c := row[x]
			if c.text == "" {
				continue // the right half of a wide letter: written with its left half
			}
			if c.style != style {
				out.WriteString(resetStyle + c.style)
				style = c.style
			}
			out.WriteString(c.text)
		}
		if style != "" {
			out.WriteString(resetStyle)
		}
		copy(s.shown[y], row)
	}
	fmt.Fprint(in.out, out.String())
}

// leaveScreen ends cmd_screen_start: the terminal goes back to what it
// showed before. It's also called when the program ends.
func (in *Interpreter) leaveScreen() {
	if in.screen == nil {
		return
	}
	if in.Terminal {
		if in.screen.mouse {
			in.control("\x1b[?1000l\x1b[?1006l")
		}
		in.control(resetStyle + "\x1b[?1049l")
		if !in.cursorHidden {
			in.control("\x1b[?25h")
		}
	}
	in.screen = nil
}
