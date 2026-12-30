package s07

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *lab.Context) {
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsVariableDeclaration(n) || n.Type() == nil || n.Initializer() == nil ||
			!ast.IsIdentifier(n.Initializer()) {
			return
		}
		target := signature(c, n.Name().AsNode())
		source := signature(c, n.Initializer())
		if target == nil || source == nil || len(target.Parameters()) <= len(source.Parameters()) ||
			source.HasRestParameter() {
			return
		}
		implementation := origin(c, n.Initializer(), map[*ast.Symbol]bool{})
		if implementation == nil {
			c.Review(n, "lengthened function alias has no visible implementation arity")
			return
		}
		actual := c.Checker.GetSignatureFromDeclaration(implementation)
		if actual == nil {
			c.Review(n, "cannot determine hidden implementation parameters")
			return
		}
		for i := len(source.Parameters()); i < len(target.Parameters()); i++ {
			if i >= len(actual.Parameters()) {
				if !actual.HasRestParameter() {
					break
				}
				c.Review(n, "rest parameter hidden by function alias needs argument checking")
				return
			}
			from := c.Checker.GetTypeAtPosition(target, i)
			to := c.Checker.GetTypeAtPosition(actual, i)
			if from == nil || to == nil {
				c.Review(n, "cannot compare newly admitted argument with hidden parameter")
				return
			}
			if !c.Checker.IsTypeAssignableTo(from, to) {
				c.Bug(n, "lengthened alias admits an argument incompatible with a hidden implementation parameter")
				return
			}
		}
	})
}

func signature(c *lab.Context, n *ast.Node) *checker.Signature {
	t := c.Checker.GetTypeAtLocation(n)
	if t == nil {
		return nil
	}
	sigs := c.Checker.GetSignaturesOfType(t, checker.SignatureKindCall)
	if len(sigs) != 1 {
		return nil
	}
	return sigs[0]
}

func origin(c *lab.Context, n *ast.Node, seen map[*ast.Symbol]bool) *ast.Node {
	if n == nil {
		return nil
	}
	if ast.IsArrowFunction(n) || ast.IsFunctionExpression(n) || ast.IsFunctionDeclaration(n) {
		return n
	}
	if !ast.IsIdentifier(n) {
		return nil
	}
	s := c.Checker.GetSymbolAtLocation(n)
	if s == nil || seen[s] || s.ValueDeclaration == nil {
		return nil
	}
	seen[s] = true
	if ast.IsFunctionDeclaration(s.ValueDeclaration) {
		return nil
	}
	if !ast.IsVariableDeclaration(s.ValueDeclaration) || !ast.IsVarConst(s.ValueDeclaration) {
		return nil
	}
	return origin(c, s.ValueDeclaration.Initializer(), seen)
}
