// Package ast defines the tree the parser builds: the structure of a program.
package ast

import (
	"strconv"
	"strings"

	"ezlang/lexer"
)

// Range is where a node sits in the source. Every node has one, so errors can
// underline exactly the right code, and future tools (formatter, LSP) can use it.
type Range struct {
	Start lexer.Position
	End   lexer.Position
}

func (r Range) NodeRange() Range { return r }

// Node is anything in the tree. String() gives back code-like text with
// explicit parens, e.g. `cmd_print "hi"` becomes `cmd_print("hi")`, so parser
// tests can compare short strings.
type Node interface {
	String() string
	NodeRange() Range
}

// Statement is something that runs: a line of code.
type Statement interface {
	Node
	statementNode()
}

// Expression is something that gives a value.
type Expression interface {
	Node
	expressionNode()
}

// --- Program ---

type Program struct {
	Statements []Statement
	// The parser sets comments aside here. Nothing uses them yet; the future
	// formatter will need them.
	Comments []lexer.Token
}

func (p *Program) String() string {
	var lines []string
	for _, s := range p.Statements {
		lines = append(lines, s.String())
	}
	return strings.Join(lines, "\n")
}

func (p *Program) NodeRange() Range {
	if len(p.Statements) == 0 {
		return Range{}
	}
	return Range{
		Start: p.Statements[0].NodeRange().Start,
		End:   p.Statements[len(p.Statements)-1].NodeRange().End,
	}
}

// --- Statements ---

// ExpressionStatement is an expression used as a whole line, like a call:
// `cmd_print "hi"`.
type ExpressionStatement struct {
	Range
	Expression Expression
}

func (s *ExpressionStatement) statementNode() {}
func (s *ExpressionStatement) String() string { return s.Expression.String() }

// AssignStatement is `target = value`. The target is a name (`age = 10`) or
// a position in a list or dictionary (`numbers[0] = 5`, `ages["Cy"] = 30`).
type AssignStatement struct {
	Range
	Target Expression // an *Identifier or an *IndexExpression
	Value  Expression
}

func (s *AssignStatement) statementNode() {}
func (s *AssignStatement) String() string { return s.Target.String() + " = " + s.Value.String() }

// --- Expressions ---

type Identifier struct {
	Range
	Name string
}

func (e *Identifier) expressionNode() {}
func (e *Identifier) String() string  { return e.Name }

// NumberLiteral is a number written in the code. Whole numbers and decimals
// are kept apart so whole numbers stay exact.
type NumberLiteral struct {
	Range
	Text      string // as written
	IsDecimal bool
	Int       int64   // used when IsDecimal is false
	Float     float64 // used when IsDecimal is true
}

func (e *NumberLiteral) expressionNode() {}
func (e *NumberLiteral) String() string  { return e.Text }

type StringLiteral struct {
	Range
	Value string // escapes already decoded
}

func (e *StringLiteral) expressionNode() {}
func (e *StringLiteral) String() string  { return strconv.Quote(e.Value) }

// CallExpression is `name(a, b)` or `name a, b`. Both look the same in the
// tree. Named holds the `b = 2` arguments, which always come after the others.
type CallExpression struct {
	Range
	Function   Expression
	Arguments  []Expression
	Named      []*NamedArgument
	UsesParens bool // false for `cmd_print "hi"`; kept for the future formatter
	UsesWith   bool // `add with a = 1`; kept for the future formatter
	Attempted  bool // it's right after `attempt`, so it may call a function that can fail
}

// NamedArgument is `b = 2` in a call.
type NamedArgument struct {
	Name  *Identifier
	Value Expression
}

func (e *CallExpression) expressionNode() {}
func (e *CallExpression) String() string {
	var args []string
	for _, a := range e.Arguments {
		args = append(args, a.String())
	}
	for _, n := range e.Named {
		args = append(args, n.Name.Name+" = "+n.Value.String())
	}
	return e.Function.String() + "(" + strings.Join(args, ", ") + ")"
}

// InterpolatedString is a string with ${ } in it. Texts and Values take turns,
// starting and ending with a text (which may be ""), so there is always one
// more text than values:
//
//	"a ${x} b ${y}"   Texts: "a ", " b ", ""   Values: x, y
type InterpolatedString struct {
	Range
	Texts  []string
	Values []Expression
}

func (e *InterpolatedString) expressionNode() {}
func (e *InterpolatedString) String() string {
	var b strings.Builder
	b.WriteString(`"`)
	for i, text := range e.Texts {
		quoted := strconv.Quote(text)
		b.WriteString(quoted[1 : len(quoted)-1]) // without the quotes
		if i < len(e.Values) {
			b.WriteString("${" + e.Values[i].String() + "}")
		}
	}
	b.WriteString(`"`)
	return b.String()
}

// PrefixExpression is an operator in front of a value: `-x`.
type PrefixExpression struct {
	Range
	Operator string
	Right    Expression
}

func (e *PrefixExpression) expressionNode() {}
func (e *PrefixExpression) String() string {
	if e.Operator == "not" { // a word needs a space: (not x), but (-x)
		return "(not " + e.Right.String() + ")"
	}
	return "(" + e.Operator + e.Right.String() + ")"
}

// InfixExpression is an operator between two values: `a + b`, `x < 10`.
// String() adds parens, so `1 + 2 * 3` shows as `(1 + (2 * 3))` and tests
// can check precedence.
type InfixExpression struct {
	Range
	Left     Expression
	Operator string
	Right    Expression
}

func (e *InfixExpression) expressionNode() {}
func (e *InfixExpression) String() string {
	return "(" + e.Left.String() + " " + e.Operator + " " + e.Right.String() + ")"
}

type BooleanLiteral struct {
	Range
	Value bool
}

func (e *BooleanLiteral) expressionNode() {}
func (e *BooleanLiteral) String() string  { return strconv.FormatBool(e.Value) }

type NullLiteral struct {
	Range
}

func (e *NullLiteral) expressionNode() {}
func (e *NullLiteral) String() string  { return "null" }

// --- Blocks and control flow ---

// Block is `{ ... }`: statements run in order. It doesn't make a new scope
// (design.md §5).
type Block struct {
	Range
	Statements []Statement
}

func (s *Block) statementNode() {}

// String puts the whole block on one line, so parser tests stay short:
// `{ a; b }`.
func (s *Block) String() string {
	if len(s.Statements) == 0 {
		return "{ }"
	}
	var parts []string
	for _, statement := range s.Statements {
		parts = append(parts, statement.String())
	}
	return "{ " + strings.Join(parts, "; ") + " }"
}

// IfStatement is `if condition { ... } else ...`. Else is nil, a *Block, or
// another *IfStatement for `else if`.
type IfStatement struct {
	Range
	Condition Expression
	Then      *Block
	Else      Statement
}

func (s *IfStatement) statementNode() {}
func (s *IfStatement) String() string {
	text := "if " + s.Condition.String() + " " + s.Then.String()
	if s.Else != nil {
		text += " else " + s.Else.String()
	}
	return text
}

// --- Loops (design.md §6). Every loop starts with `repeat`. ---

// RepeatTimes is `repeat 3 times { ... }`.
type RepeatTimes struct {
	Range
	Count Expression
	Body  *Block
}

func (s *RepeatTimes) statementNode() {}
func (s *RepeatTimes) String() string {
	return "repeat " + s.Count.String() + " times " + s.Body.String()
}

// RepeatForever is `repeat forever { ... }`. Only `stop` ends it.
type RepeatForever struct {
	Range
	Body *Block
}

func (s *RepeatForever) statementNode() {}
func (s *RepeatForever) String() string { return "repeat forever " + s.Body.String() }

// RepeatWhile is `repeat while x { ... }`, or `repeat until x { ... }` when
// Until is true (then it runs as long as the condition is false).
type RepeatWhile struct {
	Range
	Until     bool
	Condition Expression
	Body      *Block
}

func (s *RepeatWhile) statementNode() {}
func (s *RepeatWhile) String() string {
	keyword := "while"
	if s.Until {
		keyword = "until"
	}
	return "repeat " + keyword + " " + s.Condition.String() + " " + s.Body.String()
}

// RepeatCount is `repeat for count from 1 to 10 by 2 { ... }`. Down is true
// for `from 10 down to 1`. By is nil when not given (a step of 1).
type RepeatCount struct {
	Range
	Variable *Identifier
	From     Expression
	To       Expression
	Down     bool
	By       Expression
	Body     *Block
}

func (s *RepeatCount) statementNode() {}
func (s *RepeatCount) String() string {
	text := "repeat for " + s.Variable.Name + " from " + s.From.String()
	if s.Down {
		text += " down"
	}
	text += " to " + s.To.String()
	if s.By != nil {
		text += " by " + s.By.String()
	}
	return text + " " + s.Body.String()
}

// RepeatEach is `repeat for each item in things { ... }`, or with two names
// `repeat for each name, score in scores { ... }` (Key is nil with one name).
type RepeatEach struct {
	Range
	Key        *Identifier
	Item       *Identifier
	Collection Expression
	Body       *Block
}

func (s *RepeatEach) statementNode() {}
func (s *RepeatEach) String() string {
	names := s.Item.Name
	if s.Key != nil {
		names = s.Key.Name + ", " + s.Item.Name
	}
	return "repeat for each " + names + " in " + s.Collection.String() + " " + s.Body.String()
}

// StopStatement is `stop`: leave the loop now.
type StopStatement struct{ Range }

func (s *StopStatement) statementNode() {}
func (s *StopStatement) String() string { return "stop" }

// SkipStatement is `skip`: go straight to the next round of the loop.
type SkipStatement struct{ Range }

func (s *SkipStatement) statementNode() {}
func (s *SkipStatement) String() string { return "skip" }

// --- Functions (design.md §7) ---

// Parameter is one name in `define greet(name aka person_name, times = 1)`.
// Aliases holds the `aka` names. Default is nil when the parameter must be given.
type Parameter struct {
	Name    *Identifier
	Aliases []*Identifier
	Default Expression
}

func (p *Parameter) String() string {
	text := p.Name.Name
	for _, alias := range p.Aliases {
		text += " aka " + alias.Name
	}
	if p.Default != nil {
		text += " = " + p.Default.String()
	}
	return text
}

// DefineStatement is `define name(params) { ... }`, or the one-line form
// `define name(params) -> expression`. Exactly one of Body and Arrow is set.
type DefineStatement struct {
	Range
	Name       *Identifier
	Aliases    []*Identifier // from `@alias` lines above the define
	CanFail    bool          // `define read_age(text) can_fail { ... }`
	Parameters []*Parameter
	Body       *Block
	Arrow      Expression
}

func (s *DefineStatement) statementNode() {}
func (s *DefineStatement) String() string {
	var params []string
	for _, p := range s.Parameters {
		params = append(params, p.String())
	}
	text := ""
	if len(s.Aliases) > 0 {
		var names []string
		for _, alias := range s.Aliases {
			names = append(names, alias.Name)
		}
		text = "@alias " + strings.Join(names, ", ") + "; "
	}
	text += "define " + s.Name.Name + "(" + strings.Join(params, ", ") + ")"
	if s.CanFail {
		text += " can_fail"
	}
	if s.Arrow != nil {
		return text + " -> " + s.Arrow.String()
	}
	return text + " " + s.Body.String()
}

// OutputStatement is `output value`: the function ends and gives the value.
// Value is nil for a bare `output` (the function gives null).
type OutputStatement struct {
	Range
	Value Expression
}

func (s *OutputStatement) statementNode() {}
func (s *OutputStatement) String() string {
	if s.Value == nil {
		return "output"
	}
	return "output " + s.Value.String()
}

// --- Lists and dictionaries (design.md §8) ---

// ListLiteral is `[1, 2, 3]`.
type ListLiteral struct {
	Range
	Items []Expression
}

func (e *ListLiteral) expressionNode() {}
func (e *ListLiteral) String() string {
	var items []string
	for _, item := range e.Items {
		items = append(items, item.String())
	}
	return "[" + strings.Join(items, ", ") + "]"
}

// DictLiteral is `{"Ana": 20, "Bo": 17}`. Keys[i] goes with Values[i].
type DictLiteral struct {
	Range
	Keys   []Expression
	Values []Expression
}

func (e *DictLiteral) expressionNode() {}
func (e *DictLiteral) String() string {
	var pairs []string
	for i := range e.Keys {
		pairs = append(pairs, e.Keys[i].String()+": "+e.Values[i].String())
	}
	return "{" + strings.Join(pairs, ", ") + "}"
}

// IndexExpression is `numbers[0]` or `ages["Ana"]`.
type IndexExpression struct {
	Range
	Left  Expression
	Index Expression
}

func (e *IndexExpression) expressionNode() {}
func (e *IndexExpression) String() string  { return e.Left.String() + "[" + e.Index.String() + "]" }

// --- Data groups (design.md §8) ---

// DataGroupStatement is
//
//	data_group Player {
//	    name
//	    health = 100
//	}
//
// Each field is like a parameter: a name, `aka` names, and maybe a default.
type DataGroupStatement struct {
	Range
	Name   *Identifier
	Fields []*Parameter
}

func (s *DataGroupStatement) statementNode() {}
func (s *DataGroupStatement) String() string {
	var fields []string
	for _, f := range s.Fields {
		fields = append(fields, f.String())
	}
	if len(fields) == 0 {
		return "data_group " + s.Name.Name + " { }"
	}
	return "data_group " + s.Name.Name + " { " + strings.Join(fields, "; ") + " }"
}

// MakeExpression is `make Player with name = "Ana"`. Group is the data
// group's name, or a data group in a module: `make my_tools.Point`.
type MakeExpression struct {
	Range
	Group  Expression // an *Identifier or a *FieldExpression
	Fields []*NamedArgument
}

func (e *MakeExpression) expressionNode() {}
func (e *MakeExpression) String() string {
	if len(e.Fields) == 0 {
		return "(make " + e.Group.String() + ")"
	}
	var fields []string
	for _, f := range e.Fields {
		fields = append(fields, f.Name.Name+" = "+f.Value.String())
	}
	return "(make " + e.Group.String() + " with " + strings.Join(fields, ", ") + ")"
}

// FieldExpression is `hero.health`.
type FieldExpression struct {
	Range
	Left  Expression
	Field *Identifier
}

func (e *FieldExpression) expressionNode() {}
func (e *FieldExpression) String() string  { return e.Left.String() + "." + e.Field.Name }

// --- Pseudocode expressions (design.md §9) ---

// EachExpression is one of the pseudocode expressions:
//
//	keep each p in people where p.age >= 18     Kind "keep", Clause = the where
//	transform each n in numbers into n * 2      Kind "transform", Clause = the into
//	find each p in people where p.name == "Ana" Kind "find"
//	sort each p in people by p.name             Kind "sort", Clause = the by
//	max of each p in people by p.age            Kind "max" (also "min", "sum")
//	max of numbers                              Item and Clause are nil
//	sort numbers                                Item and Clause are nil
type EachExpression struct {
	Range
	Kind       string
	Item       *Identifier
	Collection Expression
	Clause     Expression
}

func (e *EachExpression) expressionNode() {}
func (e *EachExpression) String() string {
	of := ""
	if e.Kind == "max" || e.Kind == "min" || e.Kind == "sum" {
		of = " of"
	}
	if e.Item == nil {
		return "(" + e.Kind + of + " " + e.Collection.String() + ")"
	}
	return "(" + e.Kind + of + " each " + e.Item.Name + " in " + e.Collection.String() +
		" " + e.ClauseWord() + " " + e.Clause.String() + ")"
}

// ClauseWord is the word before the clause: where, into or by.
func (e *EachExpression) ClauseWord() string {
	switch e.Kind {
	case "keep", "find":
		return "where"
	case "transform":
		return "into"
	}
	return "by"
}

// FunctionLiteral is a function without a name, written where it's used:
// `(p) -> p.age >= 18`. Define holds it as a one-line define, so it runs
// exactly like `define f(p) -> p.age >= 18`.
type FunctionLiteral struct {
	Range
	Define *DefineStatement
}

func (e *FunctionLiteral) expressionNode() {}
func (e *FunctionLiteral) String() string {
	var params []string
	for _, p := range e.Define.Parameters {
		params = append(params, p.String())
	}
	return "((" + strings.Join(params, ", ") + ") -> " + e.Define.Arrow.String() + ")"
}

// --- Failures (design.md §12) ---

// FailStatement is `fail "message"`: the function stops, and the failure
// goes to whoever attempted it.
type FailStatement struct {
	Range
	Message Expression
}

func (s *FailStatement) statementNode() {}
func (s *FailStatement) String() string { return "fail " + s.Message.String() }

// AttemptExpression is one of
//
//	attempt read_age(answer)                         passes a failure on
//	attempt read_age(answer) else 0                  Else is the value on failure
//	attempt read_age(answer) handle problem { ... }  Handler runs on failure
//	attempt save(x) then { ... } handle problem { ... }   Then runs when it worked
type AttemptExpression struct {
	Range
	Call        *CallExpression
	Else        Expression
	Then        *Block // runs when the call worked: attempt f() then { ... }
	ProblemName *Identifier
	Handler     *Block
}

func (e *AttemptExpression) expressionNode() {}
func (e *AttemptExpression) String() string {
	text := "(attempt " + e.Call.String()
	if e.Then != nil {
		text += " then " + e.Then.String()
	}
	switch {
	case e.Else != nil:
		text += " else " + e.Else.String()
	case e.Handler != nil:
		text += " handle " + e.ProblemName.Name + " " + e.Handler.String()
	}
	return text + ")"
}

// HelpStatement is `help` or `help cmd_print` (design.md §10). Topic is the
// name written after help, or "" for the overview.
type HelpStatement struct {
	Range
	Topic string
}

func (s *HelpStatement) statementNode() {}
func (s *HelpStatement) String() string { return strings.TrimSpace("help " + s.Topic) }

// UseStatement is `use "tools/my_tools.ez"`: another file, as a module
// (design.md §7). Name is what it's called here: the file's name without .ez.
type UseStatement struct {
	Range
	Path string
	Name string
}

func (s *UseStatement) statementNode() {}
func (s *UseStatement) String() string { return "use " + strconv.Quote(s.Path) }
