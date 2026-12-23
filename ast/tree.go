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
