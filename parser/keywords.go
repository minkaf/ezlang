package parser

import (
	"fmt"

	"ezlang/lexer"
)

// keywordUses says what each reserved keyword is for, and a name to use
// instead. It's for the error when a keyword is used as a name: `define
// make()` or `handle = 1` (design.md §11).
var keywordUses = map[string]struct{ use, instead string }{
	"if":         {"if starts a choice (if x > 1 { ... })", "check"},
	"else":       {"else is the other side of an if", "otherwise"},
	"repeat":     {"repeat starts a loop", "again"},
	"for":        {"for is part of a loop (repeat for i from 1 to 10)", "each_one"},
	"each":       {"each is part of a loop (repeat for each x in things)", "every"},
	"in":         {"in is part of a loop (repeat for each x in things)", "inside"},
	"while":      {"while is part of a loop (repeat while x < 10)", "during"},
	"until":      {"until is part of a loop (repeat until done)", "till"},
	"forever":    {"forever is part of a loop (repeat forever)", "always"},
	"stop":       {"stop leaves a loop", "halt"},
	"skip":       {"skip goes to the next round of a loop", "pass_over"},
	"define":     {"define makes a function", "definition"},
	"output":     {"output gives back a function's value", "result"},
	"data_group": {"data_group makes a group of data", "group"},
	"make":       {"make is for making data from a data_group (make Player with ...)", "create"},
	"with":       {"with comes before named values (make Player with name = \"Ana\")", "along"},
	"aka":        {"aka gives a parameter another name", "also_called"},
	"and":        {"and joins two conditions", "both"},
	"or":         {"or joins two conditions", "either"},
	"not":        {"not turns true into false", "negate"},
	"true":       {"true is a value", "is_true"},
	"false":      {"false is a value", "is_false"},
	"null":       {"null means no value", "nothing"},
	"attempt":    {"attempt calls a function that can fail", "try_it"},
	"handle":     {"handle is for failures (attempt ... handle problem { ... })", "answer"},
	"fail":       {"fail stops a function that can_fail", "failure"},
	"use":        {"use brings in another file (use \"tools.ez\")", "apply"},
}

// keywordAsName is the error for a keyword used where a name goes.
func keywordAsName(token lexer.Token) (message, hint string) {
	word := token.Literal
	message = fmt.Sprintf("'%s' is a keyword, so it can't be a name", word)
	if uses, known := keywordUses[word]; known {
		return message, fmt.Sprintf("%s. Pick another name, like %s", uses.use, uses.instead)
	}
	return message, fmt.Sprintf("pick another name, like my_%s", word)
}
