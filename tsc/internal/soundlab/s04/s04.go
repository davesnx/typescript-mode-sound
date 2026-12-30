package s04

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	aliases := map[*ast.Symbol]*ast.Node{}
	classes := []*ast.Node{}
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsClassLike(n) {
			classes = append(classes, n)
		}
		if n.Kind != ast.KindVariableDeclaration || n.Name().Kind != ast.KindIdentifier {
			return
		}
		decl := n.AsVariableDeclaration()
		if decl.Initializer == nil || decl.Initializer.Kind != ast.KindPropertyAccessExpression ||
			n.Parent == nil || n.Parent.Flags&ast.NodeFlagsConst == 0 {
			return
		}
		aliases[c.Checker.GetSymbolAtLocation(n.Name())] = decl.Initializer
	})
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n.Kind != ast.KindCallExpression {
			return
		}
		callee := ast.SkipParentheses(n.AsCallExpression().Expression)
		if callee.Kind != ast.KindIdentifier {
			return
		}
		access := aliases[c.Checker.GetSymbolAtLocation(callee)]
		if access == nil {
			return
		}
		method := c.Checker.GetSymbolAtLocation(access.AsPropertyAccessExpression().Name())
		if method == nil {
			c.Review(n, "detached call has an unresolved method")
			return
		}
		seenBody, seenMethod := false, false
		for _, declaration := range method.Declarations {
			if ast.IsMethodSignatureDeclaration(declaration) {
				seenMethod = true
				continue
			}
			if !ast.IsMethodDeclaration(declaration) {
				continue
			}
			seenMethod = true
			if declaration.Body() == nil {
				continue
			}
			seenBody = true
			if needsReceiver(declaration) {
				c.Bug(n, "detached method reads this; bind its receiver before calling")
				return
			}
			if overriddenWithReceiver(c, declaration, classes) {
				c.Bug(n, "detached method can dispatch to an override that reads this")
				return
			}
		}
		if seenMethod && !seenBody {
			c.Review(n, "detached method has no checked implementation body")
		}
	})
}

func needsReceiver(method *ast.Node) bool {
	if method.Body() == nil {
		return false
	}
	if param := ast.GetThisParameter(method); param != nil && param.Type() != nil && param.Type().Kind == ast.KindVoidKeyword {
		return false
	}
	found := false
	var visit ast.Visitor
	visit = func(n *ast.Node) bool {
		if n != method.Body() && ast.IsFunctionLike(n) && n.Kind != ast.KindArrowFunction {
			return false
		}
		if n.Kind == ast.KindThisKeyword {
			found = true
			return false
		}
		return n.ForEachChild(visit)
	}
	visit(method.Body())
	return found
}

func overriddenWithReceiver(c *soundlab.Context, method *ast.Node, classes []*ast.Node) bool {
	base := method.Parent
	if base == nil || !ast.IsClassLike(base) || base.Name() == nil {
		return false
	}
	baseSymbol := c.Checker.GetSymbolAtLocation(base.Name())
	name := ast.GetPropertyNameForPropertyNameNode(method.Name())
	if baseSymbol == nil || name == ast.InternalSymbolNameMissing {
		return false
	}
	for _, class := range classes {
		if class == base {
			continue
		}
		if !extends(c, class, baseSymbol, classes) {
			continue
		}
		for _, member := range class.Members() {
			if ast.IsMethodDeclaration(member) && ast.IsStatic(member) == ast.IsStatic(method) && member.Name() != nil &&
				ast.GetPropertyNameForPropertyNameNode(member.Name()) == name && needsReceiver(member) {
				return true
			}
		}
	}
	return false
}

func extends(c *soundlab.Context, class *ast.Node, base *ast.Symbol, classes []*ast.Node) bool {
	for range classes {
		heritage := ast.GetClassExtendsHeritageElement(class)
		if heritage == nil {
			return false
		}
		parent := c.Checker.GetSymbolAtLocation(heritage.Expression())
		if parent == base {
			return true
		}
		next := (*ast.Node)(nil)
		for _, candidate := range classes {
			if candidate.Name() != nil && c.Checker.GetSymbolAtLocation(candidate.Name()) == parent {
				next = candidate
				break
			}
		}
		if next == nil {
			return false
		}
		class = next
	}
	return false
}
