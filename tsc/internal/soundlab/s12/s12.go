package s12

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n.Kind != ast.KindTypeAliasDeclaration {
			return
		}
		alias := n.AsTypeAliasDeclaration()
		if alias.TypeParameters == nil {
			return
		}
		for _, a := range alias.TypeParameters.Nodes {
			aSymbol := c.Checker.GetSymbolAtLocation(a.Name())
			if aSymbol == nil {
				continue
			}
			for _, b := range alias.TypeParameters.Nodes {
				constraint := b.AsTypeParameterDeclaration().Constraint
				if b == a || constraint == nil || constraint.Kind != ast.KindTypeReference ||
					c.Checker.GetSymbolAtLocation(constraint.AsTypeReferenceNode().TypeName) != aSymbol {
					continue
				}
				bSymbol := c.Checker.GetSymbolAtLocation(b.Name())
				if bSymbol == nil {
					continue
				}
				soundlab.Walk(alias.Type, func(node *ast.Node) {
					if node.Kind != ast.KindConditionalType {
						return
					}
					conditional := node.AsConditionalTypeNode()
					if conditional.CheckType.Kind != ast.KindTypeReference ||
						c.Checker.GetSymbolAtLocation(conditional.CheckType.AsTypeReferenceNode().TypeName) != aSymbol {
						return
					}
					if usesBoth(c, conditional.TrueType, aSymbol, bSymbol) {
						c.Review(node, "distributive branch uses a dependent parameter constrained only against the original type")
					}
				})
			}
		}
	})
}

func usesBoth(c *soundlab.Context, root *ast.Node, a, b *ast.Symbol) bool {
	var references func(*ast.Node) uint8
	references = func(n *ast.Node) uint8 {
		if n.Kind == ast.KindConditionalType {
			condition := n.AsConditionalTypeNode()
			var trueRefs uint8
			if condition.CheckType.Kind == ast.KindTypeReference && condition.ExtendsType.Kind == ast.KindTypeReference &&
				c.Checker.GetSymbolAtLocation(condition.CheckType.AsTypeReferenceNode().TypeName) == b &&
				c.Checker.GetSymbolAtLocation(condition.ExtendsType.AsTypeReferenceNode().TypeName) == a {
				trueRefs = 0
			} else {
				trueRefs = references(condition.TrueType)
			}
			if trueRefs == 3 || references(condition.FalseType) == 3 {
				return 3
			}
			return 0
		}
		var bits uint8
		if n.Kind == ast.KindTypeReference {
			switch c.Checker.GetSymbolAtLocation(n.AsTypeReferenceNode().TypeName) {
			case a:
				bits = 1
			case b:
				bits = 2
			}
		}
		n.ForEachChild(func(child *ast.Node) bool {
			bits |= references(child)
			return false
		})
		return bits
	}
	return references(root) == 3
}
