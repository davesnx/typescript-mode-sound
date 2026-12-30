package s08

import (
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *soundlab.Context) {
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsForOfStatement(n) {
			return
		}
		loop := n.AsForInOrOfStatement()
		source := ast.SkipParentheses(loop.Expression)
		aliased := false
		if ast.IsIdentifier(source) {
			symbol := c.Checker.GetSymbolAtLocation(source)
			if symbol == nil || symbol.ValueDeclaration == nil ||
				!ast.IsVariableDeclaration(symbol.ValueDeclaration) || !ast.IsVarConst(symbol.ValueDeclaration) ||
				symbol.ValueDeclaration.Initializer() == nil {
				return
			}
			source = ast.SkipParentheses(symbol.ValueDeclaration.Initializer())
			aliased = true
		}
		if !sparseArray(c, source) || !ast.IsVariableDeclarationList(loop.Initializer) {
			return
		}
		declarations := loop.Initializer.AsVariableDeclarationList().Declarations.Nodes
		if len(declarations) != 1 || !ast.IsIdentifier(declarations[0].Name()) {
			return
		}
		element := c.Checker.GetSymbolAtLocation(declarations[0].Name())
		if element == nil {
			return
		}
		uncertain := aliased && usedBeforeLoop(c, loop.Expression, n)
		soundlab.Walk(loop.Statement, func(use *ast.Node) {
			if !ast.IsIdentifier(use) || c.Checker.GetSymbolAtLocation(use) != element ||
				use.Parent == nil || !ast.IsPropertyAccessExpression(use.Parent) ||
				use.Parent.AsPropertyAccessExpression().Expression != use ||
				use.Parent.AsPropertyAccessExpression().QuestionDotToken != nil ||
				guarded(c, use, element, loop.Statement) {
				return
			}
			if uncertain {
				c.Review(use, "sparse array may have been filled before iteration")
			} else {
				c.Bug(use, "for-of reads an absent array element as a defined value")
			}
		})
	})
}

func sparseArray(c *soundlab.Context, n *ast.Node) bool {
	if !ast.IsNewExpression(n) || !c.Checker.IsArrayType(c.Checker.GetTypeAtLocation(n)) {
		return false
	}
	call := n.AsNewExpression()
	if !ast.IsIdentifier(call.Expression) || call.Expression.Text() != "Array" ||
		call.TypeArguments == nil || len(call.TypeArguments.Nodes) != 1 ||
		call.Arguments == nil || len(call.Arguments.Nodes) != 1 {
		return false
	}
	constructor := c.Checker.GetSymbolAtLocation(call.Expression)
	if constructor == nil || constructor.ValueDeclaration == nil {
		return false
	}
	file := ast.GetSourceFileOfNode(constructor.ValueDeclaration)
	if file == nil || !strings.HasPrefix(file.FileName(), bundled.LibPath()+"/lib.") {
		return false
	}
	length := call.Arguments.Nodes[0]
	if length.Kind != ast.KindNumericLiteral {
		return false
	}
	count, err := strconv.ParseFloat(length.Text(), 64)
	return err == nil && count > 0
}

func usedBeforeLoop(c *soundlab.Context, source, loop *ast.Node) bool {
	symbol := c.Checker.GetSymbolAtLocation(source)
	used := false
	soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n == source || !ast.IsIdentifier(n) || n.Pos() >= loop.Pos() ||
			c.Checker.GetSymbolAtLocation(n) != symbol {
			return
		}
		if n.Parent != nil && ast.IsVariableDeclaration(n.Parent) && n.Parent.Name() == n {
			return
		}
		used = true
	})
	return used
}

func guarded(c *soundlab.Context, use *ast.Node, symbol *ast.Symbol, body *ast.Node) bool {
	for parent := use.Parent; parent != nil && parent != body.Parent; parent = parent.Parent {
		if !ast.IsIfStatement(parent) {
			continue
		}
		branch := parent.AsIfStatement()
		if use.Pos() < branch.ThenStatement.Pos() || use.End() > branch.ThenStatement.End() {
			continue
		}
		condition := ast.SkipParentheses(branch.Expression)
		if !ast.IsBinaryExpression(condition) {
			continue
		}
		binary := condition.AsBinaryExpression()
		if binary.OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken &&
			binary.OperatorToken.Kind != ast.KindExclamationEqualsToken {
			continue
		}
		if ast.IsIdentifier(binary.Left) && ast.IsIdentifier(binary.Right) && binary.Right.Text() == "undefined" &&
			c.Checker.GetSymbolAtLocation(binary.Left) == symbol ||
			ast.IsIdentifier(binary.Right) && ast.IsIdentifier(binary.Left) && binary.Left.Text() == "undefined" &&
				c.Checker.GetSymbolAtLocation(binary.Right) == symbol {
			return true
		}
	}
	return false
}
