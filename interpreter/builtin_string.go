package interpreter

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The string_ family: text (design.md §10). Text can't be changed in place,
// so these all give back new text.
func stringBuiltins() []*Builtin {
	textParam := Param{Name: "text", Doc: "the text"}

	// oneText makes a builtin that takes one text and gives one value back.
	oneText := func(name, doc, example string, do func(string) Value) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, Params: []Param{textParam}, Example: example,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText(name, "text", args[0])
				if err != nil {
					return nil, err
				}
				return do(text), nil
			},
		}
	}
	// twoTexts makes a builtin that takes a text and a second text (part).
	twoTexts := func(name, doc, example string, part Param, do func(text, part string) Value) *Builtin {
		return &Builtin{
			Name: name, Doc: doc, Params: []Param{textParam, part}, Example: example,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText(name, "text", args[0])
				if err != nil {
					return nil, err
				}
				second, err := asText(name, part.Name, args[1])
				if err != nil {
					return nil, err
				}
				return do(text, second), nil
			},
		}
	}
	partParam := Param{Name: "part", Doc: "the text to look for"}

	return []*Builtin{
		oneText("string_size", "How many letters (characters) the text has: \"héllo\" has 5.", `cmd_print string_size("hello")`,
			func(text string) Value { return Number{Int: int64(utf8.RuneCountInString(text))} }),
		oneText("string_upper", "The text in CAPITALS.", `cmd_print string_upper("hello")`,
			func(text string) Value { return String{Text: strings.ToUpper(text)} }),
		oneText("string_lower", "The text in small letters.", `cmd_print string_lower("HELLO")`,
			func(text string) Value { return String{Text: strings.ToLower(text)} }),
		oneText("string_trim", "The text without spaces (and tabs, newlines) at the start and end.", `cmd_print string_trim("  hi  ")`,
			func(text string) Value { return String{Text: strings.TrimSpace(text)} }),
		oneText("string_is_number", "Whether the text is a number, like \"42\" or \"3.5\": true or false.", `cmd_print string_is_number("42")`,
			func(text string) Value {
				_, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
				return Boolean{Value: err == nil && strings.TrimSpace(text) != ""}
			}),
		twoTexts("string_has", "Whether the text has the part in it: true or false.", `cmd_print string_has("hello", "ell")`, partParam,
			func(text, part string) Value { return Boolean{Value: strings.Contains(text, part)} }),
		twoTexts("string_starts_with", "Whether the text starts with the part.", `cmd_print string_starts_with("hello", "he")`, partParam,
			func(text, part string) Value { return Boolean{Value: strings.HasPrefix(text, part)} }),
		twoTexts("string_ends_with", "Whether the text ends with the part.", `cmd_print string_ends_with("hello", "lo")`, partParam,
			func(text, part string) Value { return Boolean{Value: strings.HasSuffix(text, part)} }),
		twoTexts("string_position_of", "The position (counted in letters) where the part first appears, or null.",
			`cmd_print string_position_of("hello", "l")`, partParam,
			func(text, part string) Value {
				i := strings.Index(text, part)
				if i < 0 {
					return Null{}
				}
				return Number{Int: int64(utf8.RuneCountInString(text[:i]))}
			}),
		{
			Name: "string_from_number",
			Doc: "A number as text. With decimals, it has exactly that many, rounded: 2.5 with decimals = 2 gives \"2.50\". " +
				"Good for money and neat tables.",
			Params: []Param{
				{Name: "number", Doc: "the number"},
				{Name: "decimals", Doc: "how many decimals to show (leave out for: as cmd_print shows it)", Default: Null{}},
			},
			Example: "price = 2.5\ncmd_print \"Total: ${string_from_number(price, decimals = 2)}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				number, err := asNumber("string_from_number", "number", args[0])
				if err != nil {
					return nil, err
				}
				if _, isNull := args[1].(Null); isNull {
					return String{Text: Show(number)}, nil
				}
				decimals, err := asDecimals("string_from_number", args[1])
				if err != nil {
					return nil, err
				}
				return String{Text: roundDecimals(number, decimals)}, nil
			},
		},
		{
			Name: "string_split",
			Doc:  "Cuts the text into a list of pieces, at every separator. Without a separator, it cuts at spaces.",
			Params: []Param{
				textParam,
				{Name: "at", Aliases: []string{"separator"}, Doc: "where to cut (leave out for: spaces)", Default: Null{}},
			},
			Example: `cmd_print string_split("a,b,c", at = ",")`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText("string_split", "text", args[0])
				if err != nil {
					return nil, err
				}
				var pieces []string
				if _, isNull := args[1].(Null); isNull {
					pieces = strings.Fields(text) // any run of spaces, and none at the ends
				} else {
					at, err := asText("string_split", "at", args[1])
					if err != nil {
						return nil, err
					}
					pieces = strings.Split(text, at)
				}
				list := &List{}
				for _, piece := range pieces {
					list.Items = append(list.Items, String{Text: piece})
				}
				return list, nil
			},
		},
		{
			Name: "string_replace",
			Doc:  "New text where every find is replaced.",
			Params: []Param{
				textParam,
				{Name: "find", Doc: "the text to replace"},
				{Name: "new", Aliases: []string{"replace_with"}, Doc: "what to put instead"},
			},
			Example: `cmd_print string_replace("hello", find = "l", replace_with = "L")`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				var texts [3]string
				for i, name := range []string{"text", "find", "new"} {
					text, err := asText("string_replace", name, args[i])
					if err != nil {
						return nil, err
					}
					texts[i] = text
				}
				return String{Text: strings.ReplaceAll(texts[0], texts[1], texts[2])}, nil
			},
		},
		{
			Name: "string_repeat",
			Doc:  "The text, again and again: string_repeat(\"ab\", 3) is \"ababab\".",
			Params: []Param{
				textParam,
				{Name: "times", Doc: "how many times"},
			},
			Example: `cmd_print string_repeat("-", 10)`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText("string_repeat", "text", args[0])
				if err != nil {
					return nil, err
				}
				times, err := asWhole("string_repeat", "times", args[1])
				if err != nil {
					return nil, err
				}
				if times < 0 || times > 100_000_000/int64(max(len(text), 1)) {
					return nil, fmt.Errorf("string_repeat can't repeat %d times", times)
				}
				return String{Text: strings.Repeat(text, int(times))}, nil
			},
		},
		{
			Name: "string_slice",
			Doc:  "New text with the letters from one position to another, both included.",
			Params: []Param{
				textParam,
				{Name: "from", Doc: "the first position to take"},
				{Name: "to", Doc: "the last position to take (leave out for: to the end)", Default: Null{}},
			},
			Example: `cmd_print string_slice("hello", from = 1, to = 3)`,
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText("string_slice", "text", args[0])
				if err != nil {
					return nil, err
				}
				letters := []rune(text)
				from, err := asWhole("string_slice", "from", args[1])
				if err != nil {
					return nil, err
				}
				to := int64(len(letters)) - 1
				if _, isNull := args[2].(Null); !isNull {
					if to, err = asWhole("string_slice", "to", args[2]); err != nil {
						return nil, err
					}
				}
				from, to = max(from, 0), min(to, int64(len(letters))-1)
				if from > to {
					return String{Text: ""}, nil
				}
				return String{Text: string(letters[from : to+1])}, nil
			},
		},
	}
}
