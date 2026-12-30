package s23

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	proxies := map[*ast.Symbol]*ast.Node{}
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsVariableDeclaration(n) || !ast.IsIdentifier(n.Name()) || n.Initializer() == nil {
			return
		}
		if ast.IsVarConst(n) && proxy(c, ast.SkipParentheses(n.Initializer())) {
			proxies[c.Checker.GetSymbolAtLocation(n.Name())] = ast.SkipParentheses(n.Initializer())
		}
	})
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsCallExpression(n) {
			return
		}
		access := ast.SkipParentheses(n.AsCallExpression().Expression)
		if !ast.IsPropertyAccessExpression(access) {
			return
		}
		receiver := ast.SkipParentheses(access.AsPropertyAccessExpression().Expression)
		construction := receiver
		if ast.IsIdentifier(receiver) {
			construction = proxies[c.Checker.GetSymbolAtLocation(receiver)]
		}
		if !proxy(c, construction) {
			return
		}
		args := construction.AsNewExpression().Arguments.Nodes
		target := c.Checker.GetTypeAtLocation(args[0])
		if target == nil {
			return
		}
		field := c.Checker.GetPropertyOfType(target, access.AsPropertyAccessExpression().Name().Text())
		if field == nil {
			return
		}
		promised := c.Checker.GetTypeOfSymbolAtLocation(field, args[0])
		if promised == nil || len(c.Checker.GetSignaturesOfType(promised, checker.SignatureKindCall)) == 0 {
			return
		}
		handler := ast.SkipParentheses(args[1])
		if !ast.IsObjectLiteralExpression(handler) {
			c.Review(n, "proxy handler may change a callable target property")
			return
		}
		for _, property := range handler.AsObjectLiteralExpression().Properties.Nodes {
			if property.Name() == nil || ast.GetPropertyNameForPropertyNameNode(property.Name()) != "get" {
				continue
			}
			value := getReturn(property)
			if value == nil {
				c.Review(n, "proxy get trap return cannot be established")
				return
			}
			actual := c.Checker.GetTypeAtLocation(value)
			if actual == nil || actual.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
				c.Review(n, "proxy get trap may not preserve a callable property")
			} else if !c.Checker.IsTypeAssignableTo(actual, promised) {
				c.Bug(n, "proxy get trap returns a value incompatible with a callable target property")
			}
			return
		}
	})
}

func proxy(c *soundlab.Context, n *ast.Node) bool {
	if n == nil || !ast.IsNewExpression(n) {
		return false
	}
	call := n.AsNewExpression()
	if !ast.IsIdentifier(call.Expression) || call.Expression.Text() != "Proxy" ||
		call.Arguments == nil || len(call.Arguments.Nodes) != 2 {
		return false
	}
	symbol := c.Checker.GetSymbolAtLocation(call.Expression)
	return symbol != nil && symbol.ValueDeclaration != nil &&
		c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(symbol.ValueDeclaration).Path())
}

func getReturn(property *ast.Node) *ast.Node {
	var body *ast.Node
	switch property.Kind {
	case ast.KindMethodDeclaration:
		body = property.AsMethodDeclaration().Body
	case ast.KindPropertyAssignment:
		value := ast.SkipParentheses(property.Initializer())
		if value.Kind == ast.KindArrowFunction {
			body = value.AsArrowFunction().Body
		} else if value.Kind == ast.KindFunctionExpression {
			body = value.AsFunctionExpression().Body
		}
	}
	if body == nil {
		return nil
	}
	if body.Kind != ast.KindBlock {
		return body
	}
	statements := body.AsBlock().Statements.Nodes
	if len(statements) == 1 && statements[0].Kind == ast.KindReturnStatement {
		return statements[0].AsReturnStatement().Expression
	}
	return nil
}
