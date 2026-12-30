package s22

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	refinements := map[*checker.Type]string{}
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsFunctionLike(n) || n.Type() == nil || !ast.IsTypePredicateNode(n.Type()) || n.Body() == nil {
			return
		}
		predicate := n.Type().AsTypePredicateNode()
		if predicate.AssertsModifier != nil || predicate.Type == nil || !ast.IsIdentifier(predicate.ParameterName) {
			return
		}
		body := n.Body()
		if ast.IsBlock(body) {
			stmts := body.AsBlock().Statements.Nodes
			if len(stmts) != 1 || !ast.IsReturnStatement(stmts[0]) {
				return
			}
			body = stmts[0].AsReturnStatement().Expression
		}
		if body == nil {
			return
		}
		body = ast.SkipParentheses(body)
		if !ast.IsCallExpression(body) {
			return
		}
		call := body.AsCallExpression()
		if len(call.Arguments.Nodes) != 1 || !ast.IsIdentifier(call.Arguments.Nodes[0]) {
			return
		}
		var parameter *ast.Symbol
		for _, p := range n.Parameters() {
			if p.Name() != nil && ast.IsIdentifier(p.Name()) && p.Name().Text() == predicate.ParameterName.Text() {
				parameter = c.Checker.GetSymbolAtLocation(p.Name())
				break
			}
		}
		if parameter == nil || c.Checker.GetSymbolAtLocation(call.Arguments.Nodes[0]) != parameter {
			return
		}
		kind := validator(c, body)
		if kind == "" {
			return
		}
		t := c.Checker.GetTypeFromTypeNode(predicate.Type)
		input := c.Checker.GetTypeAtLocation(call.Arguments.Nodes[0])
		if t != nil && input != nil && t.Flags()&checker.TypeFlagsAnyOrUnknown == 0 &&
			input.Flags()&checker.TypeFlagsAnyOrUnknown == 0 &&
			c.Checker.IsTypeAssignableTo(t, input) && !c.Checker.IsTypeAssignableTo(input, t) {
			refinements[t] = kind
		}
	})
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n.Kind != ast.KindAsExpression && n.Kind != ast.KindTypeAssertionExpression {
			return
		}
		kind := refinements[c.Checker.GetTypeFromTypeNode(n.Type())]
		if kind == "" {
			return
		}
		expr := ast.SkipParentheses(n.Expression())
		if expr == nil || !ast.IsBinaryExpression(expr) {
			return
		}
		switch expr.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindPlusToken, ast.KindMinusToken, ast.KindAsteriskToken,
			ast.KindSlashToken, ast.KindPercentToken, ast.KindAsteriskAsteriskToken:
			c.Bug(n, kind+" arithmetic is asserted without checking its result")
		}
	})
}

func validator(c *soundlab.Context, n *ast.Node) string {
	call := n.AsCallExpression()
	if !ast.IsPropertyAccessExpression(call.Expression) {
		return ""
	}
	access := call.Expression.AsPropertyAccessExpression()
	if !ast.IsIdentifier(access.Expression) || access.Expression.Text() != "Number" {
		return ""
	}
	receiver := c.Checker.GetSymbolAtLocation(access.Expression)
	if receiver == nil || receiver.ValueDeclaration == nil {
		return ""
	}
	file := ast.GetSourceFileOfNode(receiver.ValueDeclaration)
	if file == nil || !c.Program.IsSourceFileDefaultLibrary(file.Path()) {
		return ""
	}
	sig := c.Checker.GetResolvedSignature(n)
	if sig == nil || sig.Declaration() == nil {
		return ""
	}
	declarationFile := ast.GetSourceFileOfNode(sig.Declaration())
	if declarationFile == nil || !c.Program.IsSourceFileDefaultLibrary(declarationFile.Path()) {
		return ""
	}
	switch access.Name().Text() {
	case "isFinite", "isSafeInteger":
		if c.Checker.GetSymbolAtLocation(access.Name()) != nil {
			return access.Name().Text()
		}
	}
	return ""
}
