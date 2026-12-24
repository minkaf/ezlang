package interpreter

import (
	"fmt"

	"ezlang/ast"
	"ezlang/report"
)

// This file has lists and dictionaries in code: [1, 2], {"a": 1}, x[0], and
// x[0] = value (design.md §8).

func (in *Interpreter) evalList(e *ast.ListLiteral) (Value, *report.Error) {
	list := &List{}
	for _, item := range e.Items {
		value, err := in.eval(item)
		if err != nil {
			return nil, err
		}
		list.Items = append(list.Items, value)
	}
	return list, nil
}

func (in *Interpreter) evalDict(e *ast.DictLiteral) (Value, *report.Error) {
	dict := NewDict()
	for i := range e.Keys {
		key, err := in.evalKey(e.Keys[i])
		if err != nil {
			return nil, err
		}
		value, err := in.eval(e.Values[i])
		if err != nil {
			return nil, err
		}
		dict.Set(key, value)
	}
	return dict, nil
}

// evalKey works out a dictionary key, which must be text, a number or true/false.
func (in *Interpreter) evalKey(expression ast.Expression) (Value, *report.Error) {
	key, err := in.eval(expression)
	if err != nil {
		return nil, err
	}
	if _, valid := keyOf(key); !valid {
		return nil, errorAt(expression,
			fmt.Sprintf("a dictionary key must be text, a number, or true/false, but got %s", aType(key)), "")
	}
	return key, nil
}

// evalIndex is `x[i]`: a position in a list or in text, or a key in a dictionary.
func (in *Interpreter) evalIndex(e *ast.IndexExpression) (Value, *report.Error) {
	container, err := in.eval(e.Left)
	if err != nil {
		return nil, err
	}

	switch c := container.(type) {
	case *List:
		position, err := in.evalPosition(e.Index, len(c.Items), "list", "items")
		if err != nil {
			return nil, err
		}
		return c.Items[position], nil
	case String:
		letters := []rune(c.Text)
		position, err := in.evalPosition(e.Index, len(letters), "text", "letters")
		if err != nil {
			return nil, err
		}
		return String{Text: string(letters[position])}, nil
	case *Dict:
		key, err := in.evalKey(e.Index)
		if err != nil {
			return nil, err
		}
		if value, found := c.Get(key); found {
			return value, nil
		}
		return Null{}, nil // a missing key gives null (design.md §8)
	}
	return nil, cantIndex(e, container)
}

// assignIndex is `x[i] = value`.
func (in *Interpreter) assignIndex(target *ast.IndexExpression, value Value) *report.Error {
	container, err := in.eval(target.Left)
	if err != nil {
		return err
	}

	switch c := container.(type) {
	case *List:
		index, err := in.eval(target.Index)
		if err != nil {
			return err
		}
		position, err := checkPosition(index, target.Index, len(c.Items), "list", "items")
		if err != nil {
			// `numbers[3] = 1` on a list of 3: list_add was probably meant.
			if p, isWhole := wholeNumber(index); isWhole && p == int64(len(c.Items)) {
				err.Hint = fmt.Sprintf("to add an item at the end, use list_add %s, ...", target.Left)
			}
			return err
		}
		c.Items[position] = value
	case *Dict:
		key, err := in.evalKey(target.Index)
		if err != nil {
			return err
		}
		c.Set(key, value)
	case String:
		return errorAt(target, "text can't be changed in place",
			"make a new text instead, for example with ${ } or string_replace")
	default:
		return cantIndex(target, container)
	}

	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s = %s\n", target, ShowQuoted(value))
	}
	return nil
}

// evalPosition works out a position in a list (or in text) and checks it.
func (in *Interpreter) evalPosition(expression ast.Expression, size int, what, things string) (int, *report.Error) {
	index, err := in.eval(expression)
	if err != nil {
		return 0, err
	}
	return checkPosition(index, expression, size, what, things)
}

// checkPosition checks that a position is there: a whole number from 0 to
// size - 1. expression is what to underline when it isn't.
func checkPosition(index Value, expression ast.Expression, size int, what, things string) (int, *report.Error) {
	position, isWhole := wholeNumber(index)
	switch {
	case !isWhole:
		hint := "positions are whole numbers: 0, 1, 2, ..."
		if _, isText := index.(String); isText && what == "list" {
			hint = "for names instead of positions, use a dictionary: {\"name\": value}"
		}
		return 0, errorAt(expression,
			fmt.Sprintf("a position in a %s must be a whole number, but got %s", what, describeValue(index)), hint)
	case position < 0:
		return 0, errorAt(expression, fmt.Sprintf("positions start at 0, so %d isn't one", position),
			"for the last item, use position size - 1 (or list_last for a list)")
	case size == 0:
		return 0, errorAt(expression, fmt.Sprintf("the %s is empty, so there's nothing at position %d", what, position), "")
	case position >= int64(size):
		return 0, errorAt(expression, fmt.Sprintf("position %d is past the end: the %s has %s (positions 0 to %d)",
			position, what, countOf(size, things[:len(things)-1]), size-1), "")
	}
	return int(position), nil
}

func cantIndex(e ast.Expression, container Value) *report.Error {
	hint := ""
	if isFunction(container) {
		hint = fmt.Sprintf("to give %s a list, use parens: %s([...])", functionName(container), functionName(container))
	}
	return errorAt(e, fmt.Sprintf("[ ] takes a position from a list, text or dictionary, but this is %s", aType(container)), hint)
}

// defineDataGroup makes the template for a `data_group` and stores it under
// its name. Like define, it's done before the body runs.
func (in *Interpreter) defineDataGroup(s *ast.DataGroupStatement) *report.Error {
	name := s.Name.Name
	if _, isBuiltin := in.builtins[name]; isBuiltin {
		return errorAt(s.Name, fmt.Sprintf("'%s' is a builtin function, so it can't be a data group's name", name),
			"pick another name")
	}
	group := &DataGroup{Name: name, Define: s, Env: in.variables, Fields: paramsOf(s.Fields)}
	in.variables.SetLocal(name, group)
	return nil
}

// evalMake is `make Player with name = "Ana"`. The values are matched to the
// fields like named arguments to parameters, so the same rules and errors
// apply: unknown names suggest the closest one, missing fields are named.
func (in *Interpreter) evalMake(e *ast.MakeExpression) (Value, *report.Error) {
	value, err := in.eval(e.Group) // Player, or my_tools.Point
	if err != nil {
		return nil, err
	}
	group, isGroup := value.(*DataGroup)
	if !isGroup {
		return nil, errorAt(e.Group, fmt.Sprintf("make needs a data group, but %s is %s", e.Group, aType(value)),
			"make a data group first: data_group "+e.Group.String()+" { ... }")
	}

	var named []namedValue
	for _, field := range e.Fields {
		value, err := in.eval(field.Value)
		if err != nil {
			return nil, err
		}
		named = append(named, namedValue{name: field.Name, value: value})
	}
	values, problem := matchArguments(group.Name, group.Fields, nil, named, "data")
	if problem != nil {
		var where ast.Node = e
		if problem.where != nil {
			where = problem.where
		}
		return nil, errorAt(where, problem.message, problem.hint)
	}

	// Defaults are worked out now, for each make, so two Players never share
	// one default list.
	for i, field := range group.Define.Fields {
		if values[i] == nil {
			saved := in.variables
			in.variables = group.Env
			values[i], err = in.eval(field.Default)
			in.variables = saved
			if err != nil {
				return nil, err
			}
		}
	}
	return &Data{Group: group, Values: values}, nil
}

// evalField is `hero.health`.
func (in *Interpreter) evalField(e *ast.FieldExpression) (Value, *report.Error) {
	left, err := in.eval(e.Left)
	if err != nil {
		return nil, err
	}
	if module, isModule := left.(*Module); isModule {
		return moduleMember(module, e) // my_tools.draw_board
	}
	data, i, err := findField(e, left)
	if err != nil {
		return nil, err
	}
	return data.Values[i], nil
}

// assignField is `hero.health = 90`. Only fields the data group has can be
// set: a typo can't quietly add a new one.
func (in *Interpreter) assignField(target *ast.FieldExpression, value Value) *report.Error {
	left, err := in.eval(target.Left)
	if err != nil {
		return err
	}
	if module, isModule := left.(*Module); isModule {
		return errorAt(target, fmt.Sprintf("%s can't be changed from outside the module %s", target, module.Name),
			fmt.Sprintf("change it inside %s, for example with a function there", module.Path))
	}
	data, i, err := findField(target, left)
	if err != nil {
		return err
	}
	data.Values[i] = value
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s = %s\n", target, ShowQuoted(value))
	}
	return nil
}

// findField finds the field of `x.field` in left, the value of x.
func findField(e *ast.FieldExpression, left Value) (*Data, int, *report.Error) {
	data, isData := left.(*Data)
	if !isData {
		hint := ""
		if _, isDict := left.(*Dict); isDict {
			hint = fmt.Sprintf(`for a dictionary, use [ ]: %s["%s"]`, e.Left, e.Field.Name)
		}
		return nil, 0, errorAt(e, fmt.Sprintf("only data made with make has .%s, but %s is %s", e.Field.Name, e.Left, aType(left)), hint)
	}
	i := findParam(data.Group.Fields, e.Field.Name)
	if i < 0 {
		var names []string
		for _, field := range data.Group.Fields {
			names = append(names, field.Name)
			names = append(names, field.Aliases...)
		}
		hint := ""
		if suggestion := closest(e.Field.Name, names); suggestion != "" {
			hint = fmt.Sprintf("did you mean '%s'?", suggestion)
		}
		return nil, 0, errorAt(e.Field, fmt.Sprintf("%s has no data called '%s'", data.Group.Name, e.Field.Name), hint)
	}
	return data, i, nil
}
