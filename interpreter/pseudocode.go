package interpreter

import (
	"fmt"
	"slices"

	"ezlang/ast"
	"ezlang/report"
)

// This file runs the pseudocode expressions (design.md §9): keep, transform,
// find, sort, max of, min of, sum of. They all give something new and leave
// the original alone.

func (in *Interpreter) evalEach(e *ast.EachExpression) (Value, *report.Error) {
	collection, err := in.eval(e.Collection)
	if err != nil {
		return nil, err
	}
	items, err := itemsOf(collection, e.Collection, e.Kind+" each")
	if err != nil {
		return nil, err
	}
	if e.Item == nil {
		return in.eachWithoutItem(e, items)
	}

	// The item's name only exists while the expression runs: afterwards it's
	// back to what it was (or gone).
	env := in.variables
	name := e.Item.Name
	saved, hadValue := env.GetLocal(name)
	defer func() {
		if hadValue {
			env.SetLocal(name, saved)
		} else {
			env.Delete(name)
		}
	}()
	clauseFor := func(item Value) (Value, *report.Error) {
		env.SetLocal(name, item)
		return in.eval(e.Clause)
	}

	switch e.Kind {
	case "keep", "find":
		var kept []Value
		for _, item := range items {
			value, err := clauseFor(item)
			if err != nil {
				return nil, err
			}
			isTrue, isBoolean := value.(Boolean)
			if !isBoolean {
				return nil, errorAt(e.Clause, "where needs true or false, but got "+aType(value),
					fmt.Sprintf("compare something, like: where %s > 0", name))
			}
			if isTrue.Value {
				if e.Kind == "find" {
					return item, nil
				}
				kept = append(kept, item)
			}
		}
		if e.Kind == "find" {
			return Null{}, nil // nothing matched
		}
		return &List{Items: kept}, nil

	case "transform":
		var changed []Value
		for _, item := range items {
			value, err := clauseFor(item)
			if err != nil {
				return nil, err
			}
			changed = append(changed, value)
		}
		return &List{Items: changed}, nil
	}

	// sort, max, min and sum work on the `by` value of each item.
	var keys []Value
	for _, item := range items {
		key, err := clauseFor(item)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return orderedResult(e, items, keys, e.Clause)
}

// eachWithoutItem is the short form: `max of numbers`, `sort numbers`. The
// items are their own keys.
func (in *Interpreter) eachWithoutItem(e *ast.EachExpression, items []Value) (Value, *report.Error) {
	return orderedResult(e, items, items, e.Collection)
}

// orderedResult does sort, max, min and sum: items[i] goes with keys[i].
// keysNode is what to underline when a key is wrong.
func orderedResult(e *ast.EachExpression, items, keys []Value, keysNode ast.Expression) (Value, *report.Error) {
	if e.Kind == "sum" {
		total := Number{Int: 0}
		for _, key := range keys {
			number, isNumber := key.(Number)
			if !isNumber {
				return nil, errorAt(keysNode, "sum of needs numbers, but got "+aType(key), "")
			}
			var problem string
			if total, problem = arithmetic("+", total, number); problem != "" {
				return nil, errorAt(e, problem, "")
			}
		}
		return total, nil
	}

	if err := checkSortable(e.Kind, keys); err != nil {
		return nil, errorAt(keysNode, err.Error(), "")
	}

	if e.Kind == "sort" {
		order := make([]int, len(items))
		for i := range order {
			order[i] = i
		}
		// Stable: items with the same key keep their order.
		slices.SortStableFunc(order, func(a, b int) int { return compareValues(keys[a], keys[b]) })
		sorted := make([]Value, len(items))
		for i, j := range order {
			sorted[i] = items[j]
		}
		return &List{Items: sorted}, nil
	}

	// max or min: the item with the biggest (smallest) key, the first one on a tie.
	if len(items) == 0 {
		word := "biggest"
		if e.Kind == "min" {
			word = "smallest"
		}
		return nil, errorAt(e, fmt.Sprintf("%s of: the list is empty, so nothing is the %s", e.Kind, word),
			"check first, for example with list_size")
	}
	want := 1
	if e.Kind == "min" {
		want = -1
	}
	best := 0
	for i := range keys {
		if compareValues(keys[i], keys[best]) == want {
			best = i
		}
	}
	return items[best], nil
}

// itemsOf gives the things to go through, for `repeat for each` and the
// pseudocode expressions: a copy of a list's items, the keys of a
// dictionary, or the letters of a string.
func itemsOf(collection Value, where ast.Expression, what string) ([]Value, *report.Error) {
	switch c := collection.(type) {
	case *List:
		return append([]Value(nil), c.Items...), nil
	case *Dict:
		return c.Keys(), nil
	case String:
		var letters []Value
		for _, letter := range c.Text { // letters, not bytes: "héllo" has 5
			letters = append(letters, String{Text: string(letter)})
		}
		return letters, nil
	}
	return nil, errorAt(where, fmt.Sprintf("%s needs a list, a dictionary or a string, but got %s", what, aType(collection)), "")
}

// evalFunctionLiteral makes the function for `(p) -> p.age >= 18`.
func (in *Interpreter) evalFunctionLiteral(e *ast.FunctionLiteral) (Value, *report.Error) {
	return &Function{Name: e.Define.Name.Name, Define: e.Define, Env: in.variables, Params: paramsOf(e.Define.Parameters),
		File: in.currentFile}, nil
}
