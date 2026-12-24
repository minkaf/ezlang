package interpreter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The json_ family: JSON text to lists and dictionaries, and back
// (design.md §10). Most web APIs answer in JSON.
func jsonBuiltins() []*Builtin {
	return []*Builtin{
		{
			Name:    "json_read",
			CanFail: true,
			Doc: "Reads JSON text into dictionaries, lists, text, numbers, true/false and null. " +
				"The keys keep their order. It fails if the text isn't JSON.",
			Params:  []Param{{Name: "text", Doc: "JSON, like {\"name\": \"Ana\", \"scores\": [1, 2]}"}},
			Example: "person = attempt json_read(\"{\\\"name\\\": \\\"Ana\\\", \\\"age\\\": 20}\") else {}\ncmd_print person[\"name\"]",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText("json_read", "text", args[0])
				if err != nil {
					return nil, err
				}
				return readJSON(text)
			},
		},
		{
			Name: "json_write",
			Doc: "Writes a value as JSON text: numbers, text, true/false, null, lists, dictionaries, " +
				"and data (as an object of its fields).",
			Params: []Param{
				{Name: "value", Doc: "what to write"},
				{Name: "pretty", Doc: "true to spread it over several lines, indented", Default: Boolean{Value: false}},
			},
			Example: "cmd_print json_write({\"name\": \"Ana\", \"scores\": [1, 2]})",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				pretty, isBoolean := args[1].(Boolean)
				if !isBoolean {
					return nil, wrongType("json_write", "pretty", "true or false", args[1])
				}
				text, err := writeJSON(args[0], pretty.Value)
				if err != nil {
					return nil, fmt.Errorf("json_write: %v", err)
				}
				return String{Text: text}, nil
			},
		},
	}
}

// readJSON reads JSON text. It goes token by token (not into a Go map), so
// the keys of an object keep their order.
func readJSON(text string) (Value, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber() // so whole numbers stay whole, even big ones
	value, err := readJSONValue(decoder)
	if err != nil {
		return nil, failed("the text isn't JSON: %v", plainJSONError(err))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, failed("the text isn't JSON: there's more after the end of the value")
	}
	return value, nil
}

func readJSONValue(decoder *json.Decoder) (Value, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		if t == '{' {
			object := NewDict()
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				value, err := readJSONValue(decoder)
				if err != nil {
					return nil, err
				}
				object.Set(String{Text: key.(string)}, value)
			}
			_, err := decoder.Token() // the }
			return object, err
		}
		list := &List{}
		for decoder.More() {
			value, err := readJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			list.Items = append(list.Items, value)
		}
		_, err := decoder.Token() // the ]
		return list, err
	case string:
		return String{Text: t}, nil
	case json.Number:
		if whole, err := t.Int64(); err == nil {
			return Number{Int: whole}, nil
		}
		decimal, err := t.Float64()
		if err != nil {
			return nil, fmt.Errorf("the number %s is too big", t)
		}
		return Number{IsDecimal: true, Float: decimal}, nil
	case bool:
		return Boolean{Value: t}, nil
	case nil:
		return Null{}, nil
	}
	return nil, fmt.Errorf("unexpected %v", token)
}

// plainJSONError makes Go's JSON errors read better: "unexpected end of
// JSON input" is fine, but io.EOF alone says nothing to a beginner.
func plainJSONError(err error) string {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "it ends too early (is a } or ] missing?)"
	}
	return err.Error()
}

// writeJSON writes a value as JSON, on one line or (pretty) indented.
func writeJSON(value Value, pretty bool) (string, error) {
	var b strings.Builder
	if err := writeJSONValue(&b, value, pretty, 0, map[Value]bool{}); err != nil {
		return "", err
	}
	return b.String(), nil
}

func writeJSONValue(b *strings.Builder, value Value, pretty bool, depth int, open map[Value]bool) error {
	switch v := value.(type) {
	case Number:
		if v.IsDecimal {
			b.WriteString(strconv.FormatFloat(v.Float, 'g', -1, 64))
		} else {
			b.WriteString(strconv.FormatInt(v.Int, 10))
		}
	case String:
		quoted, _ := json.Marshal(v.Text)
		b.Write(quoted)
	case Boolean:
		b.WriteString(strconv.FormatBool(v.Value))
	case Null:
		b.WriteString("null")
	case *List:
		return writeJSONItems(b, "[", "]", len(v.Items), pretty, depth, open, v, func(i int) error {
			return writeJSONValue(b, v.Items[i], pretty, depth+1, open)
		})
	case *Dict:
		return writeJSONItems(b, "{", "}", v.Size(), pretty, depth, open, v, func(i int) error {
			writeJSONKey(b, v.keys[i], pretty)
			return writeJSONValue(b, v.values[i], pretty, depth+1, open)
		})
	case *Data:
		return writeJSONItems(b, "{", "}", len(v.Values), pretty, depth, open, v, func(i int) error {
			writeJSONKey(b, String{Text: v.Group.Fields[i].Name}, pretty)
			return writeJSONValue(b, v.Values[i], pretty, depth+1, open)
		})
	default:
		return fmt.Errorf("%s can't be written as JSON (only numbers, text, true/false, null, lists, dictionaries and data)", aType(value))
	}
	return nil
}

// writeJSONItems writes the items of a list or object, with commas, and
// indented if pretty. owner is the list (or object): if it's already being
// written further out, it contains itself, which JSON can't show.
func writeJSONItems(b *strings.Builder, start, end string, count int, pretty bool, depth int,
	open map[Value]bool, owner Value, item func(i int) error) error {
	if open[owner] {
		return fmt.Errorf("the value contains itself, so it can't be written as JSON")
	}
	open[owner] = true
	defer delete(open, owner)

	b.WriteString(start)
	for i := range count {
		if i > 0 {
			b.WriteString(",")
		}
		if pretty {
			b.WriteString("\n" + strings.Repeat("  ", depth+1))
		}
		if err := item(i); err != nil {
			return err
		}
	}
	if pretty && count > 0 {
		b.WriteString("\n" + strings.Repeat("  ", depth))
	}
	b.WriteString(end)
	return nil
}

// writeJSONKey writes `"key": `. JSON keys are always text, so a number key
// is written as text.
func writeJSONKey(b *strings.Builder, key Value, pretty bool) {
	quoted, _ := json.Marshal(Show(key))
	b.Write(quoted)
	b.WriteString(":")
	if pretty {
		b.WriteString(" ")
	}
}
