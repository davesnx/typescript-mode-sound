package s21

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *lab.Context) {
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		var target, source *ast.Node
		switch {
		case ast.IsVariableDeclaration(n) && n.Initializer() != nil:
			target, source = n.Name(), n.Initializer()
		case ast.IsReturnStatement(n) && n.Expression() != nil:
			for p := n.Parent; p != nil; p = p.Parent {
				if ast.IsFunctionLike(p) {
					if p.Type() != nil {
						target, source = p.Type(), n.Expression()
					}
					break
				}
			}
		case ast.IsBinaryExpression(n) && n.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken:
			target, source = n.AsBinaryExpression().Left, n.AsBinaryExpression().Right
		}
		if target == nil {
			return
		}
		dest := c.Checker.GetTypeAtLocation(target)
		enum := enumSymbol(dest)
		if enum == nil {
			return
		}
		values := map[any]bool{}
		for _, decl := range enum.Declarations {
			if !ast.IsEnumDeclaration(decl) {
				continue
			}
			for _, member := range decl.Members() {
				value := c.Checker.GetConstantValue(member)
				if value == nil {
					c.Review(source, "closed enum has an unresolved computed member")
					return
				}
				values[value] = true
			}
		}
		if len(values) == 0 {
			return
		}
		from := c.Checker.GetTypeAtLocation(source)
		if from == nil {
			c.Review(source, "cannot prove enum membership")
			return
		}
		if c.Checker.IsTypeAssignableTo(from, dest) && members(from, values, allowsUndefined(dest)) && !ast.IsAsExpression(source) {
			return
		}
		if from.Flags()&checker.TypeFlagsNumber != 0 && !ast.IsAsExpression(source) {
			c.Bug(source, "arbitrary number is not a validated enum member")
		} else {
			c.Review(source, "enum membership is not proved by the source type")
		}
	})
}

func enumSymbol(t *checker.Type) *ast.Symbol {
	if t == nil {
		return nil
	}
	if t.IsUnion() && t.Flags()&checker.TypeFlagsEnumLiteral == 0 {
		var found *ast.Symbol
		for _, part := range t.Types() {
			if part.Flags()&checker.TypeFlagsUndefined != 0 {
				continue
			}
			s := enumSymbol(part)
			if s == nil || found != nil && found != s {
				return nil
			}
			found = s
		}
		return found
	}
	if t.Flags()&(checker.TypeFlagsEnumLiteral|checker.TypeFlagsEnum) == 0 {
		return nil
	}
	s := t.Symbol()
	if s != nil && s.Flags&ast.SymbolFlagsEnumMember != 0 {
		s = s.Parent
	}
	if s == nil || s.Flags&ast.SymbolFlagsEnum == 0 {
		return nil
	}
	return s
}

func allowsUndefined(t *checker.Type) bool {
	if t.IsUnion() {
		for _, part := range t.Types() {
			if part.Flags()&checker.TypeFlagsUndefined != 0 {
				return true
			}
		}
	}
	return false
}

func members(t *checker.Type, values map[any]bool, undefined bool) bool {
	if t.IsUnion() {
		for _, part := range t.Types() {
			if !members(part, values, undefined) {
				return false
			}
		}
		return true
	}
	if t.Flags()&checker.TypeFlagsUndefined != 0 {
		return undefined
	}
	return t.Flags()&(checker.TypeFlagsNumberLiteral|checker.TypeFlagsStringLiteral) != 0 &&
		values[t.AsLiteralType().Value()]
}
