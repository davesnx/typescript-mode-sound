package s05

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		switch n.Kind {
		case ast.KindVariableDeclaration:
			v := n.AsVariableDeclaration()
			if v.Initializer != nil && v.Type != nil {
				check(c, n, v.Initializer, c.Checker.GetTypeAtLocation(v.Name()))
			}
		case ast.KindBinaryExpression:
			b := n.AsBinaryExpression()
			if b.OperatorToken.Kind == ast.KindEqualsToken {
				check(c, n, b.Right, c.Checker.GetTypeAtLocation(b.Left))
			}
		}
	})
}

func check(c *soundlab.Context, site, expression *ast.Node, target *checker.Type) {
	if target == nil || expression == nil {
		return
	}
	for expression.Kind == ast.KindParenthesizedExpression {
		expression = expression.AsParenthesizedExpression().Expression
	}
	if expression.Kind == ast.KindObjectLiteralExpression {
		return
	}
	source := c.Checker.GetTypeAtLocation(expression)
	if source == nil {
		return
	}
	for _, property := range c.Checker.GetPropertiesOfType(target) {
		if c.Checker.IsReadonlySymbol(property) {
			continue
		}
		original := c.Checker.GetPropertyOfType(source, property.Name)
		if original == nil || !c.Checker.IsReadonlySymbol(original) {
			continue
		}
		from := c.Checker.GetTypeOfSymbolAtLocation(original, expression)
		to := c.Checker.GetTypeOfSymbolAtLocation(property, site)
		if from == nil || to == nil || !c.Checker.IsTypeAssignableTo(from, to) || !c.Checker.IsTypeAssignableTo(to, from) {
			c.Review(site, "readonly property becomes writable; property types need further comparison")
		} else {
			c.Bug(site, "readonly or getter-only property becomes writable through a shared reference")
		}
		return
	}
}
