package s13

import (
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
		if len(call.Arguments.Nodes) < 2 {
			return
		}
		callee := ast.SkipParentheses(call.Expression)
		if !ast.IsPropertyAccessExpression(callee) {
			return
		}
		access := callee.AsPropertyAccessExpression()
		if access.Name().Text() != "assign" || !ast.IsIdentifier(access.Expression) || access.Expression.Text() != "Object" {
			return
		}
		global := c.Checker.GetSymbolAtLocation(access.Expression)
		if global == nil || global.ValueDeclaration == nil ||
			!ast.GetSourceFileOfNode(global.ValueDeclaration).IsDeclarationFile {
			return
		}
		target := call.Arguments.Nodes[0]
		t := c.Checker.GetTypeAtLocation(target)
		if t == nil || !t.IsUnion() || !discriminated(c, t) {
			return
		}
		for _, source := range call.Arguments.Nodes[1:] {
			source = ast.SkipParentheses(source)
			if !ast.IsObjectLiteralExpression(source) {
				c.Review(n, "Object.assign source may partially overwrite a discriminated variant")
				return
			}
			for _, property := range source.AsObjectLiteralExpression().Properties.Nodes {
				if !ast.IsPropertyAssignment(property) ||
					(property.Name().Kind != ast.KindIdentifier && property.Name().Kind != ast.KindStringLiteral) {
					c.Review(n, "Object.assign has a computed or unknown write to a discriminated variant")
					return
				}
				name := property.Name().Text()
				value := c.Checker.GetTypeAtLocation(property.AsPropertyAssignment().Initializer)
				if value == nil {
					c.Review(n, "Object.assign write type is unknown")
					return
				}
				safe, unsafe := false, false
				for _, variant := range t.Types() {
					field := c.Checker.GetPropertyOfType(variant, name)
					if field == nil {
						continue
					}
					allowed := c.Checker.GetTypeOfSymbolAtLocation(field, target)
					if allowed == nil {
						c.Review(n, "Object.assign variant field type is unknown")
						return
					}
					if c.Checker.IsTypeAssignableTo(value, allowed) {
						safe = true
					} else {
						unsafe = true
					}
				}
				if unsafe && safe {
					c.Bug(n, "Object.assign partially writes a value incompatible with a discriminated variant")
					return
				}
				if unsafe {
					c.Review(n, "Object.assign writes outside a discriminated variant's field type")
					return
				}
			}
		}
	})
}

func discriminated(c *soundlab.Context, union *checker.Type) bool {
	variants := union.Types()
	if len(variants) < 2 {
		return false
	}
	for _, field := range c.Checker.GetPropertiesOfType(variants[0]) {
		var tags []*checker.Type
		for _, variant := range variants {
			member := c.Checker.GetPropertyOfType(variant, field.Name)
			if member == nil {
				break
			}
			tag := c.Checker.GetTypeOfSymbolAtLocation(member, c.File.AsNode())
			if tag == nil || tag.Flags()&checker.TypeFlagsStringLiteral == 0 {
				break
			}
			duplicate := false
			for _, previous := range tags {
				duplicate = duplicate || c.Checker.IsTypeAssignableTo(tag, previous)
			}
			if duplicate {
				break
			}
			tags = append(tags, tag)
		}
		if len(tags) == len(variants) {
			return true
		}
	}
	return false
}
