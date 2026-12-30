package s19

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(class *ast.Node) {
		if class.Kind != ast.KindClassDeclaration || class.Name() == nil {
			return
		}
		symbol := c.Checker.GetSymbolAtLocation(class.Name())
		if symbol == nil {
			return
		}
		seen := map[string]bool{}
		for _, declaration := range symbol.Declarations {
			if declaration.Kind != ast.KindInterfaceDeclaration {
				continue
			}
			for _, member := range declaration.Members() {
				if (member.Kind != ast.KindPropertySignature && member.Kind != ast.KindMethodSignature) ||
					member.Name() == nil || ast.HasQuestionToken(member) {
					continue
				}
				name := ast.GetPropertyNameForPropertyNameNode(member.Name())
				if name == ast.InternalSymbolNameMissing || seen[name] {
					continue
				}
				seen[name] = true
				if implementation(c, class, name, map[*ast.Node]bool{}) {
					continue
				}
				if constructorWrites(class, name) {
					c.Review(member, "constructor write may establish merged member, but paths need checking")
				} else {
					c.Bug(member, "merged interface member has no class implementation")
				}
			}
		}
	})
}

func implementation(c *soundlab.Context, class *ast.Node, name string, visited map[*ast.Node]bool) bool {
	if visited[class] {
		return false
	}
	visited[class] = true
	for _, member := range class.Members() {
		if member.Name() == nil || ast.GetPropertyNameForPropertyNameNode(member.Name()) != name || ast.IsStatic(member) {
			continue
		}
		switch member.Kind {
		case ast.KindPropertyDeclaration:
			if member.AsPropertyDeclaration().Initializer != nil {
				return true
			}
		case ast.KindMethodDeclaration, ast.KindGetAccessor:
			if member.Body() != nil {
				return true
			}
		}
	}
	heritage := ast.GetClassExtendsHeritageElement(class)
	if heritage == nil {
		return false
	}
	base := c.Checker.GetSymbolAtLocation(heritage.Expression())
	if base == nil {
		return false
	}
	for _, declaration := range base.Declarations {
		if declaration.Kind == ast.KindClassDeclaration && implementation(c, declaration, name, visited) {
			return true
		}
	}
	return false
}

func constructorWrites(class *ast.Node, name string) bool {
	for _, member := range class.Members() {
		if member.Kind != ast.KindConstructor || member.Body() == nil {
			continue
		}
		found := false
		soundlab.Walk(member.Body(), func(n *ast.Node) {
			if n.Kind != ast.KindBinaryExpression || n.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
				return
			}
			left := n.AsBinaryExpression().Left
			if left.Kind == ast.KindPropertyAccessExpression && left.AsPropertyAccessExpression().Expression.Kind == ast.KindThisKeyword &&
				left.AsPropertyAccessExpression().Name().Text() == name {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}
