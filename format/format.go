// Package format is `ezlang fmt`: it writes a program back in the one ezlang
// style (design.md §2). It prints the tree the parser built, so the layout
// of the original doesn't matter, except where it says something on purpose:
// blank lines, comments, and lists written over several lines.
package format

import (
	"fmt"
	"strings"

	"ezlang/ast"
	"ezlang/lexer"
	"ezlang/parser"
	"ezlang/report"
)

// Source formats a whole file. A file with syntax errors isn't formatted:
// the errors come back instead. The result is checked by parsing it again:
// it must give the same program with the same comments, or Source refuses
// (that would be a bug in the formatter, and it must never change what a
// program means).
func Source(source string) (string, []*report.Error, error) {
	program, problems := parser.Parse(source)
	if len(problems) > 0 {
		return "", problems, nil
	}
	p := &printer{comments: program.Comments}
	p.statements(program.Statements, 0)
	p.commentsBefore(-1, 0) // comments after the last statement
	formatted := alignComments(p.out.String())

	again, problems := parser.Parse(formatted)
	if len(problems) > 0 || again.String() != program.String() || len(again.Comments) != len(program.Comments) {
		return "", nil, fmt.Errorf("ezlang fmt couldn't format this safely, so the file is left as it was " +
			"(this is a bug in ezlang fmt, not in your code)")
	}
	return formatted, nil, nil
}

type printer struct {
	out      strings.Builder
	comments []lexer.Token // not printed yet, in the order they appear

	// For blank lines: the source line of the last thing printed, and
	// whether we're right after a { (no blank line there).
	lastLine     int
	atBlockStart bool

	flat bool // inside ${ }, where everything must stay on one line
}

func (p *printer) write(text string) { p.out.WriteString(text) }

func (p *printer) indent(depth int) { p.write(strings.Repeat("    ", depth)) }

// gap writes one blank line if the source had at least one before line.
func (p *printer) gap(line int) {
	if p.lastLine > 0 && line > p.lastLine+1 && !p.atBlockStart {
		p.write("\n")
	}
	p.atBlockStart = false
}

// commentsBefore prints the comments that come before a source line (-1:
// all that are left), each on its own line.
func (p *printer) commentsBefore(line, depth int) {
	for len(p.comments) > 0 && (line < 0 || p.comments[0].Start.Line < line) {
		comment := p.comments[0]
		p.comments = p.comments[1:]
		p.gap(comment.Start.Line)
		p.indent(depth)
		p.write(strings.TrimRight(comment.Literal, " \t") + "\n")
		p.lastLine = comment.Start.Line
	}
}

// trailingComment prints a comment that's on the same line, after end, and
// before next (where the next thing on that line starts; 0 if nothing does).
func (p *printer) trailingComment(end lexer.Position, next int) {
	if len(p.comments) == 0 {
		return
	}
	comment := p.comments[0]
	if comment.Start.Line == end.Line && comment.Start.Offset >= end.Offset && (next == 0 || comment.Start.Offset < next) {
		p.comments = p.comments[1:]
		p.write(commentMark + strings.TrimRight(comment.Literal, " \t"))
	}
}

// --- Statements ---

func (p *printer) statements(statements []ast.Statement, depth int) {
	for i, s := range statements {
		p.commentsBefore(s.NodeRange().Start.Line, depth)
		p.gap(s.NodeRange().Start.Line)
		p.indent(depth)
		p.statement(s, depth)
		next := 0 // a second statement on the same line: `a = 1; b = 2`
		if i+1 < len(statements) && statements[i+1].NodeRange().Start.Line == s.NodeRange().End.Line {
			next = statements[i+1].NodeRange().Start.Offset
		}
		p.trailingComment(s.NodeRange().End, next)
		p.write("\n")
		p.lastLine = s.NodeRange().End.Line
	}
}

func (p *printer) statement(statement ast.Statement, depth int) {
	switch s := statement.(type) {
	case *ast.ExpressionStatement:
		p.valueOfStatement(s.Expression, depth)
	case *ast.AssignStatement:
		p.expression(s.Target, depth, call)
		p.write(" = ")
		p.valueOfStatement(s.Value, depth)
	case *ast.IfStatement:
		p.ifStatement(s, depth)
	case *ast.RepeatTimes:
		p.write("repeat ")
		p.expression(s.Count, depth, lowest)
		p.write(" times ")
		p.block(s.Body, depth)
	case *ast.RepeatForever:
		p.write("repeat forever ")
		p.block(s.Body, depth)
	case *ast.RepeatWhile:
		if s.Until {
			p.write("repeat until ")
		} else {
			p.write("repeat while ")
		}
		p.expression(s.Condition, depth, lowest)
		p.write(" ")
		p.block(s.Body, depth)
	case *ast.RepeatCount:
		p.write("repeat for " + s.Variable.Name + " from ")
		p.expression(s.From, depth, lowest)
		if s.Down {
			p.write(" down")
		}
		p.write(" to ")
		p.expression(s.To, depth, lowest)
		if s.By != nil {
			p.write(" by ")
			p.expression(s.By, depth, lowest)
		}
		p.write(" ")
		p.block(s.Body, depth)
	case *ast.RepeatEach:
		p.write("repeat for each ")
		if s.Key != nil {
			p.write(s.Key.Name + ", ")
		}
		p.write(s.Item.Name + " in ")
		p.expression(s.Collection, depth, lowest)
		p.write(" ")
		p.block(s.Body, depth)
	case *ast.StopStatement:
		p.write("stop")
	case *ast.SkipStatement:
		p.write("skip")
	case *ast.OutputStatement:
		p.write("output")
		if s.Value != nil {
			p.write(" ")
			p.expression(s.Value, depth, lowest)
		}
	case *ast.FailStatement:
		p.write("fail ")
		p.expression(s.Message, depth, lowest)
	case *ast.HelpStatement:
		p.write(strings.TrimSpace("help " + s.Topic))
	case *ast.UseStatement:
		p.write(`use "` + escape(s.Path) + `"`)
	case *ast.DefineStatement:
		p.define(s, depth)
	case *ast.DataGroupStatement:
		p.dataGroup(s, depth)
	case *ast.Block:
		p.block(s, depth)
	default:
		panic(fmt.Sprintf("ezlang fmt doesn't know the statement %T", statement))
	}
}

// valueOfStatement prints a whole line's expression, or the value after =:
// the only places where `attempt ... handle problem { }` can be.
func (p *printer) valueOfStatement(e ast.Expression, depth int) {
	if attempt, isAttempt := e.(*ast.AttemptExpression); isAttempt && (attempt.Handler != nil || attempt.Then != nil) {
		p.write("attempt ")
		p.callExpression(attempt.Call, depth)
		if attempt.Then != nil {
			p.write(" then ")
			p.block(attempt.Then, depth)
		}
		if attempt.Handler != nil {
			p.write(" handle " + attempt.ProblemName.Name + " ")
			p.block(attempt.Handler, depth)
		}
		return
	}
	p.expression(e, depth, lowest)
}

func (p *printer) ifStatement(s *ast.IfStatement, depth int) {
	p.write("if ")
	p.expression(s.Condition, depth, lowest)
	p.write(" ")
	p.block(s.Then, depth)
	switch otherwise := s.Else.(type) {
	case *ast.IfStatement:
		p.write(" else ")
		p.ifStatement(otherwise, depth)
	case *ast.Block:
		p.write(" else ")
		p.block(otherwise, depth)
	}
}

// block prints `{ ... }`. It stays on one line if it was written on one line
// and has one simple statement: `if done { stop }`.
func (p *printer) block(b *ast.Block, depth int) {
	if len(b.Statements) == 0 && !p.commentInside(b) {
		p.write("{ }")
		p.lastLine = b.End.Line
		return
	}
	if one, ok := p.oneLine(b); ok {
		p.write("{ " + one + " }")
		p.lastLine = b.End.Line
		return
	}
	p.write("{\n")
	p.lastLine, p.atBlockStart = b.Start.Line, true
	p.statements(b.Statements, depth+1)
	p.commentsBefore(b.End.Line, depth+1) // comments before the }
	p.atBlockStart = false
	p.indent(depth)
	p.write("}")
	p.lastLine = b.End.Line
}

func (p *printer) commentInside(b *ast.Block) bool {
	return len(p.comments) > 0 && p.comments[0].Start.Offset < b.End.Offset
}

// oneLine gives a block's one simple statement as text, if the block can
// stay on one line.
func (p *printer) oneLine(b *ast.Block) (string, bool) {
	if len(b.Statements) != 1 || b.Start.Line != b.End.Line || p.commentInside(b) {
		return "", false
	}
	switch b.Statements[0].(type) {
	case *ast.ExpressionStatement, *ast.AssignStatement, *ast.StopStatement, *ast.SkipStatement,
		*ast.OutputStatement, *ast.FailStatement, *ast.HelpStatement:
	default:
		return "", false
	}
	inner := &printer{flat: true}
	inner.statement(b.Statements[0], 0)
	text := inner.out.String()
	return text, !strings.Contains(text, "\n")
}

func (p *printer) define(s *ast.DefineStatement, depth int) {
	if len(s.Aliases) > 0 {
		var names []string
		for _, alias := range s.Aliases {
			names = append(names, alias.Name)
		}
		p.write("@alias " + strings.Join(names, ", ") + "\n")
		p.indent(depth)
	}
	p.write("define " + s.Name.Name + "(")
	for i, param := range s.Parameters {
		if i > 0 {
			p.write(", ")
		}
		p.parameter(param, depth)
	}
	p.write(")")
	if s.CanFail {
		p.write(" can_fail")
	}
	if s.Arrow != nil {
		p.write(" -> ")
		p.expression(s.Arrow, depth, lowest)
		return
	}
	p.write(" ")
	p.block(s.Body, depth)
}

// parameter prints `name aka other_name = default` (a parameter, or a field
// of a data_group).
func (p *printer) parameter(param *ast.Parameter, depth int) {
	p.write(param.Name.Name)
	for _, alias := range param.Aliases {
		p.write(" aka " + alias.Name)
	}
	if param.Default != nil {
		p.write(" = ")
		p.expression(param.Default, depth, lowest)
	}
}

// dataGroup prints a data_group with one field per line.
func (p *printer) dataGroup(s *ast.DataGroupStatement, depth int) {
	p.write("data_group " + s.Name.Name + " {\n")
	p.lastLine, p.atBlockStart = s.Start.Line, true
	for i, field := range s.Fields {
		p.commentsBefore(field.Name.Start.Line, depth+1)
		p.gap(field.Name.Start.Line)
		p.indent(depth + 1)
		p.parameter(field, depth+1)
		end := parameterEnd(field)
		next := 0
		if i+1 < len(s.Fields) && s.Fields[i+1].Name.Start.Line == end.Line {
			next = s.Fields[i+1].Name.Start.Offset
		}
		p.trailingComment(end, next)
		p.write("\n")
		p.lastLine = end.Line
	}
	p.commentsBefore(s.End.Line, depth+1)
	p.atBlockStart = false
	p.indent(depth)
	p.write("}")
	p.lastLine = s.End.Line
}

func parameterEnd(param *ast.Parameter) lexer.Position {
	if param.Default != nil {
		return param.Default.NodeRange().End
	}
	if len(param.Aliases) > 0 {
		return param.Aliases[len(param.Aliases)-1].End
	}
	return param.Name.End
}

// --- Expressions ---

// How tightly things bind, like the parser's precedence (parser.go). An
// expression gets parens when it binds more loosely than where it goes.
const (
	lowest  = iota
	or      // or
	and     // and
	not     // not x
	compare // == != < > <= >=
	sum     // + -
	product // * / // %
	prefix  // -x
	power   // ^
	call    // f(x), x[0], x.y
	atom    // names, literals: never need parens
)

func precedenceOf(e ast.Expression) int {
	switch e := e.(type) {
	case *ast.InfixExpression:
		return operatorPrecedence(e.Operator)
	case *ast.PrefixExpression:
		if e.Operator == "not" {
			return not
		}
		return prefix
	case *ast.CallExpression:
		if !e.UsesParens {
			return lowest // a call without parens takes everything after it
		}
		return call
	case *ast.IndexExpression, *ast.FieldExpression:
		return call
	case *ast.EachExpression:
		if e.Item == nil {
			return prefix // the short form binds tightly: sum of xs + 1
		}
		return lowest // the where/into/by goes on to the end
	case *ast.AttemptExpression, *ast.FunctionLiteral:
		return lowest // they go on to the end
	case *ast.MakeExpression:
		if len(e.Fields) > 0 {
			return lowest
		}
		return atom
	}
	return atom
}

func operatorPrecedence(operator string) int {
	switch operator {
	case "or":
		return or
	case "and":
		return and
	case "==", "!=", "<", ">", "<=", ">=":
		return compare
	case "+", "-":
		return sum
	case "*", "/", "//", "%":
		return product
	case "^":
		return power
	}
	panic("ezlang fmt doesn't know the operator " + operator)
}

// expression prints e, in parens if it binds more loosely than need.
func (p *printer) expression(e ast.Expression, depth, need int) {
	if precedenceOf(e) < need {
		p.write("(")
		p.expressionInside(e, depth)
		p.write(")")
		return
	}
	p.expressionInside(e, depth)
}

func (p *printer) expressionInside(expression ast.Expression, depth int) {
	switch e := expression.(type) {
	case *ast.Identifier:
		p.write(e.Name)
	case *ast.NumberLiteral:
		p.write(e.Text)
	case *ast.StringLiteral:
		p.write(`"` + escape(e.Value) + `"`)
	case *ast.BooleanLiteral:
		p.write(fmt.Sprint(e.Value))
	case *ast.NullLiteral:
		p.write("null")
	case *ast.InterpolatedString:
		p.write(`"`)
		savedFlat := p.flat
		p.flat = true // a string can't go onto the next line, not even in ${ }
		for i, text := range e.Texts {
			p.write(escape(text))
			if i < len(e.Values) {
				p.write("${")
				p.expression(e.Values[i], depth, lowest)
				p.write("}")
			}
		}
		p.flat = savedFlat
		p.write(`"`)
	case *ast.PrefixExpression:
		p.write(e.Operator)
		if e.Operator == "not" {
			p.write(" ")
		} else if inner, isPrefix := e.Right.(*ast.PrefixExpression); isPrefix && inner.Operator == "-" {
			p.write(" ") // `- -x`, because `--x` would be a comment
		}
		need := prefix
		if e.Operator == "not" {
			need = not
		}
		p.expression(e.Right, depth, need)
	case *ast.InfixExpression:
		p.infix(e, depth)
	case *ast.CallExpression:
		p.callExpression(e, depth)
	case *ast.ListLiteral:
		p.items("[", "]", len(e.Items), e.Range, true, depth,
			func(i int) ast.Range { return e.Items[i].NodeRange() },
			func(i int) { p.expression(e.Items[i], depth+1, lowest) })
	case *ast.DictLiteral:
		p.items("{", "}", len(e.Keys), e.Range, true, depth,
			func(i int) ast.Range {
				return ast.Range{Start: e.Keys[i].NodeRange().Start, End: e.Values[i].NodeRange().End}
			},
			func(i int) {
				p.expression(e.Keys[i], depth+1, lowest)
				p.write(": ")
				p.expression(e.Values[i], depth+1, lowest)
			})
	case *ast.IndexExpression:
		p.expression(e.Left, depth, call)
		p.write("[")
		p.expression(e.Index, depth, lowest)
		p.write("]")
	case *ast.FieldExpression:
		p.expression(e.Left, depth, call)
		p.write("." + e.Field.Name)
	case *ast.MakeExpression:
		p.write("make ")
		p.expression(e.Group, depth, call)
		if len(e.Fields) > 0 {
			p.write(" with")
			p.namedValues(e.Fields, e.Range, depth)
		}
	case *ast.EachExpression:
		p.each(e, depth)
	case *ast.FunctionLiteral:
		p.write("(")
		for i, param := range e.Define.Parameters {
			if i > 0 {
				p.write(", ")
			}
			p.write(param.Name.Name)
		}
		p.write(") -> ")
		p.expression(e.Define.Arrow, depth, lowest)
	case *ast.AttemptExpression:
		p.write("attempt ")
		p.callExpression(e.Call, depth)
		if e.Then != nil { // only allowed on its own line, but print it as it is
			p.write(" then ")
			p.block(e.Then, depth)
		}
		if e.Else != nil {
			p.write(" else ")
			p.expression(e.Else, depth, lowest)
		}
		if e.Handler != nil { // only allowed on its own line, but print it as it is
			p.write(" handle " + e.ProblemName.Name + " ")
			p.block(e.Handler, depth)
		}
	default:
		panic(fmt.Sprintf("ezlang fmt doesn't know the expression %T", expression))
	}
}

func (p *printer) infix(e *ast.InfixExpression, depth int) {
	level := operatorPrecedence(e.Operator)
	// Most operators group from the left: a - b - c is (a - b) - c, so a
	// right side at the same level needs parens: a - (b - c). ^ groups from
	// the right, so there it's the left side. Comparisons can't be chained,
	// so a comparison inside one always gets parens.
	leftNeed, rightNeed := level, level+1
	switch {
	case e.Operator == "^":
		leftNeed, rightNeed = level+1, level
	case level == compare:
		leftNeed = level + 1
	}
	p.expression(e.Left, depth, leftNeed)
	p.write(" " + e.Operator + " ")
	p.expression(e.Right, depth, rightNeed)
}

func (p *printer) callExpression(e *ast.CallExpression, depth int) {
	p.expression(e.Function, depth, call)
	count := len(e.Arguments) + len(e.Named)
	// `f (a + b) * 2` would read back as f(a + b) * 2: a call without parens
	// whose first value starts with ( has to get parens.
	if e.UsesParens || (count > 0 && strings.HasPrefix(p.flatText(func(q *printer) { q.argument(e, 0, depth) }), "(")) {
		p.items("(", ")", count, e.Range, true, depth,
			func(i int) ast.Range { return argumentRange(e, i) },
			func(i int) { p.argument(e, i, depth+1) })
		return
	}

	if e.UsesWith {
		p.write(" with")
		p.namedValues(e.Named, e.Range, depth)
		return
	}
	// Without parens or with, everything goes on one line: the first value
	// can't start on the next line.
	for i := range count {
		if i == 0 {
			p.write(" ")
		} else {
			p.write(", ")
		}
		p.argument(e, i, depth)
	}
}

// argument prints the i-th value given to a call: the plain ones first, then
// the named ones.
func (p *printer) argument(e *ast.CallExpression, i, depth int) {
	if i < len(e.Arguments) {
		p.expression(e.Arguments[i], depth, lowest)
		return
	}
	named := e.Named[i-len(e.Arguments)]
	p.write(named.Name.Name + " = ")
	p.expression(named.Value, depth, lowest)
}

func argumentRange(e *ast.CallExpression, i int) ast.Range {
	if i < len(e.Arguments) {
		return e.Arguments[i].NodeRange()
	}
	named := e.Named[i-len(e.Arguments)]
	return ast.Range{Start: named.Name.Start, End: named.Value.NodeRange().End}
}

// flatText is what print would write, on one line, without writing it.
func (p *printer) flatText(print func(q *printer)) string {
	q := &printer{flat: true}
	print(q)
	return q.out.String()
}

// namedValues prints the `name = value, ...` after with (in a call without
// parens, or a make). Written over several lines, they go one per line.
func (p *printer) namedValues(values []*ast.NamedArgument, whole ast.Range, depth int) {
	if p.flat || whole.Start.Line == whole.End.Line {
		for i, value := range values {
			if i > 0 {
				p.write(",")
			}
			p.write(" " + value.Name.Name + " = ")
			p.namedValue(value.Value, depth)
		}
		return
	}
	for i, value := range values {
		if i > 0 {
			p.write(",")
		}
		p.write("\n")
		p.indent(depth + 1)
		p.write(value.Name.Name + " = ")
		p.namedValue(value.Value, depth+1)
	}
}

// items prints a list of things between open and close: on one line, or (if
// it was written over several lines) one item per line, with a comma after
// the last one if allowed. where gives each item's place in the source (for
// its comments), and item prints it.
func (p *printer) items(open, close string, count int, whole ast.Range, lastComma bool, depth int,
	where func(i int) ast.Range, item func(i int)) {
	p.write(open)
	if p.flat || whole.Start.Line == whole.End.Line || count == 0 {
		for i := range count {
			if i > 0 {
				p.write(", ")
			}
			item(i)
		}
		p.write(close)
		return
	}
	p.write("\n")
	p.lastLine, p.atBlockStart = whole.Start.Line, true
	for i := range count {
		place := where(i)
		p.commentsBefore(place.Start.Line, depth+1)
		p.atBlockStart = false
		p.indent(depth + 1)
		item(i)
		if i < count-1 || lastComma {
			p.write(",")
		}
		p.trailingComment(place.End, 0)
		p.write("\n")
		p.lastLine = place.End.Line
	}
	p.commentsBefore(whole.End.Line, depth+1)
	p.indent(depth)
	p.write(close)
}

func (p *printer) each(e *ast.EachExpression, depth int) {
	p.write(e.Kind)
	if e.Kind == "max" || e.Kind == "min" || e.Kind == "sum" {
		p.write(" of")
	}
	if e.Item == nil {
		p.write(" ")
		p.expression(e.Collection, depth, prefix) // the short form binds tightly
		return
	}
	p.write(" each " + e.Item.Name + " in ")
	p.expression(e.Collection, depth, or)
	p.write(" " + e.ClauseWord() + " ")
	p.expression(e.Clause, depth, lowest)
}

// escape writes text the way it goes between quotes in code.
func escape(text string) string {
	var b strings.Builder
	runes := []rune(text)
	for i, ch := range runes {
		switch {
		case ch == '\\':
			b.WriteString(`\\`)
		case ch == '"':
			b.WriteString(`\"`)
		case ch == '\n':
			b.WriteString(`\n`)
		case ch == '\t':
			b.WriteString(`\t`)
		case ch == '$' && i+1 < len(runes) && runes[i+1] == '{':
			b.WriteString(`\$`) // so it isn't read as the start of ${ }
		default:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// namedValue prints a value after `name =` in a with list. A `make ... with`
// there needs parens, or its values would run into this list's.
func (p *printer) namedValue(value ast.Expression, depth int) {
	if made, isMake := value.(*ast.MakeExpression); isMake && len(made.Fields) > 0 {
		p.expression(value, depth, or)
		return
	}
	p.expression(value, depth, lowest)
}

// commentMark goes where a comment at the end of a line starts, while
// printing. alignComments then lines those comments up.
const commentMark = "\x00"

// alignComments lines up the comments at the ends of lines that follow each
// other, one space after the longest code among them (like gofmt):
//
//	x = 1          -- one
//	total = x + 2  -- two
//
// A line without such a comment, or a blank line, starts a new group.
func alignComments(text string) string {
	lines := strings.Split(text, "\n")
	for start := 0; start < len(lines); {
		if !strings.Contains(lines[start], commentMark) {
			start++
			continue
		}
		end := start
		width := 0
		for end < len(lines) && strings.Contains(lines[end], commentMark) {
			code, _, _ := strings.Cut(lines[end], commentMark)
			width = max(width, len([]rune(code)))
			end++
		}
		for i := start; i < end; i++ {
			code, comment, _ := strings.Cut(lines[i], commentMark)
			lines[i] = code + strings.Repeat(" ", width-len([]rune(code))+1) + comment
		}
		start = end
	}
	return strings.Join(lines, "\n")
}
