package interpreter

import (
	"fmt"
	"sort"
	"strings"

	"ezlang/ast"
)

// help.go is `help` (design.md §10): what a builtin, a family, a keyword or
// one of your own functions is for, with an example that runs.

// Help gives the help text for a topic: "" for the overview, or a name.
func (in *Interpreter) Help(topic string) string {
	if topic == "" {
		return in.helpOverview()
	}
	if b, found := in.builtins[topic]; found {
		return helpBuiltin(b)
	}
	if text, found := keywordHelp[topic]; found {
		return text
	}
	if family := in.family(topic); len(family) > 0 {
		return helpFamily(topic, family)
	}
	// help my_tools.draw_board: something in a module.
	if moduleName, member, isDotted := strings.Cut(topic, "."); isDotted {
		if value, found := in.variables.Get(moduleName); found {
			if module, isModule := value.(*Module); isModule {
				if inside, found := module.Env.GetLocal(member); found {
					return helpValue(topic, inside)
				}
				return fmt.Sprintf("The module %s has no '%s'. Type help %s to see what it has.\n", moduleName, member, moduleName)
			}
		}
	}
	if value, found := in.variables.Get(topic); found {
		return helpValue(topic, value)
	}

	var names []string
	for name := range in.builtins {
		names = append(names, name)
	}
	for name := range keywordHelp {
		names = append(names, name)
	}
	names = append(names, in.variables.Names()...)
	text := fmt.Sprintf("There's no help for '%s'.", topic)
	if suggestion := closest(topic, names); suggestion != "" {
		text += fmt.Sprintf(" Did you mean '%s'?", suggestion)
	}
	return text + " Type help on its own to see what there is.\n"
}

// family gives the builtins of a prefix family, like "list" for list_add,
// list_size... (each once, not once per alias), sorted by name.
func (in *Interpreter) family(prefix string) []*Builtin {
	seen := map[*Builtin]bool{}
	var members []*Builtin
	for _, b := range in.builtins {
		if strings.HasPrefix(b.Name, prefix+"_") && !seen[b] {
			seen[b] = true
			members = append(members, b)
		}
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return members
}

func (in *Interpreter) helpOverview() string {
	var b strings.Builder
	b.WriteString("Type help and a name to learn about it, like: help cmd_print, help list, help repeat\n\n")
	b.WriteString("Families of builtins (help cmd shows all the cmd_ ones):\n")
	for _, family := range []struct{ prefix, about string }{
		{"cmd", "the terminal: printing, colors, asking"},
		{"list", "lists: [1, 2, 3]"},
		{"dict", "dictionaries: {\"Ana\": 20}"},
		{"stack", "stacks: last in, first out"},
		{"queue", "queues: first in, first out"},
		{"math", "numbers"},
		{"string", "text"},
		{"file", "files and folders"},
		{"program", "other programs, and this one's arguments"},
		{"web", "web pages and APIs"},
		{"json", "JSON text, to and from lists and dictionaries"},
		{"image", "pictures: load, change, save, show"},
	} {
		fmt.Fprintf(&b, "  %-8s %s\n", family.prefix, family.about)
	}
	b.WriteString("Other builtins: copy_of, number_from\n\n")

	var words []string
	for word := range keywordHelp {
		words = append(words, word)
	}
	sort.Strings(words)
	b.WriteString("Keywords: " + strings.Join(words, ", ") + "\n")
	return b.String()
}

func helpBuiltin(b *Builtin) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n  %s\n", signature(b.Name, b.Params), b.Doc)
	if len(b.Aliases) > 0 {
		fmt.Fprintf(&text, "  Also called: %s\n", strings.Join(b.Aliases, ", "))
	}
	if b.CanFail {
		fmt.Fprintf(&text, "  Can fail, so it needs attempt: attempt %s(...) else value\n", b.Name)
	}
	if len(b.Params) > 0 {
		text.WriteString("\n")
		width := 0
		for _, p := range b.Params {
			width = max(width, len(p.explicitName()))
		}
		for _, p := range b.Params {
			fmt.Fprintf(&text, "  %-*s  %s", width, p.explicitName(), p.Doc)
			if p.Default != nil {
				fmt.Fprintf(&text, " (if left out: %s)", ShowQuoted(p.Default))
			}
			text.WriteString("\n")
		}
	}
	text.WriteString("\nExample:\n")
	for _, line := range strings.Split(b.Example, "\n") {
		fmt.Fprintf(&text, "  %s\n", line)
	}
	return text.String()
}

func helpFamily(prefix string, members []*Builtin) string {
	var text strings.Builder
	fmt.Fprintf(&text, "The %s_ family (help and a name shows more):\n", prefix)
	width := 0
	for _, b := range members {
		width = max(width, len(b.Name))
	}
	for _, b := range members {
		// The first sentence of the doc is enough here.
		doc, _, _ := strings.Cut(b.Doc, ". ")
		fmt.Fprintf(&text, "  %-*s  %s\n", width, b.Name, strings.TrimSuffix(doc, "."))
	}
	return text.String()
}

// signatureOf is how a function made with define was defined:
// greet(name aka person_name, times = 1) can_fail.
func signatureOf(f *Function) string {
	var params []string
	for _, p := range f.Define.Parameters {
		params = append(params, p.String())
	}
	text := fmt.Sprintf("%s(%s)", f.Name, strings.Join(params, ", "))
	if f.Define.CanFail {
		text += " can_fail"
	}
	return text
}

func helpFunction(f *Function) string {
	where := ""
	if f.File != "" {
		where = " in " + f.File
	}
	text := "define " + signatureOf(f)
	text += fmt.Sprintf("\n  Your own function, defined on line %d%s.\n", f.Define.Start.Line, where)
	if len(f.Define.Aliases) > 0 {
		var names []string
		for _, alias := range f.Define.Aliases {
			names = append(names, alias.Name)
		}
		text += "  Also called: " + strings.Join(names, ", ") + "\n"
	}
	return text
}

func helpDataGroup(g *DataGroup) string {
	if g.Define == nil { // made by ezlang itself, like Problem
		var fields []string
		for _, f := range g.Fields {
			fields = append(fields, f.Name)
		}
		return fmt.Sprintf("%s has: %s\n", g.Name, strings.Join(fields, ", "))
	}
	var fields []string
	for _, f := range g.Define.Fields {
		fields = append(fields, f.String())
	}
	return fmt.Sprintf("data_group %s { %s }\n  Your own data group, defined on line %d. Make one with: make %s with ...\n",
		g.Name, strings.Join(fields, "; "), g.Define.Start.Line, g.Name)
}

// signature is how a call looks: "cmd_print text, color, background".
func signature(name string, params []Param) string {
	if len(params) == 0 {
		return name + "()"
	}
	var names []string
	for _, p := range params {
		names = append(names, p.Name)
	}
	return name + " " + strings.Join(names, ", ")
}

// keywordHelp explains the keywords, each with a small example.
var keywordHelp = map[string]string{
	"if": "if runs code only when something is true, else runs other code otherwise:\n" +
		"  if age >= 18 {\n      cmd_print \"adult\"\n  } else if age > 12 {\n      cmd_print \"teen\"\n  } else {\n      cmd_print \"child\"\n  }\n",
	"repeat": "repeat runs code again and again. Every loop starts with it:\n" +
		"  repeat 3 times { ... }\n  repeat while x < 10 { ... }\n  repeat until done { ... }\n  repeat forever { ... }\n" +
		"  repeat for count from 1 to 10 { ... }        (also: down to, by)\n  repeat for each item in things { ... }\n" +
		"Inside, round is the round number (from 0), stop leaves the loop, and skip goes to the next round.\n",
	"stop": "stop leaves the loop it's in, right away:\n  repeat forever {\n      if done { stop }\n  }\n",
	"skip": "skip goes straight to the next round of the loop:\n  repeat for each n in numbers {\n      if n < 0 { skip }\n      cmd_print n\n  }\n",
	"define": "define makes a function: code with a name, to use again:\n" +
		"  define add(a, b) {\n      output a + b\n  }\n  define double(x) -> x * 2        (one-line form)\n" +
		"Parameters can have other names and defaults: define greet(name aka person_name, times = 1)\n",
	"output": "output ends a function and gives back a value:\n  define double(x) {\n      output x * 2\n  }\n",
	"data_group": "data_group groups some data under one name; make makes one:\n" +
		"  data_group Player {\n      name\n      health = 100\n  }\n  hero = make Player with name = \"Ana\"\n  cmd_print hero.health\n",
	"make": "make makes data from a data_group:\n  hero = make Player with name = \"Ana\", health = 50\n",
	"attempt": "attempt calls a function that can fail, and says what to do when it does:\n" +
		"  age = attempt number_from(text) else 0\n  age = attempt number_from(text) handle problem {\n      cmd_print problem.message\n  }\n" +
		"  attempt file_write path, text then {\n      cmd_print \"saved\"\n  } handle problem {\n      cmd_print problem.message\n  }\n" +
		"Plain attempt (no else or handle) passes the failure on to the caller.\n",
	"fail": "fail stops a function that can_fail, with a message about what went wrong:\n" +
		"  define read_age(text) can_fail {\n      if not string_is_number(text) { fail \"not a number\" }\n      output attempt number_from(text)\n  }\n",
	"keep":      "keep makes a new list with only some items:\n  adults = keep each p in people where p.age >= 18\n",
	"transform": "transform makes a new list with every item changed:\n  doubled = transform each n in numbers into n * 2\n",
	"find":      "find gives the first item that matches, or null:\n  ana = find each p in people where p.name == \"Ana\"\n",
	"sort":      "sort makes a new, sorted list:\n  sorted = sort numbers\n  by_age = sort each p in people by p.age\n(list_sort sorts the list itself instead.)\n",
	"max":       "max of gives the biggest:\n  biggest = max of numbers\n  oldest = max of each p in people by p.age\n(min of and sum of work the same way.)\n",
	"and":       "and, or, not combine true and false:\n  if age >= 18 and has_ticket { ... }\n  if not done { ... }\n",
	"help":      "help shows what something is for, with an example: help cmd_print, help list, help repeat\n",
}

// keywordHelp also answers for these.
func init() {
	keywordHelp["else"] = keywordHelp["if"]
	keywordHelp["min"] = keywordHelp["max"]
	keywordHelp["sum"] = keywordHelp["max"]
	keywordHelp["or"] = keywordHelp["and"]
	keywordHelp["not"] = keywordHelp["and"]
	keywordHelp["handle"] = keywordHelp["attempt"]
	keywordHelp["then"] = keywordHelp["attempt"]
	keywordHelp["can_fail"] = keywordHelp["fail"]
	keywordHelp["with"] = keywordHelp["make"]
	keywordHelp["round"] = keywordHelp["repeat"]
}

// executeHelp is `help` or `help name` written in the code.
func (in *Interpreter) executeHelp(s *ast.HelpStatement) {
	fmt.Fprint(in.out, in.Help(s.Topic))
}

// helpValue is the help for something with a name in the code: a function,
// data group or module of your own, or a variable.
func helpValue(name string, value Value) string {
	switch v := value.(type) {
	case *Function:
		return helpFunction(v)
	case *DataGroup:
		return helpDataGroup(v)
	case *Module:
		return helpModule(v)
	}
	return fmt.Sprintf("%s is a variable: %s\n", name, ShowQuoted(value))
}
