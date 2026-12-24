package interpreter

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The list_ family (design.md §8). Verbs change the list in place.
func listBuiltins() []*Builtin {
	listParam := Param{Name: "list", Doc: "the list"}
	itemParam := Param{Name: "item", Aliases: []string{"value"}, Doc: "the item"}
	atParam := Param{Name: "at", Aliases: []string{"position"}, Doc: "a position: 0 is the first item"}

	return []*Builtin{
		{
			Name: "list_new",
			Doc:  "Makes a new list of a given size, with every item set to the same value. [] makes an empty list too.",
			Params: []Param{
				{Name: "size", Doc: "how many items", Default: Number{Int: 0}},
				{Name: "filled_with", Aliases: []string{"fill"}, Doc: "the value of every item", Default: Null{}},
			},
			Example: "row = list_new(3, filled_with = 0)\ncmd_print row",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				size, err := asWhole("list_new", "size", args[0])
				if err != nil {
					return nil, err
				}
				if size < 0 {
					return nil, fmt.Errorf("list_new can't make a list of %d items", size)
				}
				list := &List{}
				for range size {
					// A copy for each item: with list_new(3, filled_with = []),
					// changing one inner list mustn't change the others.
					list.Items = append(list.Items, copyOf(args[1]))
				}
				return list, nil
			},
		},
		{
			Name:    "list_add",
			Aliases: []string{"list_append", "list_push"},
			Doc:     "Adds an item at the end of the list.",
			Params:  []Param{listParam, itemParam},
			Example: "numbers = [1, 2]\nlist_add numbers, 3\ncmd_print numbers",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_add", "list", args[0])
				if err != nil {
					return nil, err
				}
				list.Items = append(list.Items, args[1])
				return Null{}, nil
			},
		},
		{
			Name:    "list_insert",
			Doc:     "Puts an item at a position; the items from there on move one place along.",
			Params:  []Param{listParam, atParam, itemParam},
			Example: "letters = [\"a\", \"c\"]\nlist_insert letters, at = 1, item = \"b\"\ncmd_print letters",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_insert", "list", args[0])
				if err != nil {
					return nil, err
				}
				// The end itself is a fine place to insert: at = list_size(list).
				at, err := listPosition("list_insert", list, args[1], len(list.Items)+1)
				if err != nil {
					return nil, err
				}
				list.Items = slices.Insert(list.Items, at, args[2])
				return Null{}, nil
			},
		},
		{
			Name:    "list_remove",
			Doc:     "Takes out the item at a position, and gives it back.",
			Params:  []Param{listParam, atParam},
			Example: "numbers = [10, 20, 30]\nremoved = list_remove(numbers, at = 1)\ncmd_print \"removed ${removed}, left ${numbers}\"",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_remove", "list", args[0])
				if err != nil {
					return nil, err
				}
				at, err := listPosition("list_remove", list, args[1], len(list.Items))
				if err != nil {
					return nil, err
				}
				removed := list.Items[at]
				list.Items = slices.Delete(list.Items, at, at+1)
				return removed, nil
			},
		},
		{
			Name:    "list_remove_item",
			Doc:     "Takes out the first item equal to the one given. Gives true if one was found, false if not.",
			Params:  []Param{listParam, itemParam},
			Example: "guests = [\"Ana\", \"Bo\"]\nlist_remove_item guests, \"Ana\"\ncmd_print guests",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_remove_item", "list", args[0])
				if err != nil {
					return nil, err
				}
				for i, item := range list.Items {
					if equal(item, args[1]) {
						list.Items = slices.Delete(list.Items, i, i+1)
						return Boolean{Value: true}, nil
					}
				}
				return Boolean{Value: false}, nil
			},
		},
		{
			Name:    "list_size",
			Aliases: []string{"list_length"},
			Doc:     "How many items the list has.",
			Params:  []Param{listParam},
			Example: "cmd_print list_size([5, 3, 8])",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_size", "list", args[0])
				if err != nil {
					return nil, err
				}
				return Number{Int: int64(len(list.Items))}, nil
			},
		},
		{
			Name:    "list_has",
			Aliases: []string{"list_contains"},
			Doc:     "Whether the list has an item equal to the one given: true or false.",
			Params:  []Param{listParam, itemParam},
			Example: "cmd_print list_has([5, 3, 8], 8)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_has", "list", args[0])
				if err != nil {
					return nil, err
				}
				return Boolean{Value: slices.ContainsFunc(list.Items, func(item Value) bool { return equal(item, args[1]) })}, nil
			},
		},
		{
			Name:    "list_position_of",
			Aliases: []string{"list_index_of"},
			Doc:     "The position of the first item equal to the one given, or null if there's none.",
			Params:  []Param{listParam, itemParam},
			Example: "cmd_print list_position_of([\"a\", \"b\", \"c\"], \"b\")",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_position_of", "list", args[0])
				if err != nil {
					return nil, err
				}
				for i, item := range list.Items {
					if equal(item, args[1]) {
						return Number{Int: int64(i)}, nil
					}
				}
				return Null{}, nil
			},
		},
		{
			Name:    "list_first",
			Doc:     "The first item. It's a mistake to ask an empty list.",
			Params:  []Param{listParam},
			Example: "cmd_print list_first([5, 3, 8])",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_first", "list", args[0])
				if err != nil {
					return nil, err
				}
				if len(list.Items) == 0 {
					return nil, fmt.Errorf("the list is empty, so it has no first item")
				}
				return list.Items[0], nil
			},
		},
		{
			Name:    "list_last",
			Doc:     "The last item. It's a mistake to ask an empty list.",
			Params:  []Param{listParam},
			Example: "cmd_print list_last([5, 3, 8])",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_last", "list", args[0])
				if err != nil {
					return nil, err
				}
				if len(list.Items) == 0 {
					return nil, fmt.Errorf("the list is empty, so it has no last item")
				}
				return list.Items[len(list.Items)-1], nil
			},
		},
		{
			Name:    "list_sort",
			Doc:     "Sorts the list from small to big (numbers) or alphabetically (text). All items must be numbers, or all text.",
			Params:  []Param{listParam},
			Example: "numbers = [5, 3, 8]\nlist_sort numbers\ncmd_print numbers",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_sort", "list", args[0])
				if err != nil {
					return nil, err
				}
				if err := checkSortable("list_sort", list.Items); err != nil {
					return nil, err
				}
				slices.SortStableFunc(list.Items, compareValues)
				return Null{}, nil
			},
		},
		{
			Name:    "list_reverse",
			Doc:     "Turns the list around: the last item becomes the first.",
			Params:  []Param{listParam},
			Example: "numbers = [1, 2, 3]\nlist_reverse numbers\ncmd_print numbers",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_reverse", "list", args[0])
				if err != nil {
					return nil, err
				}
				slices.Reverse(list.Items)
				return Null{}, nil
			},
		},
		{
			Name: "list_join",
			Doc:  "Makes one text from all the items, with a separator between them.",
			Params: []Param{
				listParam,
				{Name: "between", Aliases: []string{"separator"}, Doc: "the text to put between items", Default: String{Text: ""}},
			},
			Example: "cmd_print list_join([\"a\", \"b\", \"c\"], between = \", \")",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_join", "list", args[0])
				if err != nil {
					return nil, err
				}
				between, err := asText("list_join", "between", args[1])
				if err != nil {
					return nil, err
				}
				var parts []string
				for _, item := range list.Items {
					parts = append(parts, Show(item))
				}
				return String{Text: strings.Join(parts, between)}, nil
			},
		},
		{
			Name:    "list_keep",
			Aliases: []string{"list_filter"},
			Doc: "A new list with only the items for which the function gives true. " +
				"The same as: keep each item in list where ...",
			Params: []Param{
				listParam,
				{Name: "where", Aliases: []string{"condition"}, Doc: "a function that gets an item and gives true (keep it) or false"},
			},
			Example: "evens = list_keep [1, 2, 3, 4], where = (n) -> n % 2 == 0\ncmd_print evens",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_keep", "list", args[0])
				if err != nil {
					return nil, err
				}
				if !isFunction(args[1]) {
					return nil, wrongType("list_keep", "where", "a function", args[1])
				}
				kept := &List{}
				for _, item := range append([]Value(nil), list.Items...) {
					result, err := in.callValue(args[1], []Value{item})
					if err != nil {
						return nil, err
					}
					keep, isBoolean := result.(Boolean)
					if !isBoolean {
						return nil, fmt.Errorf("list_keep: the where function must give true or false, but gave %s", aType(result))
					}
					if keep.Value {
						kept.Items = append(kept.Items, item)
					}
				}
				return kept, nil
			},
		},
		{
			Name:    "list_transform",
			Aliases: []string{"list_map"},
			Doc: "A new list with what the function gives for each item. " +
				"The same as: transform each item in list into ...",
			Params: []Param{
				listParam,
				{Name: "into", Doc: "a function that gets an item and gives the new one"},
			},
			Example: "doubled = list_transform [1, 2, 3], into = (n) -> n * 2\ncmd_print doubled",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_transform", "list", args[0])
				if err != nil {
					return nil, err
				}
				if !isFunction(args[1]) {
					return nil, wrongType("list_transform", "into", "a function", args[1])
				}
				changed := &List{}
				for _, item := range append([]Value(nil), list.Items...) {
					result, err := in.callValue(args[1], []Value{item})
					if err != nil {
						return nil, err
					}
					changed.Items = append(changed.Items, result)
				}
				return changed, nil
			},
		},
		{
			Name: "list_slice",
			Doc:  "A new list with the items from one position to another, both included. The list itself doesn't change.",
			Params: []Param{
				listParam,
				{Name: "from", Doc: "the first position to take"},
				{Name: "to", Doc: "the last position to take (leave out for: to the end)", Default: Null{}},
			},
			Example: "cmd_print list_slice([10, 20, 30, 40], from = 1, to = 2)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				list, err := asList("list_slice", "list", args[0])
				if err != nil {
					return nil, err
				}
				from, err := asWhole("list_slice", "from", args[1])
				if err != nil {
					return nil, err
				}
				to := int64(len(list.Items)) - 1
				if _, isNull := args[2].(Null); !isNull {
					if to, err = asWhole("list_slice", "to", args[2]); err != nil {
						return nil, err
					}
				}
				// Like `repeat for ... from ... to`: a start past the end gives an
				// empty list, so slicing an empty list just works.
				from = max(from, 0)
				to = min(to, int64(len(list.Items))-1)
				if from > to {
					return &List{}, nil
				}
				return &List{Items: append([]Value(nil), list.Items[from:to+1]...)}, nil
			},
		},
	}
}

// listPosition checks a position given to a builtin: a whole number from 0
// to limit - 1.
func listPosition(builtin string, list *List, value Value, limit int) (int, error) {
	position, isWhole := wholeNumber(value)
	switch {
	case !isWhole:
		return 0, fmt.Errorf("%s needs a whole number for the position, but got %s", builtin, describeValue(value))
	case position < 0 || position >= int64(limit):
		if len(list.Items) == 0 {
			return 0, fmt.Errorf("%s: the list is empty, so there's nothing at position %d", builtin, position)
		}
		return 0, fmt.Errorf("%s: position %d isn't in the list (it has %s, positions 0 to %d)",
			builtin, position, countOf(len(list.Items), "item"), len(list.Items)-1)
	}
	return int(position), nil
}

// checkSortable makes sure items can be put in order: all numbers, or all text.
func checkSortable(builtin string, items []Value) error {
	if len(items) == 0 {
		return nil
	}
	first := items[0].TypeName()
	if first != "number" && first != "string" {
		return fmt.Errorf("%s can sort numbers or text, but the list has %s", builtin, aType(items[0]))
	}
	for _, item := range items {
		if item.TypeName() != first {
			return fmt.Errorf("%s can't sort a list that mixes %s and %s", builtin, aType(items[0]), aType(item))
		}
	}
	return nil
}

// compareValues orders two numbers or two strings (checkSortable has
// checked they're the same kind).
func compareValues(a, b Value) int {
	if x, isNumber := a.(Number); isNumber {
		y := b.(Number)
		if !x.IsDecimal && !y.IsDecimal {
			return cmp.Compare(x.Int, y.Int)
		}
		return cmp.Compare(x.asFloat(), y.asFloat())
	}
	return strings.Compare(a.(String).Text, b.(String).Text)
}
