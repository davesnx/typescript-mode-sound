package s14

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsFunctionLike(n) && n.Body() != nil && n.Type() != nil && n.Type().Kind == ast.KindIndexedAccessType {
			indexed := n.Type().AsIndexedAccessTypeNode()
			key := c.Checker.GetTypeFromTypeNode(indexed.IndexType)
			if key == nil || key.Flags()&checker.TypeFlagsTypeParameter == 0 {
				return
			}
			constraint := c.Checker.GetBaseConstraintOfType(key)
			if constraint == nil || constraint.Flags()&checker.TypeFlagsString == 0 {
				return
			}
			object := c.Checker.GetTypeFromTypeNode(indexed.ObjectType)
			var visit ast.Visitor
			visit = func(node *ast.Node) bool {
				if node != n.Body() && ast.IsFunctionLike(node) {
					return false
				}
				if ast.IsReturnStatement(node) && node.AsReturnStatement().Expression != nil {
					value := node.AsReturnStatement().Expression
					if value.Kind == ast.KindElementAccessExpression {
						access := value.AsElementAccessExpression()
						receiver := c.Checker.GetTypeAtLocation(access.Expression)
						if c.Checker.GetTypeAtLocation(access.ArgumentExpression) == key && receiver != nil &&
							c.Checker.IsTypeAssignableTo(receiver, object) && c.Checker.IsTypeAssignableTo(object, receiver) {
							return false
						}
					}
					check(c, node, value, object, "generic indexed return")
				}
				return node.ForEachChild(visit)
			}
			visit(n.Body())
		}
		if n.Kind != ast.KindBinaryExpression {
			return
		}
		b := n.AsBinaryExpression()
		if b.OperatorToken.Kind != ast.KindEqualsToken || b.Left.Kind != ast.KindElementAccessExpression {
			return
		}
		access := b.Left.AsElementAccessExpression()
		key := c.Checker.GetTypeAtLocation(access.ArgumentExpression)
		if key == nil || key.Flags()&checker.TypeFlagsString == 0 {
			return
		}
		check(c, n, b.Right, c.Checker.GetTypeAtLocation(access.Expression), "widened-key write")
	})
}

func check(c *soundlab.Context, site, value *ast.Node, object *checker.Type, operation string) {
	if object == nil {
		return
	}
	actual := c.Checker.GetTypeAtLocation(value)
	if actual == nil {
		c.Review(site, operation+" needs a value type")
		return
	}
	for _, property := range c.Checker.GetPropertiesOfType(object) {
		propertyType := c.Checker.GetTypeOfSymbolAtLocation(property, site)
		if propertyType == nil || c.Checker.IsTypeAssignableTo(actual, propertyType) {
			continue
		}
		expression := ast.SkipParentheses(value)
		if expression.Kind == ast.KindStringLiteral || expression.Kind == ast.KindNumericLiteral ||
			expression.Kind == ast.KindTrueKeyword || expression.Kind == ast.KindFalseKeyword {
			c.Bug(site, operation+" can violate named property "+property.Name)
		} else {
			c.Review(site, operation+" may violate named property "+property.Name)
		}
		return
	}
}
