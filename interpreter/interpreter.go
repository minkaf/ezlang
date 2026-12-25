// Package interpreter runs the tree the parser built.
package interpreter

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"strings"
	"time"

	"ezlang/ast"
	"ezlang/report"
)

// Interpreter holds everything a running program needs. There is no global
// state anywhere in this package, so several interpreters can exist at once
// (needed for embedding ezlang in other programs later).
type Interpreter struct {
	out       io.Writer
	builtins  map[string]*Builtin // by name and by every alias
	variables *Environment

	// How many loops are running right now. Used for `round`.
	loopDepth int
	// How many function calls deep we are, to stop runaway recursion.
	callDepth int
	// The value of the `output` that is ending the current function.
	outputValue Value

	// The call of the builtin that is running, so a function it calls (with
	// callValue) can say where it was called from.
	builtinCall *ast.CallExpression

	// Modules (modules.go). MainFile is the file being run (its folder is
	// where its uses are looked for). ReadModule reads a module's file (a
	// built program reads its own copy). Sources has the code of every module
	// loaded, for showing errors in it.
	MainFile    string
	ReadModule  func(path string) ([]byte, error)
	Sources     map[string]string
	modules     map[string]*Module // loaded, by path
	loading     map[string]bool    // being loaded right now, to catch two files using each other
	currentFile string             // the module whose code is running ("" for the file being run)

	// The function running now (for the `problem.function` of a failure),
	// and the data group of `problem` values.
	currentFunction string
	problemGroup    *DataGroup

	// For math_random. Each interpreter has its own, so there's no global state.
	random *rand.Rand

	// The terminal, set up by main (design.md §10). Input is where cmd_ask
	// reads from (nil: there's none). Terminal says the output is a real
	// terminal, so colors and cursor control work; TrueColor that it shows
	// 24-bit color; NoColor that the user asked for no colors (NO_COLOR).
	// TerminalSize gives its width and height.
	Input        io.Reader
	ErrOut       io.Writer // where other programs' error messages go (program_run)
	Args         []string  // the words typed after the script's name (program_args)
	Terminal     bool
	TrueColor    bool
	NoColor      bool
	TerminalSize func() (width, height int, ok bool)

	inputReader *bufio.Reader // reads Input line by line
	keyboard    *keyReader    // for cmd_read_key and cmd_wait_key, once one is used (keys.go)

	// RawMode switches the terminal to key-by-key reading and gives what
	// switches it back (nil if it can't). OnInterrupt is what Ctrl+C does then
	// (raw mode turns it into a key). Both are set up by main.
	RawMode       func() (restore func())
	OnInterrupt   func()
	rawRestore    func()
	cursorHidden  bool       // so RestoreTerminal can show it again
	sizeGroup     *DataGroup // the data group of what cmd_size gives
	fileInfoGroup *DataGroup // what file_info gives
	mouseGroup    *DataGroup // what cmd_mouse gives
	mouseX        int        // where the last mouse key was (keys.go)
	mouseY        int
	screen        *screen // the frame of cmd_screen_start, while it's on (screen.go)

	// For web_: how requests introduce themselves, the HTTP client (made on
	// first use), and the data group of web_request's answer.
	UserAgent     string
	webClient     *http.Client
	responseGroup *DataGroup
	requestGroup  *DataGroup // what a web_serve handler gets

	// ShowError shows an error that doesn't stop the program: a mistake while
	// a web server answers a request. main sets it up to show the code.
	ShowError func(*report.Error)

	// Trace, when set, gets a line for each statement before it runs, and one
	// for each variable that changes (--trace).
	Trace io.Writer
}

// New makes an interpreter that writes program output to out.
func New(out io.Writer) *Interpreter {
	in := &Interpreter{
		out:           out,
		builtins:      map[string]*Builtin{},
		variables:     NewEnvironment(),
		random:        rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0)),
		problemGroup:  builtinGroup("Problem", "message", "line", "function"),
		sizeGroup:     builtinGroup("Size", "width", "height"),
		fileInfoGroup: builtinGroup("FileInfo", "name", "path", "is_folder", "size", "modified", "extension"),
		mouseGroup:    builtinGroup("Mouse", "x", "y"),
		responseGroup: builtinGroup("Response", "status", "body", "headers"),
		requestGroup:  builtinGroup("Request", "method", "path", "query", "body", "headers"),
		UserAgent:     "ezlang",
		ReadModule:    readModuleFile,
		Sources:       map[string]string{},
		modules:       map[string]*Module{},
		loading:       map[string]bool{},
	}
	for _, family := range [][]*Builtin{
		cmdBuiltins(), promptBuiltins(), screenBuiltins(), listBuiltins(), dictBuiltins(), stackBuiltins(), mathBuiltins(), stringBuiltins(),
		fileBuiltins(), programBuiltins(), webBuiltins(), webServerBuiltins(), jsonBuiltins(), imageBuiltins(),
		generalBuiltins(),
	} {
		for _, b := range family {
			in.Register(b)
		}
	}
	return in
}

// Run runs a whole program, stopping at the first runtime error.
func (in *Interpreter) Run(program *ast.Program) *report.Error {
	_, err := in.executeBody(program.Statements)
	if err != nil && err.Failure {
		return unhandled(err) // nothing attempted it
	}
	return err
}

// flow says how a statement finished: normally, or by jumping out with
// `stop` or `skip`. The jump travels up through ifs until a loop handles it.
type flow int

const (
	flowNormal flow = iota
	flowStop        // `stop`: leave the loop
	flowSkip        // `skip`: go to the next round
	flowOutput      // `output`: leave the function (the value is in in.outputValue)
)

// executeAll runs statements in order. It ends early on an error, or on a
// stop/skip/output (which it passes up to the loop or function).
func (in *Interpreter) executeAll(statements []ast.Statement) (flow, *report.Error) {
	for _, statement := range statements {
		jump, err := in.execute(statement)
		if err != nil || jump != flowNormal {
			return jump, err
		}
	}
	return flowNormal, nil
}

// executeBody runs the statements of the whole script or of a function body.
func (in *Interpreter) executeBody(statements []ast.Statement) (flow, *report.Error) {
	if err := in.defineFirst(statements); err != nil {
		return flowNormal, err
	}
	return in.executeAll(statements)
}

// defineFirst makes the defines and data groups of a body before anything
// in it runs, so a function can be called on a line above its define
// (design.md §7): the main idea can come first, helpers below.
func (in *Interpreter) defineFirst(statements []ast.Statement) *report.Error {
	// Modules first: functions may use them.
	for _, statement := range statements {
		if use, isUse := statement.(*ast.UseStatement); isUse {
			if err := in.use(use); err != nil {
				return err
			}
		}
	}
	for _, statement := range statements {
		if define, isDefine := statement.(*ast.DefineStatement); isDefine {
			if err := in.define(define); err != nil {
				return err
			}
		}
		if group, isGroup := statement.(*ast.DataGroupStatement); isGroup {
			if err := in.defineDataGroup(group); err != nil {
				return err
			}
		}
	}
	return nil
}

func (in *Interpreter) execute(statement ast.Statement) (flow, *report.Error) {
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace] line %d: %s\n", statement.NodeRange().Start.Line, traceText(statement))
	}

	switch s := statement.(type) {
	case *ast.DataGroupStatement:
		return flowNormal, in.defineDataGroup(s)

	case *ast.DefineStatement:
		// Already made by executeBody if it's directly in a body; doing it
		// again is harmless. A define inside an if or a loop is made here.
		return flowNormal, in.define(s)

	case *ast.OutputStatement:
		in.outputValue = Null{}
		if s.Value != nil {
			value, err := in.eval(s.Value)
			if err != nil {
				return flowNormal, err
			}
			in.outputValue = value
		}
		return flowOutput, nil

	case *ast.IfStatement:
		isTrue, err := in.evalCondition("if", s.Condition)
		if err != nil {
			return flowNormal, err
		}
		if isTrue {
			return in.executeAll(s.Then.Statements)
		}
		switch otherwise := s.Else.(type) {
		case *ast.Block:
			return in.executeAll(otherwise.Statements)
		case *ast.IfStatement:
			return in.execute(otherwise)
		}
		return flowNormal, nil

	case *ast.RepeatTimes:
		return in.repeatTimes(s)
	case *ast.RepeatForever:
		return in.runRounds(s.Body, func(int64) (bool, *report.Error) { return true, nil })
	case *ast.RepeatWhile:
		return in.repeatWhile(s)
	case *ast.RepeatCount:
		return in.repeatCount(s)
	case *ast.RepeatEach:
		return in.repeatEach(s)
	case *ast.StopStatement:
		return flowStop, nil
	case *ast.SkipStatement:
		return flowSkip, nil

	case *ast.ExpressionStatement:
		if attempt, isAttempt := s.Expression.(*ast.AttemptExpression); isAttempt && (attempt.Handler != nil || attempt.Then != nil) {
			return in.executeAttemptHandle(attempt, nil)
		}
		value, err := in.eval(s.Expression)
		if err != nil {
			return flowNormal, err
		}
		// A name on its own line does nothing. Say so instead of silently
		// doing nothing. (The parser already rejects other values on their
		// own, like `count + 1`.)
		if name, isName := s.Expression.(*ast.Identifier); isName {
			if isFunction(value) {
				call := name.Name + "(...)"
				if len(parametersOf(value)) == 0 {
					call = name.Name + "()"
				}
				return flowNormal, errorAt(s, fmt.Sprintf("%s is a function, but nothing is calling it", name.Name),
					"to call it, write "+call)
			}
			return flowNormal, errorAt(s, fmt.Sprintf("'%s' on its own line doesn't do anything", name.Name),
				fmt.Sprintf("to show it, write cmd_print %s", name.Name))
		}
		return flowNormal, nil

	case *ast.AssignStatement:
		store := func(value Value) *report.Error { return in.assign(s.Target, value) }
		if attempt, isAttempt := s.Value.(*ast.AttemptExpression); isAttempt && (attempt.Handler != nil || attempt.Then != nil) {
			return in.executeAttemptHandle(attempt, store)
		}
		value, err := in.eval(s.Value)
		if err != nil {
			return flowNormal, err
		}
		return flowNormal, store(value)

	case *ast.FailStatement:
		return flowNormal, in.executeFail(s)

	case *ast.HelpStatement:
		in.executeHelp(s)
		return flowNormal, nil

	case *ast.UseStatement:
		return flowNormal, in.use(s) // already done by defineFirst; doing it again is harmless
	}
	panic(fmt.Sprintf("execute doesn't know the statement %T", statement))
}

// assign is `target = value`, for a name, a position or data.
func (in *Interpreter) assign(target ast.Expression, value Value) *report.Error {
	switch t := target.(type) {
	case *ast.IndexExpression:
		return in.assignIndex(t, value)
	case *ast.FieldExpression:
		return in.assignField(t, value)
	}
	return in.setVariable(target.(*ast.Identifier), value)
}

// setVariable stores a value in a variable, for `x = ...` and for loop
// variables. Some names can't be used: builtins, and `round` inside a loop.
func (in *Interpreter) setVariable(name *ast.Identifier, value Value) *report.Error {
	if _, isBuiltin := in.builtins[name.Name]; isBuiltin {
		return errorAt(name, fmt.Sprintf("'%s' is a builtin function, so it can't be used as a variable name", name.Name),
			"pick another name")
	}
	if name.Name == "round" && in.loopDepth > 0 {
		return errorAt(name, "inside a loop, round is set by the loop itself, so it can't be changed",
			"use another name for your own counter")
	}
	in.variables.Set(name.Name, value)
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s = %s\n", name.Name, ShowQuoted(value))
	}
	return nil
}

// traceText is how --trace shows a statement. Ifs and loops only show their
// first line: the statements inside are traced one by one as they run.
func traceText(statement ast.Statement) string {
	switch s := statement.(type) {
	case *ast.IfStatement:
		return "if " + s.Condition.String()
	case *ast.RepeatTimes:
		return withoutBody(s, s.Body)
	case *ast.RepeatForever:
		return withoutBody(s, s.Body)
	case *ast.RepeatWhile:
		return withoutBody(s, s.Body)
	case *ast.RepeatCount:
		return withoutBody(s, s.Body)
	case *ast.RepeatEach:
		return withoutBody(s, s.Body)
	case *ast.DefineStatement:
		return "define " + s.Name.Name
	case *ast.DataGroupStatement:
		return "data_group " + s.Name.Name
	case *ast.UseStatement:
		return s.String()
	}
	return statement.String()
}

func withoutBody(statement ast.Statement, body *ast.Block) string {
	return strings.TrimSuffix(statement.String(), " "+body.String())
}

// evalCondition works out the condition of an if (and later, of loops). It
// must be true or false: `if count { }` is a mistake (design.md §4).
func (in *Interpreter) evalCondition(keyword string, condition ast.Expression) (bool, *report.Error) {
	value, err := in.eval(condition)
	if err != nil {
		return false, err
	}
	boolean, isBoolean := value.(Boolean)
	if !isBoolean {
		hint := ""
		switch value.(type) {
		case Number:
			hint = fmt.Sprintf("compare it to get true or false, like: %s %s > 0", keyword, condition)
		case String:
			hint = fmt.Sprintf(`compare it to get true or false, like: %s %s == "yes"`, keyword, condition)
		case Null:
			hint = fmt.Sprintf("compare it to get true or false, like: %s %s != null", keyword, condition)
		}
		return false, errorAt(condition,
			fmt.Sprintf("%s needs true or false, but got %s", keyword, aType(value)), hint)
	}
	if in.Trace != nil {
		fmt.Fprintf(in.Trace, "[trace]   %s %s is %t\n", keyword, condition, boolean.Value)
	}
	return boolean.Value, nil
}

func (in *Interpreter) eval(expression ast.Expression) (Value, *report.Error) {
	switch e := expression.(type) {
	case *ast.NumberLiteral:
		return Number{IsDecimal: e.IsDecimal, Int: e.Int, Float: e.Float}, nil
	case *ast.StringLiteral:
		return String{Text: e.Value}, nil
	case *ast.BooleanLiteral:
		return Boolean{Value: e.Value}, nil
	case *ast.NullLiteral:
		return Null{}, nil
	case *ast.InterpolatedString:
		return in.evalInterpolatedString(e)
	case *ast.Identifier:
		return in.lookup(e)
	case *ast.PrefixExpression:
		return in.evalPrefix(e)
	case *ast.InfixExpression:
		return in.evalInfix(e)
	case *ast.CallExpression:
		return in.call(e)
	case *ast.ListLiteral:
		return in.evalList(e)
	case *ast.DictLiteral:
		return in.evalDict(e)
	case *ast.IndexExpression:
		return in.evalIndex(e)
	case *ast.MakeExpression:
		return in.evalMake(e)
	case *ast.EachExpression:
		return in.evalEach(e)
	case *ast.AttemptExpression:
		return in.evalAttempt(e)
	case *ast.FunctionLiteral:
		return in.evalFunctionLiteral(e)
	case *ast.FieldExpression:
		return in.evalField(e)
	}
	panic(fmt.Sprintf("eval doesn't know the expression %T", expression))
}

// evalInterpolatedString builds "a ${x} b": text as is, other values the way
// cmd_print would show them.
func (in *Interpreter) evalInterpolatedString(e *ast.InterpolatedString) (Value, *report.Error) {
	var b strings.Builder
	for i, text := range e.Texts {
		b.WriteString(text)
		if i < len(e.Values) {
			value, err := in.eval(e.Values[i])
			if err != nil {
				return nil, err
			}
			b.WriteString(Show(value))
		}
	}
	return String{Text: b.String()}, nil
}

func (in *Interpreter) lookup(name *ast.Identifier) (Value, *report.Error) {
	if value, found := in.variables.Get(name.Name); found {
		return value, nil
	}
	if b, found := in.builtins[name.Name]; found {
		return b, nil
	}

	names := in.variables.Names()
	for n := range in.builtins {
		names = append(names, n)
	}
	hint := "check the spelling"
	if s := closest(name.Name, names); s != "" {
		hint = fmt.Sprintf("did you mean '%s'?", s)
	}
	return nil, errorAt(name, fmt.Sprintf("'%s' isn't defined", name.Name), hint)
}

func errorAt(node ast.Node, message, hint string) *report.Error {
	where := node.NodeRange()
	return &report.Error{Message: message, Hint: hint, Start: where.Start, End: where.End}
}

// RunInteractive runs one input typed into the REPL. It's Run, but a whole
// line that works out a value (`1 + 2`, or just a name) shows the value. A
// call that gives nothing (like cmd_print) shows nothing.
func (in *Interpreter) RunInteractive(program *ast.Program) *report.Error {
	if err := in.defineFirst(program.Statements); err != nil {
		return err
	}
	for _, statement := range program.Statements {
		err := in.runInteractiveStatement(statement)
		if err != nil && err.Failure {
			return unhandled(err)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (in *Interpreter) runInteractiveStatement(statement ast.Statement) *report.Error {
	s, isExpression := statement.(*ast.ExpressionStatement)
	if !isExpression {
		_, err := in.execute(statement)
		return err
	}
	if attempt, isAttempt := s.Expression.(*ast.AttemptExpression); isAttempt && (attempt.Handler != nil || attempt.Then != nil) {
		_, err := in.execute(statement)
		return err
	}
	value, err := in.eval(s.Expression)
	if err != nil {
		return err
	}
	_, isCall := s.Expression.(*ast.CallExpression)
	if _, isNull := value.(Null); !isCall || !isNull {
		fmt.Fprintln(in.out, ShowQuoted(value))
	}
	return nil
}

// ShowVariables lists the script's variables and their values, for the
// REPL's :vars.
func (in *Interpreter) ShowVariables() string {
	names := in.variables.Names()
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		value, _ := in.variables.Get(name)
		fmt.Fprintf(&b, "%s = %s\n", name, ShowQuoted(value))
	}
	if b.Len() == 0 {
		return "(no variables yet)\n"
	}
	return b.String()
}
