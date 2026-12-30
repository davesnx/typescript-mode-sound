package s15

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		switch {
		case ast.IsReturnStatement(n):
			expr := n.AsReturnStatement().Expression
			for fn := n.Parent; fn != nil; fn = fn.Parent {
				if ast.IsFunctionLike(fn) {
					if expr != nil && fn.Type() != nil {
						target := c.Checker.GetTypeFromTypeNode(fn.Type())
						check(c, n, expr, target)
						if ast.IsMethodDeclaration(fn) && ast.GetPropertyNameForPropertyNameNode(fn.Name()) == "copy" &&
							ast.IsPropertyAccessExpression(expr) &&
							expr.Expression().Kind == ast.KindThisKeyword &&
							target != nil && c.Checker.IsArrayType(target) && writable(c, target) {
							c.Review(n, "copy method returns its backing array; fresh-return contract is unverified")
						}
					}
					break
				}
			}
		case ast.IsVariableDeclaration(n):
			if n.Type() != nil && n.Initializer() != nil {
				check(c, n, n.Initializer(), c.Checker.GetTypeAtLocation(n.Name()))
			}
		}
	})
}

func check(c *soundlab.Context, site, expression *ast.Node, target *checker.Type) {
	if target == nil || !c.Checker.IsArrayType(target) {
		return
	}
	for ast.IsParenthesizedExpression(expression) {
		expression = expression.Expression()
	}
	original := expression
	shallow := false
	if ast.IsArrayLiteralExpression(expression) {
		elements := expression.AsArrayLiteralExpression().Elements.Nodes
		if len(elements) != 1 || !ast.IsSpreadElement(elements[0]) {
			return
		}
		expression = elements[0].Expression()
		shallow = true
	} else if ast.IsCallExpression(expression) {
		call := expression.AsCallExpression()
		if !ast.IsPropertyAccessExpression(call.Expression) ||
			call.Expression.Name().Text() != "slice" || len(call.Arguments.Nodes) != 0 {
			return
		}
		expression = call.Expression.Expression()
		shallow = true
	} else if !ast.IsIdentifier(expression) && !ast.IsPropertyAccessExpression(expression) {
		return
	}
	source := c.Checker.GetTypeAtLocation(expression)
	if source == nil || !c.Checker.IsArrayType(source) ||
		!c.Checker.IsTypeAssignableTo(c.Checker.GetTypeAtLocation(original), target) {
		return
	}
	from := c.Checker.GetElementTypeOfArrayType(source)
	to := c.Checker.GetElementTypeOfArrayType(target)
	if from == nil || to == nil || !c.Checker.IsTypeAssignableTo(from, to) ||
		c.Checker.IsTypeAssignableTo(to, from) {
		return
	}
	if shallow {
		if !c.Checker.IsArrayType(from) || !c.Checker.IsArrayType(to) ||
			!writable(c, to) || !writable(c, from) {
			return
		}
		c.Bug(site, "shallow array copy widens a shared writable inner array")
		return
	}
	if writable(c, target) && writable(c, source) {
		c.Bug(site, "array widening returns a shared writable array")
	}
}

func writable(c *soundlab.Context, t *checker.Type) bool {
	info := c.Checker.GetIndexInfoOfType(t, c.Checker.GetNumberType())
	return info != nil && !info.IsReadonly()
}
