package s01

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		switch n.Kind {
		case ast.KindAsExpression, ast.KindTypeAssertionExpression:
			if ast.IsConstAssertion(n) {
				return
			}
			source := c.Checker.GetTypeAtLocation(n.Expression())
			target := c.Checker.GetTypeFromTypeNode(n.Type())
			if source == nil || target == nil {
				c.Review(n, "cannot prove asserted type from the source expression")
				return
			}
			if target.Flags()&(checker.TypeFlagsUnknown|checker.TypeFlagsNever) != 0 {
				return
			}
			if target.Flags()&checker.TypeFlagsAny != 0 {
				c.Review(n, "assertion to any loses the checked type")
				return
			}
			if source.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
				if disjointBridge(c, n.Expression(), target) {
					c.Bug(n, "assertion bridges disjoint primitive types through unknown")
				} else {
					c.Review(n, "assertion turns an unchecked value into a known type")
				}
				return
			}
			if !c.Checker.IsTypeAssignableTo(source, target) {
				c.Review(n, "assertion narrows a value without a runtime check")
			}
		case ast.KindNonNullExpression:
			source := c.Checker.GetTypeAtLocation(n.Expression())
			if source == nil || source.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
				c.Review(n, "non-null assertion has no proved non-null source")
			} else if source.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0 {
				c.Bug(n, "non-null assertion is applied to a nullish value")
			} else if nullable(source) {
				c.Review(n, "non-null assertion discards a possible null or undefined")
			}
		}
	})
}

func disjointBridge(c *soundlab.Context, expression *ast.Node, target *checker.Type) bool {
	for ast.IsParenthesizedExpression(expression) {
		expression = expression.Expression()
	}
	if !ast.IsAsExpression(expression) && expression.Kind != ast.KindTypeAssertionExpression {
		return false
	}
	bridge := c.Checker.GetTypeFromTypeNode(expression.Type())
	if bridge == nil || bridge.Flags()&checker.TypeFlagsUnknown == 0 {
		return false
	}
	original := c.Checker.GetTypeAtLocation(expression.Expression())
	a, b := primitive(original), primitive(target)
	return a != 0 && b != 0 && a != b
}

func primitive(t *checker.Type) int {
	if t == nil {
		return 0
	}
	switch {
	case t.Flags()&checker.TypeFlagsStringLike != 0:
		return 1
	case t.Flags()&checker.TypeFlagsNumberLike != 0:
		return 2
	case t.Flags()&checker.TypeFlagsBooleanLike != 0:
		return 3
	case t.Flags()&checker.TypeFlagsBigIntLike != 0:
		return 4
	}
	return 0
}

func nullable(t *checker.Type) bool {
	if t.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0 {
		return true
	}
	return t.IsUnion() && slices.ContainsFunc(t.Types(), nullable)
}
