package s10

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsCallExpression(n) {
			return
		}
		call := n.AsCallExpression()
		callee := ast.SkipParentheses(call.Expression)
		if !ast.IsPropertyAccessExpression(callee) || len(call.Arguments.Nodes) < 2 {
			return
		}
		access := callee.AsPropertyAccessExpression()
		if !objectAssign(c, access) {
			return
		}
		target := c.Checker.GetTypeAtLocation(call.Arguments.Nodes[0])
		if target == nil || target.Flags()&checker.TypeFlagsTypeParameter == 0 {
			return
		}
		constraint := c.Checker.GetBaseConstraintOfType(target)
		if constraint == nil {
			return
		}
		for _, source := range call.Arguments.Nodes[1:] {
			if !ast.IsObjectLiteralExpression(source) {
				continue
			}
			for _, property := range source.Properties() {
				if !ast.IsPropertyAssignment(property) || property.Name() == nil ||
					property.Name().Kind != ast.KindIdentifier {
					continue
				}
				name := property.Name().Text()
				existing := c.Checker.GetPropertyOfType(constraint, name)
				if existing == nil {
					continue
				}
				promised := c.Checker.GetTypeOfSymbolAtLocation(existing, call.Arguments.Nodes[0])
				actual := c.Checker.GetTypeAtLocation(property.Initializer())
				if promised != nil && actual != nil && !c.Checker.IsTypeAssignableTo(actual, promised) {
					c.Bug(n, "Object.assign overwrites a generic target property with an incompatible value")
					return
				}
			}
		}
	})
}

func objectAssign(c *soundlab.Context, access *ast.PropertyAccessExpression) bool {
	if access.Name().Text() != "assign" || !ast.IsIdentifier(access.Expression) {
		return false
	}
	object := c.Checker.GetSymbolAtLocation(access.Expression)
	if object == nil || object.Name != "Object" {
		return false
	}
	for _, declaration := range object.Declarations {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !strings.HasSuffix(file.FileName(), "/lib.es5.d.ts") ||
			!ast.IsVariableDeclaration(declaration) {
			continue
		}
		if declaration.Type() != nil && ast.IsTypeReferenceNode(declaration.Type()) &&
			declaration.Type().AsTypeReferenceNode().TypeName.Text() == "ObjectConstructor" {
			return true
		}
	}
	return false
}
