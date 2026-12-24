package interpreter

import (
	"math"
	"strconv"
	"strings"
)

// Builtins that work on any kind of value, so they have no prefix family
// (design.md §10).
func generalBuiltins() []*Builtin {
	return []*Builtin{
		{
			Name:    "number_from",
			CanFail: true,
			Doc: "Reads a number from text: number_from(\"42\") is 42. It can fail (the text might not be a number), " +
				"so it needs attempt.",
			Params:  []Param{{Name: "text", Doc: "text with a number in it, like \"42\" or \"3.5\""}},
			Example: "age = attempt number_from(\"42\") else 0\ncmd_print age + 1",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				text, err := asText("number_from", "text", args[0])
				if err != nil {
					return nil, err
				}
				trimmed := strings.TrimSpace(text)
				if whole, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
					return Number{Int: whole}, nil
				}
				decimal, err := strconv.ParseFloat(trimmed, 64)
				if err != nil || math.IsInf(decimal, 0) || math.IsNaN(decimal) {
					return nil, failed("%s isn't a number", strconv.Quote(text))
				}
				return Number{IsDecimal: true, Float: decimal}, nil
			},
		},
		{
			Name: "copy_of",
			Doc: "Makes an independent copy. Lists and dictionaries are shared: after b = a, changing b changes a. " +
				"After b = copy_of(a), they're separate, and so are any lists inside them.",
			Params:  []Param{{Name: "value", Doc: "what to copy"}},
			Example: "a = [1, 2]\nb = copy_of(a)\nlist_add b, 3\ncmd_print \"${a} ${b}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				return copyOf(args[0]), nil
			},
		},
	}
}

// copyOf copies a value all the way down: lists inside lists are copied too.
func copyOf(value Value) Value {
	return copyInside(value, map[Value]Value{})
}

// copyInside does the work of copyOf. copied remembers what's already been
// copied, so a list that contains itself gives a copy that contains itself
// (instead of copying forever).
func copyInside(value Value, copied map[Value]Value) Value {
	switch v := value.(type) {
	case *List:
		if done, found := copied[v]; found {
			return done
		}
		list := &List{}
		copied[v] = list
		for _, item := range v.Items {
			list.Items = append(list.Items, copyInside(item, copied))
		}
		return list
	case *Dict:
		if done, found := copied[v]; found {
			return done
		}
		dict := NewDict()
		copied[v] = dict
		for i, key := range v.keys {
			dict.Set(key, copyInside(v.values[i], copied))
		}
		return dict
	case *Stack:
		if done, found := copied[v]; found {
			return done
		}
		stack := &Stack{}
		copied[v] = stack
		for _, item := range v.Items {
			stack.Items = append(stack.Items, copyInside(item, copied))
		}
		return stack
	case *Queue:
		if done, found := copied[v]; found {
			return done
		}
		queue := &Queue{}
		copied[v] = queue
		for _, item := range v.Items {
			queue.Items = append(queue.Items, copyInside(item, copied))
		}
		return queue
	case *Image:
		pixels := *v.pixels
		pixels.Pix = append([]uint8(nil), v.pixels.Pix...)
		return &Image{pixels: &pixels}
	case *Data:
		if done, found := copied[v]; found {
			return done
		}
		data := &Data{Group: v.Group}
		copied[v] = data
		for _, item := range v.Values {
			data.Values = append(data.Values, copyInside(item, copied))
		}
		return data
	}
	// Numbers, text, true/false, null and functions can't be changed, so
	// sharing them is the same as copying.
	return value
}
