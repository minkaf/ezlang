package ast

import (
	"fmt"
	"strings"
)

// Tree draws the tree as indented lines, for `ezlang --ast`:
//
//	Program
//	  Call cmd_print (line 1)
//	    String "hello"
func Tree(node Node) string {
	var b strings.Builder
	writeTree(&b, node, 0)
	return b.String()
}

func writeTree(b *strings.Builder, node Node, depth int) {
	indent := strings.Repeat("  ", depth)
	line := node.NodeRange().Start.Line

	switch n := node.(type) {
	case *Program:
		fmt.Fprintf(b, "%sProgram\n", indent)
		for _, s := range n.Statements {
			writeTree(b, s, depth+1)
		}
	case *ExpressionStatement:
		// Shown as just its expression: the extra level adds nothing to read.
		writeTree(b, n.Expression, depth)
	case *IfStatement:
		fmt.Fprintf(b, "%sIf, line %d\n", indent, line)
		writeTree(b, n.Condition, depth+1)
		fmt.Fprintf(b, "%s  Then\n", indent)
		writeTree(b, n.Then, depth+2)
		if n.Else != nil {
			fmt.Fprintf(b, "%s  Else\n", indent)
			writeTree(b, n.Else, depth+2)
		}
	case *RepeatTimes:
		fmt.Fprintf(b, "%sRepeat times, line %d\n", indent, line)
		writeTree(b, n.Count, depth+1)
		writeBody(b, n.Body, depth)
	case *RepeatForever:
		fmt.Fprintf(b, "%sRepeat forever, line %d\n", indent, line)
		writeBody(b, n.Body, depth)
	case *RepeatWhile:
		keyword := "while"
		if n.Until {
			keyword = "until"
		}
		fmt.Fprintf(b, "%sRepeat %s, line %d\n", indent, keyword, line)
		writeTree(b, n.Condition, depth+1)
		writeBody(b, n.Body, depth)
	case *RepeatCount:
		direction := "up"
		if n.Down {
			direction = "down"
		}
		fmt.Fprintf(b, "%sRepeat for %s, counting %s, line %d\n", indent, n.Variable.Name, direction, line)
		writeTree(b, n.From, depth+1)
		writeTree(b, n.To, depth+1)
		if n.By != nil {
			writeTree(b, n.By, depth+1)
		}
		writeBody(b, n.Body, depth)
	case *RepeatEach:
		names := n.Item.Name
		if n.Key != nil {
			names = n.Key.Name + ", " + n.Item.Name
		}
		fmt.Fprintf(b, "%sRepeat for each %s, line %d\n", indent, names, line)
		writeTree(b, n.Collection, depth+1)
		writeBody(b, n.Body, depth)
	case *DefineStatement:
		fmt.Fprintf(b, "%sDefine %s, line %d\n", indent, n.Name.Name, line)
		for _, alias := range n.Aliases {
			fmt.Fprintf(b, "%s  Alias %s\n", indent, alias.Name)
		}
		for _, p := range n.Parameters {
			names := p.Name.Name
			for _, alias := range p.Aliases {
				names += " aka " + alias.Name
			}
			fmt.Fprintf(b, "%s  Parameter %s\n", indent, names)
			if p.Default != nil {
				writeTree(b, p.Default, depth+2)
			}
		}
		if n.Arrow != nil {
			fmt.Fprintf(b, "%s  Gives\n", indent)
			writeTree(b, n.Arrow, depth+2)
		} else {
			writeBody(b, n.Body, depth)
		}
	case *OutputStatement:
		fmt.Fprintf(b, "%sOutput, line %d\n", indent, line)
		if n.Value != nil {
			writeTree(b, n.Value, depth+1)
		}
	case *UseStatement:
		fmt.Fprintf(b, "%sUse %s as %s, line %d\n", indent, n.Path, n.Name, line)
	case *HelpStatement:
		fmt.Fprintf(b, "%sHelp %s, line %d\n", indent, n.Topic, line)
	case *StopStatement:
		fmt.Fprintf(b, "%sStop, line %d\n", indent, line)
	case *SkipStatement:
		fmt.Fprintf(b, "%sSkip, line %d\n", indent, line)
	case *Block:
		for _, s := range n.Statements {
			writeTree(b, s, depth)
		}
	case *BooleanLiteral:
		fmt.Fprintf(b, "%sBoolean %t\n", indent, n.Value)
	case *NullLiteral:
		fmt.Fprintf(b, "%sNull\n", indent)
	case *AssignStatement:
		fmt.Fprintf(b, "%sSet %s, line %d\n", indent, n.Target, line)
		writeTree(b, n.Value, depth+1)
	case *DataGroupStatement:
		fmt.Fprintf(b, "%sData group %s, line %d\n", indent, n.Name.Name, line)
		for _, f := range n.Fields {
			fmt.Fprintf(b, "%s  Field %s\n", indent, f.Name.Name)
			if f.Default != nil {
				writeTree(b, f.Default, depth+2)
			}
		}
	case *MakeExpression:
		fmt.Fprintf(b, "%sMake %s\n", indent, n.Group)
		for _, f := range n.Fields {
			fmt.Fprintf(b, "%s  Named %s\n", indent, f.Name.Name)
			writeTree(b, f.Value, depth+2)
		}
	case *FieldExpression:
		fmt.Fprintf(b, "%sData %s of\n", indent, n.Field.Name)
		writeTree(b, n.Left, depth+1)
	case *EachExpression:
		if n.Item == nil {
			fmt.Fprintf(b, "%s%s\n", indent, n.Kind)
			writeTree(b, n.Collection, depth+1)
			break
		}
		fmt.Fprintf(b, "%s%s each %s in\n", indent, n.Kind, n.Item.Name)
		writeTree(b, n.Collection, depth+1)
		fmt.Fprintf(b, "%s  %s\n", indent, n.ClauseWord())
		writeTree(b, n.Clause, depth+2)
	case *FunctionLiteral:
		fmt.Fprintf(b, "%sFunction without a name\n", indent)
		for _, p := range n.Define.Parameters {
			fmt.Fprintf(b, "%s  Parameter %s\n", indent, p.Name.Name)
		}
		fmt.Fprintf(b, "%s  Gives\n", indent)
		writeTree(b, n.Define.Arrow, depth+2)
	case *FailStatement:
		fmt.Fprintf(b, "%sFail, line %d\n", indent, line)
		writeTree(b, n.Message, depth+1)
	case *AttemptExpression:
		fmt.Fprintf(b, "%sAttempt\n", indent)
		writeTree(b, n.Call, depth+1)
		if n.Then != nil {
			fmt.Fprintf(b, "%s  Then\n", indent)
			writeTree(b, n.Then, depth+2)
		}
		if n.Else != nil {
			fmt.Fprintf(b, "%s  Else\n", indent)
			writeTree(b, n.Else, depth+2)
		}
		if n.Handler != nil {
			fmt.Fprintf(b, "%s  Handle %s\n", indent, n.ProblemName.Name)
			writeTree(b, n.Handler, depth+2)
		}
	case *ListLiteral:
		fmt.Fprintf(b, "%sList\n", indent)
		for _, item := range n.Items {
			writeTree(b, item, depth+1)
		}
	case *DictLiteral:
		fmt.Fprintf(b, "%sDictionary\n", indent)
		for i := range n.Keys {
			fmt.Fprintf(b, "%s  Entry\n", indent)
			writeTree(b, n.Keys[i], depth+2)
			writeTree(b, n.Values[i], depth+2)
		}
	case *IndexExpression:
		fmt.Fprintf(b, "%sPosition in\n", indent)
		writeTree(b, n.Left, depth+1)
		writeTree(b, n.Index, depth+1)
	case *InfixExpression:
		fmt.Fprintf(b, "%sOperator %s\n", indent, n.Operator)
		writeTree(b, n.Left, depth+1)
		writeTree(b, n.Right, depth+1)
	case *PrefixExpression:
		fmt.Fprintf(b, "%sOperator %s (in front)\n", indent, n.Operator)
		writeTree(b, n.Right, depth+1)
	case *InterpolatedString:
		fmt.Fprintf(b, "%sString with ${ }\n", indent)
		inner := strings.Repeat("  ", depth+1)
		for i, text := range n.Texts {
			if text != "" {
				fmt.Fprintf(b, "%sText %q\n", inner, text)
			}
			if i < len(n.Values) {
				writeTree(b, n.Values[i], depth+1)
			}
		}
	case *CallExpression:
		style := "with parens"
		if !n.UsesParens {
			style = "without parens"
		}
		fmt.Fprintf(b, "%sCall %s, line %d\n", indent, style, line)
		writeTree(b, n.Function, depth+1)
		for _, a := range n.Arguments {
			writeTree(b, a, depth+1)
		}
		for _, named := range n.Named {
			fmt.Fprintf(b, "%s  Named %s\n", indent, named.Name.Name)
			writeTree(b, named.Value, depth+2)
		}
	case *Identifier:
		fmt.Fprintf(b, "%sName %s\n", indent, n.Name)
	case *NumberLiteral:
		kind := "whole"
		if n.IsDecimal {
			kind = "decimal"
		}
		fmt.Fprintf(b, "%sNumber %s (%s)\n", indent, n.Text, kind)
	case *StringLiteral:
		fmt.Fprintf(b, "%sString %s\n", indent, n.String())
	default:
		fmt.Fprintf(b, "%s%T (Tree doesn't know how to draw this yet)\n", indent, node)
	}
}

// writeBody draws a loop's block under a "Body" heading.
func writeBody(b *strings.Builder, body *Block, depth int) {
	fmt.Fprintf(b, "%s  Body\n", strings.Repeat("  ", depth))
	writeTree(b, body, depth+2)
}
