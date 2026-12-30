package s09

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsObjectLiteralExpression(n) {
			return
		}
		prior := map[string]*checker.Type{}
		for _, part := range n.AsObjectLiteralExpression().Properties.Nodes {
			if ast.IsSpreadAssignment(part) {
				expr := ast.SkipParentheses(part.AsSpreadAssignment().Expression)
				visible := c.Checker.GetTypeAtLocation(expr)
				if visible == nil {
					continue
				}
				origin, opaque := originType(c, expr)
				for name, expected := range prior {
					if c.Checker.GetPropertyOfType(visible, name) != nil {
						continue
					}
					if origin != nil {
						hidden := c.Checker.GetPropertyOfType(origin, name)
						if hidden != nil {
							actual := c.Checker.GetTypeOfSymbolAtLocation(hidden, expr)
							if actual != nil && expected != nil && !c.Checker.IsTypeAssignableTo(actual, expected) {
								c.Bug(part, "spread copies hidden property "+name+" over an incompatible value")
							}
						}
					} else if opaque {
						c.Review(part, "spread may copy an undeclared property "+name+" over an earlier value")
					}
				}
				for _, property := range c.Checker.GetPropertiesOfType(visible) {
					prior[property.Name] = c.Checker.GetTypeOfSymbolAtLocation(property, expr)
				}
				continue
			}
			if part.Name() == nil || part.Name().Kind != ast.KindIdentifier {
				continue
			}
			name := part.Name().Text()
			if ast.IsPropertyAssignment(part) {
				value := c.Checker.GetTypeAtLocation(part.AsPropertyAssignment().Initializer)
				if value != nil {
					prior[name] = c.Checker.GetBaseTypeOfLiteralType(value)
				}
			} else if ast.IsShorthandPropertyAssignment(part) {
				prior[name] = c.Checker.GetTypeAtLocation(part.Name())
			}
		}
	})
}

func originType(c *soundlab.Context, expr *ast.Node) (*checker.Type, bool) {
	if ast.IsObjectLiteralExpression(expr) {
		return nil, false
	}
	if !ast.IsIdentifier(expr) {
		return nil, true
	}
	symbol := c.Checker.GetSymbolAtLocation(expr)
	if symbol == nil || len(symbol.Declarations) != 1 {
		return nil, true
	}
	decl := symbol.Declarations[0]
	if decl.Kind == ast.KindParameter {
		return nil, true
	}
	if !ast.IsVariableDeclaration(decl) {
		return nil, true
	}
	v := decl.AsVariableDeclaration()
	if v.Type == nil || v.Initializer == nil {
		return nil, false
	}
	if ast.IsIdentifier(v.Initializer) {
		source := c.Checker.GetSymbolAtLocation(v.Initializer)
		if source != nil && len(source.Declarations) == 1 && ast.IsVariableDeclaration(source.Declarations[0]) {
			initial := source.Declarations[0].AsVariableDeclaration()
			if initial.Type == nil && initial.Initializer != nil && ast.IsObjectLiteralExpression(initial.Initializer) {
				return c.Checker.GetTypeAtLocation(initial.Initializer), true
			}
		}
	}
	return c.Checker.GetTypeAtLocation(v.Initializer), true
}
