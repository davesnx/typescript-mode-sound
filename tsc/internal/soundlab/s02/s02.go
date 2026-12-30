package s02

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(fn *ast.Node) {
		if !ast.IsFunctionLike(fn) || fn.Body() == nil || fn.Type() == nil || !ast.IsTypePredicateNode(fn.Type()) {
			return
		}
		predicate := fn.Type().AsTypePredicateNode()
		if predicate.AssertsModifier != nil || predicate.Type == nil || !ast.IsIdentifier(predicate.ParameterName) {
			return
		}
		var param *ast.Node
		for _, p := range fn.Parameters() {
			if p.Name() != nil && ast.IsIdentifier(p.Name()) && p.Name().Text() == predicate.ParameterName.Text() {
				param = p.Name()
				break
			}
		}
		if param == nil {
			c.Review(fn, "cannot resolve predicate parameter")
			return
		}
		body := fn.Body()
		if ast.IsBlock(body) {
			statements := body.AsBlock().Statements.Nodes
			if len(statements) != 1 || !ast.IsReturnStatement(statements[0]) {
				c.Review(fn, "predicate needs both return branches checked")
				return
			}
			body = statements[0].AsReturnStatement().Expression
		}
		if body == nil {
			c.Review(fn, "predicate has no boolean return")
			return
		}
		claimed := c.Checker.GetTypeFromTypeNode(predicate.Type)
		if claimed == nil {
			c.Review(fn, "cannot resolve predicate type")
			return
		}
		expr := ast.SkipParentheses(body)
		if tag, equal := typeofGuard(c, expr, param); tag != "" {
			if equal && matches(tag, claimed) {
				return
			}
			if !equal && matches(tag, claimed) {
				c.Bug(fn, "predicate true branch contradicts its typeof check")
				return
			}
		}
		if ast.IsBinaryExpression(expr) {
			b := expr.AsBinaryExpression()
			if b.OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
				tag, equal := typeofGuard(c, ast.SkipParentheses(b.Left), param)
				if equal && tag == "number" && matches(tag, claimed) && numericLimit(c, ast.SkipParentheses(b.Right), param) {
					c.Bug(fn, "predicate false branch can still contain a number")
					return
				}
			}
		}
		c.Review(fn, "predicate true and false branches need proof")
	})
}

func typeofGuard(c *soundlab.Context, expr, param *ast.Node) (string, bool) {
	if !ast.IsBinaryExpression(expr) {
		return "", false
	}
	b := expr.AsBinaryExpression()
	equal := b.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken
	if !equal && b.OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken {
		return "", false
	}
	left, right := ast.SkipParentheses(b.Left), ast.SkipParentheses(b.Right)
	if right.Kind == ast.KindTypeOfExpression {
		left, right = right, left
	}
	if left.Kind != ast.KindTypeOfExpression || right.Kind != ast.KindStringLiteral ||
		!sameParam(c, left.AsTypeOfExpression().Expression, param) {
		return "", false
	}
	return right.Text(), equal
}

func sameParam(c *soundlab.Context, n, param *ast.Node) bool {
	n = ast.SkipParentheses(n)
	symbol := c.Checker.GetSymbolAtLocation(param)
	return symbol != nil && ast.IsIdentifier(n) && c.Checker.GetSymbolAtLocation(n) == symbol
}

func matches(tag string, t *checker.Type) bool {
	switch tag {
	case "number":
		return t.Flags()&checker.TypeFlagsNumber != 0
	case "string":
		return t.Flags()&checker.TypeFlagsString != 0
	case "boolean":
		return t.Flags()&checker.TypeFlagsBoolean != 0
	case "undefined":
		return t.Flags()&checker.TypeFlagsUndefined != 0
	}
	return false
}

func numericLimit(c *soundlab.Context, expr, param *ast.Node) bool {
	if !ast.IsBinaryExpression(expr) {
		return false
	}
	b := expr.AsBinaryExpression()
	switch b.OperatorToken.Kind {
	case ast.KindLessThanToken, ast.KindLessThanEqualsToken, ast.KindGreaterThanToken, ast.KindGreaterThanEqualsToken:
		return sameParam(c, b.Left, param) && ast.SkipParentheses(b.Right).Kind == ast.KindNumericLiteral
	}
	return false
}
