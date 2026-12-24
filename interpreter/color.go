package interpreter

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Colors for cmd_print (design.md §10): a name like "red", or hex like
// "#ff8800". Terminals that understand 24-bit color get the exact color;
// others get the nearest of the 16 basic ones.

type rgb struct{ r, g, b int }

// The 16 basic terminal colors, as their usual RGB, with their ANSI number
// (30-37 and 90-97 for text; add 10 for the background).
var basicColors = []struct {
	color rgb
	code  int
}{
	{rgb{0, 0, 0}, 30}, {rgb{205, 0, 0}, 31}, {rgb{0, 205, 0}, 32}, {rgb{205, 205, 0}, 33},
	{rgb{0, 0, 238}, 34}, {rgb{205, 0, 205}, 35}, {rgb{0, 205, 205}, 36}, {rgb{229, 229, 229}, 37},
	{rgb{127, 127, 127}, 90}, {rgb{255, 0, 0}, 91}, {rgb{0, 255, 0}, 92}, {rgb{255, 255, 0}, 93},
	{rgb{92, 92, 255}, 94}, {rgb{255, 0, 255}, 95}, {rgb{0, 255, 255}, 96}, {rgb{255, 255, 255}, 97},
}

// namedColors maps the color names ezlang knows to their RGB.
var namedColors = map[string]rgb{
	"black": {0, 0, 0}, "white": {255, 255, 255}, "gray": {128, 128, 128}, "grey": {128, 128, 128},
	"red": {220, 50, 47}, "green": {0, 180, 0}, "blue": {38, 110, 230}, "yellow": {240, 220, 0},
	"orange": {255, 140, 0}, "purple": {150, 70, 200}, "magenta": {210, 0, 210}, "pink": {255, 120, 180},
	"cyan": {0, 200, 210}, "brown": {140, 80, 30},
}

// parseColor reads a color name or hex code.
func parseColor(builtin, param string, value Value) (rgb, error) {
	text, isText := value.(String)
	if !isText {
		return rgb{}, fmt.Errorf(`%s needs a color for %s, like "red" or "#ff8800", but got %s`, builtin, param, aType(value))
	}
	name := strings.ToLower(strings.TrimSpace(text.Text))
	if color, known := namedColors[name]; known {
		return color, nil
	}
	if strings.HasPrefix(name, "#") {
		hex := name[1:]
		if len(hex) == 3 { // #f80 is #ff8800
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if n, err := strconv.ParseUint(hex, 16, 32); err == nil && len(hex) == 6 {
			return rgb{int(n >> 16 & 0xff), int(n >> 8 & 0xff), int(n & 0xff)}, nil
		}
		return rgb{}, fmt.Errorf("%s: %q isn't a hex color; hex colors look like #ff8800", builtin, text.Text)
	}

	var names []string
	for known := range namedColors {
		names = append(names, known)
	}
	sort.Strings(names)
	message := fmt.Sprintf("%s doesn't know the color %q", builtin, text.Text)
	if suggestion := closest(name, names); suggestion != "" {
		return rgb{}, fmt.Errorf("%s (did you mean %q?)", message, suggestion)
	}
	return rgb{}, fmt.Errorf("%s; known colors: %s, or hex like #ff8800", message, strings.Join(names, ", "))
}

// colorCode gives the escape code to switch the text (or background) to a
// color, exact when the terminal supports 24-bit color.
func (in *Interpreter) colorCode(color rgb, background bool) string {
	if in.TrueColor {
		layer := 38
		if background {
			layer = 48
		}
		return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", layer, color.r, color.g, color.b)
	}
	best, bestDistance := 0, -1
	for i, basic := range basicColors {
		dr, dg, db := color.r-basic.color.r, color.g-basic.color.g, color.b-basic.color.b
		if distance := dr*dr + dg*dg + db*db; bestDistance < 0 || distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	code := basicColors[best].code
	if background {
		code += 10
	}
	return fmt.Sprintf("\x1b[%dm", code)
}

const resetStyle = "\x1b[0m"
