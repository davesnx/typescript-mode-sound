package s03

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		switch n.Kind {
		case ast.KindVariableDeclaration:
			decl := n.AsVariableDeclaration()
			if decl.Type != nil && decl.Initializer != nil && ast.IsIdentifier(decl.Initializer) {
				check(c, n, c.Checker.GetTypeAtLocation(decl.Initializer), c.Checker.GetTypeAtLocation(decl.Name()))
			}
		case ast.KindBinaryExpression:
			binary := n.AsBinaryExpression()
			if binary.OperatorToken.Kind == ast.KindEqualsToken &&
				ast.IsIdentifier(binary.Left) && ast.IsIdentifier(binary.Right) {
				check(c, n, c.Checker.GetTypeAtLocation(binary.Right), c.Checker.GetTypeAtLocation(binary.Left))
			}
		}
	})
}

func check(c *soundlab.Context, site *ast.Node, source, target *checker.Type) {
	if source == nil || target == nil || !c.Checker.IsTypeAssignableTo(source, target) {
		return
	}
	key := c.Checker.GetStringType()
	from := c.Checker.GetIndexInfoOfType(source, key)
	to := c.Checker.GetIndexInfoOfType(target, key)
	if from == nil || to == nil || to.IsReadonly() || from.IsReadonly() {
		return
	}
	if from.ValueType() == nil || to.ValueType() == nil ||
		!c.Checker.IsTypeAssignableTo(from.ValueType(), to.ValueType()) {
		return
	}
	if !c.Checker.IsTypeAssignableTo(to.ValueType(), from.ValueType()) {
		c.Bug(site, "writable string index permits writes incompatible with the shared source")
	}
}
