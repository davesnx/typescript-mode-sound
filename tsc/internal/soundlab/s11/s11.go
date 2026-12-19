package s11

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

func Analyze(c *lab.Context) {
	lab.Walk(c.File.AsNode(), func(fn *ast.Node) {
		if !(ast.IsFunctionDeclaration(fn) || fn.Kind == ast.KindMethodDeclaration) || fn.Body() == nil || fn.Symbol() == nil || fn.BodyData().AsteriskToken != nil {
			return
		}
		var overloads []*checker.Signature
		for _, declaration := range fn.Symbol().Declarations {
			if declaration == fn || declaration.Kind != fn.Kind || declaration.Body() != nil {
				continue
			}
			overloads = append(overloads, c.Checker.GetSignatureFromDeclaration(declaration))
		}
		if len(overloads) == 0 {
			return
		}
		for _, overload := range overloads {
			if overload == nil {
				c.Review(fn, "cannot determine overload signature")
				continue
			}
			checkStatement(c, fn, fn.Body(), overload, path{possible: true, certain: true})
		}
	})
	checkWidenedAssignments(c)
}

type path struct {
	possible bool
	certain  bool
}

func checkStatement(c *lab.Context, fn, n *ast.Node, overload *checker.Signature, state path) path {
	if n == nil || !state.possible {
		return state
	}
	switch n.Kind {
	case ast.KindBlock:
		for _, statement := range n.AsBlock().Statements.Nodes {
			state = checkStatement(c, fn, statement, overload, state)
		}
		return state
	case ast.KindIfStatement:
		b := n.AsIfStatement()
		whenTrue, whenFalse := guard(c, fn, overload, b.Expression)
		yes := checkStatement(c, fn, b.ThenStatement, overload, restrict(state, whenTrue))
		no := checkStatement(c, fn, b.ElseStatement, overload, restrict(state, whenFalse))
		return path{yes.possible || no.possible, yes.certain || no.certain}
	case ast.KindSwitchStatement:
		after := path{possible: state.possible}
		for _, clause := range n.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes {
			stmts := clause.Statements()
			if len(stmts) == 0 {
				continue
			}
			outcome := 0
			if data := stmts[0].FlowNodeData(); data != nil {
				outcome = switchOutcome(c, fn, n, overload, data.FlowNode)
			}
			branch := restrict(state, outcome)
			for _, stmt := range stmts {
				if ast.IsBreakStatement(stmt) && stmt.Label() == nil {
					break
				}
				branch = checkStatement(c, fn, stmt, overload, branch)
			}
			if outcome > 0 && clause.AsCaseOrDefaultClause().FallthroughFlowNode == nil {
				after = branch
			}
		}
		return after
	case ast.KindReturnStatement:
		expr := n.AsReturnStatement().Expression
		if expr != nil {
			checkExpression(c, fn, n, expr, overload, state)
		}
		return path{}
	default:
		var visit ast.Visitor
		visit = func(child *ast.Node) bool {
			if child != n && ast.IsFunctionLike(child) {
				return false
			}
			if ast.IsReturnStatement(child) {
				checkExpression(c, fn, child, child.AsReturnStatement().Expression, overload, path{state.possible, false})
				return false
			}
			return child.ForEachChild(visit)
		}
		visit(n)
		return path{state.possible, false}
	}
}

func switchOutcome(c *lab.Context, fn, stmt *ast.Node, overload *checker.Signature, flow *ast.FlowNode) int {
	if flow == nil || flow.Flags&ast.FlowFlagsSwitchClause == 0 {
		return 0
	}
	data := flow.Node.AsFlowSwitchClauseData()
	if data.SwitchStatement != stmt {
		return 0
	}
	expr := ast.SkipParentheses(stmt.Expression())
	if ast.IsTypeOfExpression(expr) {
		expr = ast.SkipParentheses(expr.Expression())
	}
	index := parameterIndex(c, fn, expr)
	if index < 0 || index >= len(overload.Parameters()) || writesParameter(c, fn, index) {
		return 0
	}
	t := c.Checker.GetTypeAtPosition(overload, index)
	if t == nil || t.IsTypeParameter() || t.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNever) != 0 {
		return 0
	}
	for _, clause := range stmt.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes {
		if v := clause.AsCaseOrDefaultClause().Expression; v != nil && !ast.IsStringLiteral(v) && !ast.IsNumericLiteral(v) {
			return 0
		}
	}
	narrowed := c.Checker.NarrowTypeBySwitchClause(t, data)
	if narrowed.Flags()&checker.TypeFlagsNever != 0 {
		return -1
	}
	if c.Checker.IsTypeAssignableTo(t, narrowed) {
		return 1
	}
	return 0
}

func restrict(state path, outcome int) path {
	if outcome < 0 {
		return path{}
	}
	return path{state.possible, state.certain && outcome > 0}
}

func guard(c *lab.Context, fn *ast.Node, overload *checker.Signature, expr *ast.Node) (int, int) {
	if !ast.IsBinaryExpression(expr) {
		return 0, 0
	}
	b := expr.AsBinaryExpression()
	if b.OperatorToken.Kind != ast.KindEqualsEqualsEqualsToken && b.OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken {
		return 0, 0
	}
	left, right := b.Left, b.Right
	if ast.IsStringLiteral(left) || ast.IsNumericLiteral(left) {
		left, right = right, left
	}
	if ast.IsTypeOfExpression(left) && ast.IsStringLiteral(right) && ast.IsIdentifier(left.Expression()) {
		index := parameterIndex(c, fn, left.Expression())
		if index < 0 || index >= len(overload.Parameters()) || writesParameter(c, fn, index) {
			return 0, 0
		}
		t := c.Checker.GetTypeAtPosition(overload, index)
		if t == nil || t.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNever) != 0 || t.IsTypeParameter() {
			return 0, 0
		}
		var primitive *checker.Type
		switch right.Text() {
		case "string":
			primitive = c.Checker.GetStringType()
		case "number":
			primitive = c.Checker.GetNumberType()
		case "boolean":
			primitive = c.Checker.GetBooleanType()
		default:
			return 0, 0
		}
		if c.Checker.IsTypeAssignableTo(t, primitive) {
			if b.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken {
				return 1, -1
			}
			return -1, 1
		}
		base := c.Checker.GetStringType()
		if c.Checker.IsTypeAssignableTo(t, base) || c.Checker.IsTypeAssignableTo(t, c.Checker.GetNumberType()) || c.Checker.IsTypeAssignableTo(t, c.Checker.GetBooleanType()) {
			if b.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken {
				return -1, 1
			}
			return 1, -1
		}
	}
	if ast.IsIdentifier(left) && (ast.IsStringLiteral(right) || ast.IsNumericLiteral(right)) {
		index := parameterIndex(c, fn, left)
		if index < 0 || index >= len(overload.Parameters()) || writesParameter(c, fn, index) {
			return 0, 0
		}
		t := c.Checker.GetTypeAtPosition(overload, index)
		literal := c.Checker.GetTypeAtLocation(right)
		if t == nil || literal == nil || t.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNever) != 0 || t.IsTypeParameter() {
			return 0, 0
		}
		equal := b.OperatorToken.Kind == ast.KindEqualsEqualsEqualsToken
		if c.Checker.IsTypeAssignableTo(t, literal) {
			if equal {
				return 1, -1
			}
			return -1, 1
		}
		if c.Checker.IsTypeAssignableTo(literal, t) {
			if equal {
				return 1, 0
			}
			return 0, 1
		}
	}
	return 0, 0
}

func parameterIndex(c *lab.Context, fn, expr *ast.Node) int {
	if !ast.IsIdentifier(expr) {
		return -1
	}
	for index, param := range fn.Parameters() {
		if param.Name() != nil && c.Checker.GetSymbolAtLocation(expr) == c.Checker.GetSymbolAtLocation(param.Name()) {
			return index
		}
	}
	return -1
}

func checkExpression(c *lab.Context, fn, statement, expr *ast.Node, overload *checker.Signature, state path) {
	if expr == nil || !state.possible || excludesArity(c, fn, statement, overload) {
		return
	}
	if expr.Kind == ast.KindConditionalExpression {
		b := expr.AsConditionalExpression()
		yes, no := guard(c, fn, overload, b.Condition)
		checkExpression(c, fn, statement, b.WhenTrue, overload, restrict(state, yes))
		checkExpression(c, fn, statement, b.WhenFalse, overload, restrict(state, no))
		return
	}
	promised := c.Checker.GetReturnTypeOfSignature(overload)
	source := c.Checker.GetTypeAtLocation(expr)
	index := parameterIndex(c, fn, expr)
	if index >= 0 && index < len(overload.Parameters()) && !writesParameter(c, fn, index) {
		source = c.Checker.GetTypeAtPosition(overload, index)
	}
	if promised != nil && source != nil && ast.HasSyntacticModifier(fn, ast.ModifierFlagsAsync) {
		promised = c.Checker.GetAwaitedType(promised)
		source = c.Checker.GetAwaitedType(source)
	}
	if promised == nil || source == nil {
		c.Review(statement, "cannot determine overload return type")
		return
	}
	source = c.Checker.CheckOverloadConstructor(expr, source, promised)
	if c.Checker.IsTypeAssignableToAt(source, promised, expr) {
		return
	}
	if state.certain && (ast.IsStringLiteral(expr) || ast.IsNumericLiteral(expr) || expr.Kind == ast.KindTrueKeyword || expr.Kind == ast.KindFalseKeyword || expr.Kind == ast.KindNullKeyword) {
		c.Bug(statement, "constant return violates an overload's return promise")
		return
	}
	c.Review(statement, "return needs per-overload flow checking")
}

func writesParameter(c *lab.Context, fn *ast.Node, index int) bool {
	symbol := c.Checker.GetSymbolAtLocation(fn.Parameters()[index].Name())
	written := false
	var visit ast.Visitor
	visit = func(n *ast.Node) bool {
		if n != fn.Body() && ast.IsFunctionLike(n) {
			return false
		}
		if ast.IsBinaryExpression(n) && ast.IsAssignmentOperator(n.AsBinaryExpression().OperatorToken.Kind) &&
			c.Checker.GetSymbolAtLocation(n.AsBinaryExpression().Left) == symbol {
			written = true
		}
		return !written && n.ForEachChild(visit)
	}
	visit(fn.Body())
	return written
}

func checkWidenedAssignments(c *lab.Context) {
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		var left, right *ast.Node
		switch {
		case ast.IsVariableDeclaration(n) && n.Type() != nil && n.Initializer() != nil:
			left, right = n.Name(), n.Initializer()
		case ast.IsBinaryExpression(n) && n.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken:
			left, right = n.AsBinaryExpression().Left, n.AsBinaryExpression().Right
		default:
			return
		}
		source := c.Checker.GetTypeAtLocation(right)
		if source == nil {
			return
		}
		sources := c.Checker.GetSignaturesOfType(source, checker.SignatureKindCall)
		if len(sources) < 2 {
			return
		}
		target := c.Checker.GetTypeAtLocation(left)
		if target == nil || !c.Checker.IsTypeAssignableTo(source, target) {
			return
		}
		targets := c.Checker.GetSignaturesOfType(target, checker.SignatureKindCall)
		if len(targets) != 1 {
			return
		}
		want := targets[0]
		if len(want.TypeParameters()) != 0 || want.HasRestParameter() {
			c.Review(n, "generic or rest target needs overload coverage proof")
			return
		}
		for i := range want.Parameters() {
			var domain []*checker.Type
			for _, candidate := range sources {
				if i >= len(candidate.Parameters()) || candidate.HasRestParameter() {
					return
				}
				param := c.Checker.GetTypeAtPosition(candidate, i)
				if param != nil && param.IsTypeParameter() {
					param = c.Checker.GetBaseConstraintOfType(param)
				} else if len(candidate.TypeParameters()) > 0 {
					return
				}
				if param == nil {
					return
				}
				domain = append(domain, param)
			}
			if arg := c.Checker.GetTypeAtPosition(want, i); arg != nil && !c.Checker.IsTypeAssignableTo(arg, c.Checker.GetUnionType(domain)) {
				c.Bug(n, "assigned signature accepts an argument outside every overload's parameter type")
				return
			}
		}
	})
}

func excludesArity(c *lab.Context, fn, statement *ast.Node, overload *checker.Signature) bool {
	first := fn.Body().AsBlock().Statements.Nodes[0]
	if !ast.IsIfStatement(first) || overload.HasRestParameter() {
		return false
	}
	branch := first.AsIfStatement()
	if !ast.IsBinaryExpression(branch.Expression) {
		return false
	}
	test := branch.Expression.AsBinaryExpression()
	if test.OperatorToken.Kind != ast.KindEqualsEqualsEqualsToken || !ast.IsNumericLiteral(test.Right) ||
		!ast.IsPropertyAccessExpression(test.Left) || test.Left.Name().Text() != "length" ||
		!ast.IsIdentifier(test.Left.Expression()) || !c.Checker.IsArgumentsSymbol(c.Checker.GetSymbolAtLocation(test.Left.Expression())) {
		return false
	}
	count, err := strconv.Atoi(test.Right.Text())
	if err != nil {
		return false
	}
	then := branch.ThenStatement
	if ast.IsBlock(then) && len(then.AsBlock().Statements.Nodes) == 1 {
		then = then.AsBlock().Statements.Nodes[0]
	}
	if !ast.IsReturnStatement(then) {
		return false
	}
	minimum := overload.MinArgumentCount()
	if minimum > 0 {
		last := c.Checker.GetTypeAtPosition(overload, minimum-1)
		if last == nil || c.Checker.IsTypeAssignableTo(c.Checker.GetVoidType(), last) {
			return false
		}
	}
	if statement == then {
		return count < minimum || count > len(overload.Parameters())
	}
	return count == minimum && count == len(overload.Parameters())
}
