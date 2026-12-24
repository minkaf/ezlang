package interpreter

import "fmt"

// The dict_ family (design.md §8). Verbs change the dictionary in place.
func dictBuiltins() []*Builtin {
	dictParam := Param{Name: "dict", Aliases: []string{"dictionary"}, Doc: "the dictionary"}
	keyParam := Param{Name: "key", Doc: "the key: text, a number, or true/false"}

	return []*Builtin{
		{
			Name:    "dict_has",
			Aliases: []string{"dict_contains"},
			Doc:     "Whether the dictionary has the key: true or false. Use it to tell a missing key from one whose value is null.",
			Params:  []Param{dictParam, keyParam},
			Example: "ages = {\"Ana\": 20}\ncmd_print dict_has(ages, \"Ana\")",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				dict, err := asDict("dict_has", "dict", args[0])
				if err != nil {
					return nil, err
				}
				if err := checkKey("dict_has", args[1]); err != nil {
					return nil, err
				}
				_, found := dict.Get(args[1])
				return Boolean{Value: found}, nil
			},
		},
		{
			Name:    "dict_keys",
			Doc:     "A new list with all the keys, in the order they were added.",
			Params:  []Param{dictParam},
			Example: "ages = {\"Ana\": 20, \"Bo\": 17}\ncmd_print dict_keys(ages)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				dict, err := asDict("dict_keys", "dict", args[0])
				if err != nil {
					return nil, err
				}
				return &List{Items: dict.Keys()}, nil
			},
		},
		{
			Name:    "dict_values",
			Doc:     "A new list with all the values, in the order their keys were added.",
			Params:  []Param{dictParam},
			Example: "ages = {\"Ana\": 20, \"Bo\": 17}\ncmd_print dict_values(ages)",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				dict, err := asDict("dict_values", "dict", args[0])
				if err != nil {
					return nil, err
				}
				return &List{Items: dict.Values()}, nil
			},
		},
		{
			Name:    "dict_remove",
			Doc:     "Takes a key (and its value) out. Gives back the value, or null if the key wasn't there.",
			Params:  []Param{dictParam, keyParam},
			Example: "ages = {\"Ana\": 20, \"Bo\": 17}\ndict_remove ages, \"Ana\"\ncmd_print ages",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				dict, err := asDict("dict_remove", "dict", args[0])
				if err != nil {
					return nil, err
				}
				if err := checkKey("dict_remove", args[1]); err != nil {
					return nil, err
				}
				if value, found := dict.Remove(args[1]); found {
					return value, nil
				}
				return Null{}, nil
			},
		},
		{
			Name:    "dict_size",
			Doc:     "How many keys the dictionary has.",
			Params:  []Param{dictParam},
			Example: "cmd_print dict_size({\"Ana\": 20, \"Bo\": 17})",
			Run: func(in *Interpreter, args []Value) (Value, error) {
				dict, err := asDict("dict_size", "dict", args[0])
				if err != nil {
					return nil, err
				}
				return Number{Int: int64(dict.Size())}, nil
			},
		},
	}
}

func checkKey(builtin string, key Value) error {
	if _, valid := keyOf(key); !valid {
		return fmt.Errorf("%s: a dictionary key must be text, a number, or true/false, but got %s", builtin, aType(key))
	}
	return nil
}
