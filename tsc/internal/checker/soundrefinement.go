package checker

import (
	"math"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

type soundFacts uint16

const (
	finite soundFacts = 1 << iota
	nonzero
	integer
	nonnegative
	belowLength
	atMostLength
	equalLength
	denseElements
	sumFits
	indexFacts  = finite | integer | nonnegative | belowLength | atMostLength
	splitFacts  = indexFacts &^ belowLength
	lengthFacts = splitFacts | equalLength
)

func SoundRequirement(param *ast.Node) string {
	if !ast.IsParameterDeclaration(param) || param.Pos() < 0 {
		return ""
	}
	file := ast.GetSourceFileOfNode(param)
	if file == nil || param.End() > len(file.Text()) {
		return ""
	}
	const prefix = "/* @sound requires "
	if !strings.Contains(file.Text()[param.Pos():param.End()], prefix) {
		return ""
	}
	trivia := file.Text()[param.Pos():scanner.GetTokenPosOfNode(param, file, false)]
	var result string
	for {
		_, rest, ok := strings.Cut(trivia, prefix)
		if !ok {
			return result
		}
		tag, tail, ok := strings.Cut(rest, "*/")
		tag = strings.TrimSpace(tag)
		if !ok || tag == "" || result != "" && result != tag {
			return "invalid"
		}
		result, trivia = tag, tail
	}
}

func soundRequirementFacts(param *ast.Node) (soundFacts, int) {
	tag, post, hasPost := strings.Cut(SoundRequirement(param), "; returns ")
	op, seq, _ := strings.Cut(tag, " ")
	if hasPost && !(op == "split" && (post == "parts" || post == seq) ||
		op == "length" && post == "packet" || op == "append" && post == "concat") {
		return 0, -1
	}
	switch tag {
	case "dense":
		return denseElements, -1
	case "finite nonzero":
		return finite | nonzero, -1
	case "finite":
		return finite, -1
	case "integer":
		return finite | integer, -1
	}
	if op == "index" || op == "split" || op == "length" || op == "append" && hasPost {
		for i, other := range param.Parent.Parameters() {
			if other == param {
				break
			}
			if ast.IsIdentifier(other.Name()) && other.Name().Text() == seq && other.Type() != nil &&
				(other.Type().Kind == ast.KindStringKeyword || SoundRequirement(other) == "dense") &&
				other.QuestionToken() == nil && other.Initializer() == nil && other.AsParameterDeclaration().DotDotDotToken == nil {
				if op == "append" {
					if SoundRequirement(other) == "dense" {
						return sumFits | denseElements, i
					}
					return sumFits, i
				}
				if op == "length" {
					return lengthFacts, i
				}
				return core.IfElse(op == "index", indexFacts, splitFacts), i
			}
		}
	}
	return 0, -1
}

func (c *Checker) checkSoundRequirement(param *ast.Node) {
	if SoundRequirement(param) == "" {
		return
	}
	facts, bound := soundRequirementFacts(param)
	fn := param.Parent
	validType := param.Type() != nil && param.Type().Kind == ast.KindNumberKeyword
	if facts&denseElements != 0 {
		validType = param.Type() != nil && c.isReadonlyArrayType(c.getTypeFromTypeNode(param.Type()))
	} else if facts == sumFits {
		validType = param.Type() != nil && param.Type().Kind == ast.KindStringKeyword
	}
	if facts == 0 || !ast.IsFunctionDeclaration(fn) || !ast.IsIdentifier(param.Name()) ||
		!validType || c.isOptionalParameter(param) ||
		param.AsParameterDeclaration().DotDotDotToken != nil || ast.IsThisParameter(fn.Parameters()[0]) ||
		fn.Symbol() == nil || len(fn.Symbol().Declarations) != 1 {
		c.error(param, diagnostics.Sound_mode_Colon_cannot_prove_0, "a well-formed precondition on a required parameter of a single function")
		return
	}
	if _, post, ok := strings.Cut(SoundRequirement(param), "; returns "); ok && fn.Body() != nil {
		if c.functionHasImplicitReturn(fn) || ast.IsAsyncFunction(fn) || fn.AsFunctionDeclaration().AsteriskToken != nil {
			c.error(param, diagnostics.Sound_mode_Colon_cannot_prove_0, "a synchronous result on each normal exit")
			return
		}
		ast.ForEachReturnStatement(fn.Body(), func(stmt *ast.Node) bool {
			if !c.soundSequenceResult(stmt.Expression(), fn.Parameters()[bound], param, post) {
				c.error(stmt, diagnostics.Sound_mode_Colon_cannot_prove_0, "ordered result "+post)
			}
			return false
		})
	}
}

func (c *Checker) soundSequenceResult(expr, data, split *ast.Node, post string) bool {
	const (
		unknown = iota
		whole
		prefix
		suffix
	)
	if expr == nil {
		return false
	}
	same := func(n, decl *ast.Node) bool {
		ref := c.soundStable(n)
		return ref != nil && ref.ValueDeclaration == decl
	}
	if strings.HasPrefix(SoundRequirement(split), "append ") {
		if SoundRequirement(data) == "dense" {
			array := c.soundFrozenInput(expr)
			if array == nil || !ast.IsArrayLiteralExpression(array) {
				return false
			}
			elems := array.Elements()
			return len(elems) == 2 && ast.IsSpreadElement(elems[0]) && ast.IsSpreadElement(elems[1]) &&
				same(elems[0].Expression(), data) && same(elems[1].Expression(), split)
		}
		return ast.IsBinaryExpression(expr) && expr.AsBinaryExpression().OperatorToken.Kind == ast.KindPlusToken &&
			same(expr.AsBinaryExpression().Left, data) && same(expr.AsBinaryExpression().Right, split)
	}
	if data.Name().Text() == "parts" {
		return false
	}
	budget := 128
	var normalize func(*ast.Node) int
	normalize = func(n *ast.Node) int {
		budget--
		if n == nil || budget < 0 {
			return unknown
		}
		n = ast.SkipParentheses(n)
		if ref := c.soundStable(n); ref != nil {
			if source, k, i := c.soundPart(ref); i >= 0 && source.ValueDeclaration == data && k.ValueDeclaration == split {
				return core.IfElse(i == 0, prefix, suffix)
			}
			switch decl := ref.ValueDeclaration; {
			case decl == data:
				return whole
			case ast.IsVariableDeclaration(decl) && ast.IsIdentifier(decl.Name()) && ast.IsVarConst(decl.Parent):
				return normalize(decl.Initializer())
			}
		}
		if SoundRequirement(data) == "dense" {
			if param := c.soundResultContract(n, "append ", "concat"); param != nil {
				_, i := soundRequirementFacts(param)
				j := slices.Index(param.Parent.Parameters(), param)
				if normalize(n.Arguments()[i]) == prefix && normalize(n.Arguments()[j]) == suffix {
					return whole
				}
				return unknown
			}
			n = c.soundFrozenInput(n)
			if n == nil {
				return unknown
			}
		} else if ast.IsBinaryExpression(n) {
			b := n.AsBinaryExpression()
			if b.OperatorToken.Kind == ast.KindPlusToken && normalize(b.Left) == prefix && normalize(b.Right) == suffix {
				return whole
			}
		}
		if ast.IsCallExpression(n) && ast.IsPropertyAccessExpression(n.Expression()) &&
			n.Expression().Name().Text() == "slice" && normalize(n.Expression().Expression()) == whole {
			args := n.Arguments()
			if len(args) == 1 || len(args) == 2 {
				if ref := c.soundStable(args[len(args)-1]); ref != nil && ref.ValueDeclaration == split {
					if len(args) == 1 {
						return suffix
					}
					if ast.IsNumericLiteral(args[0]) && args[0].Text() == "0" {
						return prefix
					}
				}
			}
		}
		return unknown
	}
	if post != "parts" && !strings.HasPrefix(SoundRequirement(split), "length ") {
		return normalize(expr) == whole
	}
	if !ast.IsConstAssertion(expr) || !ast.IsArrayLiteralExpression(expr.Expression()) {
		return false
	}
	elems := expr.Expression().AsArrayLiteralExpression().Elements.Nodes
	if strings.HasPrefix(SoundRequirement(split), "length ") {
		return len(elems) == 2 && same(elems[0], split) && same(elems[1], data)
	}
	return len(elems) == 2 && normalize(elems[0]) == prefix && normalize(elems[1]) == suffix
}

func soundConstrained(fn *ast.Node) bool {
	return fn != nil && ast.IsFunctionDeclaration(fn) && slices.ContainsFunc(fn.Parameters(), func(p *ast.Node) bool {
		return SoundRequirement(p) != ""
	})
}

func (c *Checker) checkSoundArguments(site *ast.Node, args []*ast.Node, fn *ast.Node) {
	if !soundConstrained(fn) {
		return
	}
	for i, param := range fn.Parameters() {
		tag := SoundRequirement(param)
		if tag == "" {
			continue
		}
		need, bound := soundRequirementFacts(param)
		if need == 0 || i >= len(args) || !ast.IsCallExpression(site) || slices.ContainsFunc(site.Arguments(), ast.IsSpreadElement) {
			c.error(site, diagnostics.Sound_mode_Colon_cannot_prove_0, tag)
			continue
		}
		var seq *ast.Node
		if bound >= 0 {
			seq = args[bound]
		}
		var have soundFacts
		if need&denseElements != 0 {
			if c.soundDenseSequence(args[i]) {
				have |= denseElements
			}
		}
		if need&sumFits != 0 {
			if c.soundSumFits(site, seq, args[i]) {
				have |= sumFits
			}
		} else if need&denseElements == 0 {
			have = c.soundFactsAt(site, args[i], seq)
		}
		if have&need != need {
			missing := need &^ have
			guard := ""
			switch {
			case missing&integer != 0:
				guard = "check Number.isSafeInteger on the value"
			case missing&finite != 0:
				guard = "check Number.isFinite on the value"
			case missing&nonzero != 0:
				guard = "exclude both signed zeros with !== 0"
			case missing&nonnegative != 0:
				guard = "check that the value is at least zero"
			case missing&equalLength != 0:
				guard = "check equality with the sequence length"
			case missing&belowLength != 0:
				guard = "check that the index is strictly below the sequence length"
			case missing&atMostLength != 0:
				guard = "check that the position does not exceed the sequence length"
			case missing&sumFits != 0:
				guard = "check that the sum of lengths is at most 4294967295"
			case missing&denseElements != 0:
				guard = "freeze a dense copy before use"
			}
			c.error(args[i], diagnostics.Sound_mode_Colon_cannot_prove_0, tag+": "+guard)
		}
	}
}

func (c *Checker) soundStable(node *ast.Node) *ast.Symbol {
	if node == nil || !ast.IsIdentifier(node) || !c.isConstantReference(node) {
		return nil
	}
	sym := c.getResolvedSymbol(node)
	if sym.ValueDeclaration == nil || sym.Flags&ast.SymbolFlagsAlias != 0 {
		return nil
	}
	return sym
}

func (c *Checker) soundOwnIndexRead(site *ast.Node, receiver, index *Type) bool {
	var test *ast.Node
	for child := site; child.Parent != nil && test == nil; child = child.Parent {
		parent := child.Parent
		switch {
		case ast.IsParenthesizedExpression(parent), ast.IsReturnStatement(parent), ast.IsExpressionStatement(parent):
			continue
		case (ast.IsAccessExpression(parent) || ast.IsCallExpression(parent)) && parent.Expression() == child:
			continue
		case ast.IsVariableDeclaration(parent) && parent.Initializer() == child && ast.IsVariableDeclarationList(parent.Parent) &&
			parent.Parent.AsVariableDeclarationList().Declarations.Nodes[0] == parent && ast.IsVariableStatement(parent.Parent.Parent):
			child = parent.Parent
		case ast.IsBlock(parent) && parent.Statements()[0] == child:
			continue
		case ast.IsIfStatement(parent) && parent.AsIfStatement().ThenStatement == child:
			test = parent.Expression()
		case ast.IsConditionalExpression(parent) && parent.AsConditionalExpression().WhenTrue == child:
			test = parent.AsConditionalExpression().Condition
		case ast.IsBinaryExpression(parent) && parent.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken && parent.AsBinaryExpression().Right == child:
			test = parent.AsBinaryExpression().Left
		default:
			return false
		}
	}
	if test == nil {
		return false
	}
	test = ast.SkipParentheses(test)
	if !c.soundObjectCall(test, "hasOwn") || len(test.Arguments()) != 2 {
		return false
	}
	key := c.soundStable(ast.SkipParentheses(site.AsElementAccessExpression().ArgumentExpression))
	if key == nil || c.soundStable(ast.SkipParentheses(test.Arguments()[1])) != key || receiver.flags&TypeFlagsObject == 0 ||
		len(c.getPropertiesOfType(receiver)) != 0 || someType(c.getBaseConstraintOrType(index), func(t *Type) bool {
		return t.flags&(TypeFlagsString|TypeFlagsESSymbol) == 0 || c.getIndexInfoOfType(receiver, t) == nil
	}) {
		return false
	}
	origin := func(expr *ast.Node) *ast.Node {
		for range 16 {
			ref := c.soundStable(ast.SkipParentheses(expr))
			if ref == nil || !ast.IsVariableDeclaration(ref.ValueDeclaration) || !ast.IsVarConst(ref.ValueDeclaration.Parent) || ref.ValueDeclaration.Initializer() == nil {
				return nil
			}
			expr = ast.SkipParentheses(ref.ValueDeclaration.Initializer())
			if ast.IsObjectLiteralExpression(expr) {
				return expr
			}
		}
		return nil
	}
	literal := origin(site.Expression())
	return literal != nil && origin(test.Arguments()[0]) == literal &&
		!core.Some(literal.Properties(), func(p *ast.Node) bool {
			name := p.Name()
			return name == nil || ast.IsSpreadAssignment(p) || ast.IsAccessor(p) ||
				ast.IsComputedPropertyName(name) && !ast.IsStringLiteralLike(name.Expression()) ||
				ast.IsPropertyAssignment(p) && ast.IsProtoSetter(name)
		})
}

func (c *Checker) soundFrozenInput(init *ast.Node) *ast.Node {
	if init == nil || !ast.IsCallExpression(init) || !ast.IsPropertyAccessExpression(init.Expression()) ||
		init.Expression().Name().Text() != "freeze" || len(init.Arguments()) != 1 {
		return nil
	}
	obj := init.Expression().Expression()
	if !ast.IsIdentifier(obj) || obj.Text() != "Object" || c.getResolvedSymbol(obj) != c.getGlobalSymbol("Object", ast.SymbolFlagsValue, nil) {
		return nil
	}
	return init.Arguments()[0]
}

func (c *Checker) soundDenseSequence(node *ast.Node) bool {
	ref := c.soundStable(node)
	if ref != nil && ast.IsParameterDeclaration(ref.ValueDeclaration) {
		facts, _ := soundRequirementFacts(ref.ValueDeclaration)
		return facts&denseElements != 0
	}
	if ref != nil && ast.IsBindingElement(ref.ValueDeclaration) {
		b := ref.ValueDeclaration
		decl := b.Parent.Parent
		if !ast.IsArrayBindingPattern(b.Parent) || b.Initializer() != nil || b.AsBindingElement().DotDotDotToken != nil ||
			!ast.IsVariableDeclaration(decl) || !ast.IsVarConst(decl.Parent) {
			return false
		}
		i := slices.Index(b.Parent.Elements(), b)
		p := c.soundResultContract(decl.Initializer(), "split ", "parts")
		if p == nil && i == 1 {
			p = c.soundResultContract(decl.Initializer(), "length ", "packet")
		}
		if p == nil || i < 0 || i > 1 {
			return false
		}
		_, bound := soundRequirementFacts(p)
		return SoundRequirement(p.Parent.Parameters()[bound]) == "dense"
	}
	if ref == nil || !ast.IsVariableDeclaration(ref.ValueDeclaration) || !ast.IsIdentifier(ref.ValueDeclaration.Name()) ||
		!ast.IsVarConst(ref.ValueDeclaration.Parent) {
		return false
	}
	init := ref.ValueDeclaration.Initializer()
	if p := c.soundResultContract(init, "append ", "concat"); p != nil {
		facts, _ := soundRequirementFacts(p)
		return facts&denseElements != 0
	}
	arg := c.soundFrozenInput(init)
	if arg == nil {
		return false
	}
	if ast.IsArrayLiteralExpression(arg) {
		return !slices.ContainsFunc(arg.Elements(), func(n *ast.Node) bool {
			return ast.IsOmittedExpression(n) || ast.IsSpreadElement(n)
		})
	}
	return ast.IsCallExpression(arg) && ast.IsPropertyAccessExpression(arg.Expression()) &&
		arg.Expression().Name().Text() == "split" && len(arg.Arguments()) == 1 && ast.IsStringLiteral(arg.Arguments()[0]) &&
		arg.Arguments()[0].Text() == "" && c.getTypeOfExpression(arg.Expression().Expression()).flags&TypeFlagsStringLike != 0
}

func (c *Checker) soundLength(node *ast.Node, seq *ast.Symbol) bool {
	if seq == nil {
		return false
	}
	if ast.IsBindingElement(seq.ValueDeclaration) {
		if ref := c.soundStable(node); ref != nil && ast.IsBindingElement(ref.ValueDeclaration) &&
			ref.ValueDeclaration.Parent == seq.ValueDeclaration.Parent && ast.IsArrayBindingPattern(ref.ValueDeclaration.Parent) {
			pattern := ref.ValueDeclaration.Parent
			pair := pattern.Elements()
			decl := pattern.Parent
			if len(pair) == 2 && pair[0] == ref.ValueDeclaration && pair[1] == seq.ValueDeclaration &&
				pair[0].AsBindingElement().DotDotDotToken == nil && pair[1].AsBindingElement().DotDotDotToken == nil &&
				pair[0].Initializer() == nil && pair[1].Initializer() == nil &&
				ast.IsVariableDeclaration(decl) && ast.IsVarConst(decl.Parent) &&
				c.soundResultContract(decl.Initializer(), "length ", "packet") != nil {
				return true
			}
		}
	}
	if ast.IsVariableDeclaration(seq.ValueDeclaration) && ast.IsBinaryExpression(node) {
		call := seq.ValueDeclaration.Initializer()
		if p := c.soundResultContract(call, "append ", "concat"); p != nil {
			_, left := soundRequirementFacts(p)
			right := slices.Index(p.Parent.Parameters(), p)
			return c.soundLengthSum(node, c.soundStable(call.Arguments()[left]), c.soundStable(call.Arguments()[right]))
		}
	}
	if source, k, i := c.soundPart(seq); i >= 0 {
		if i == 0 && c.soundStable(node) == k {
			return true
		}
		if i == 1 && ast.IsBinaryExpression(node) {
			b := node.AsBinaryExpression()
			if b.OperatorToken.Kind == ast.KindMinusToken && c.soundStable(b.Right) == k &&
				ast.IsPropertyAccessExpression(b.Left) && b.Left.Name().Text() == "length" && c.soundStable(b.Left.Expression()) == source {
				return true
			}
		}
	}
	if ref := c.soundStable(node); ref != nil && ast.IsVariableDeclaration(ref.ValueDeclaration) {
		node = ref.ValueDeclaration.Initializer()
	} else if ref != nil && ast.IsParameterDeclaration(ref.ValueDeclaration) {
		p := ref.ValueDeclaration
		need, i := soundRequirementFacts(p)
		return need == lengthFacts && p.Parent.Parameters()[i] == seq.ValueDeclaration
	}
	if node == nil || !ast.IsPropertyAccessExpression(node) || node.Name().Text() != "length" {
		return false
	}
	other := c.soundStable(node.Expression())
	if other == seq {
		return true
	}
	if other == nil || !ast.IsVariableDeclaration(seq.ValueDeclaration) {
		return false
	}
	init := seq.ValueDeclaration.Initializer()
	if init == nil || !ast.IsBinaryExpression(init) || init.AsBinaryExpression().OperatorToken.Kind != ast.KindPlusToken {
		return false
	}
	x, k, i := c.soundPart(c.soundStable(init.AsBinaryExpression().Left))
	y, j, r := c.soundPart(c.soundStable(init.AsBinaryExpression().Right))
	return i == 0 && r == 1 && x == other && y == other && k == j
}

func (c *Checker) soundLengthSum(expr *ast.Node, left, right *ast.Symbol) bool {
	if left == nil || right == nil || !ast.IsBinaryExpression(expr) {
		return false
	}
	b := expr.AsBinaryExpression()
	isLength := func(n *ast.Node, sym *ast.Symbol) bool {
		return ast.IsPropertyAccessExpression(n) && n.Name().Text() == "length" && c.soundStable(n.Expression()) == sym
	}
	return b.OperatorToken.Kind == ast.KindPlusToken &&
		(isLength(b.Left, left) && isLength(b.Right, right) || isLength(b.Left, right) && isLength(b.Right, left))
}

func (c *Checker) soundSumFits(site, left, right *ast.Node) bool {
	const limit = 1<<32 - 1
	a, b := c.soundStable(left), c.soundStable(right)
	if ast.IsStringLiteral(left) && ast.IsStringLiteral(right) {
		return uint64(core.UTF16Len(left.Text()))+uint64(core.UTF16Len(right.Text())) <= limit
	}
	for child, budget := site, 128; child.Parent != nil && budget > 0; child, budget = child.Parent, budget-1 {
		parent := child.Parent
		if ast.IsFunctionLike(parent) {
			break
		}
		if !ast.IsIfStatement(parent) || parent.AsIfStatement().ThenStatement != child || !ast.IsBinaryExpression(parent.Expression()) {
			continue
		}
		guard := parent.Expression().AsBinaryExpression()
		if guard.OperatorToken.Kind == ast.KindLessThanEqualsToken && c.soundLengthSum(guard.Left, a, b) && ast.IsNumericLiteral(guard.Right) {
			t := c.getTypeOfExpression(guard.Right)
			if t.flags&TypeFlagsNumberLiteral != 0 && float64(getNumberLiteralValue(t)) <= limit {
				return true
			}
		}
	}
	return false
}

func (c *Checker) soundResultContract(call *ast.Node, op, post string) *ast.Node {
	if call == nil || !ast.IsCallExpression(call) || !ast.IsIdentifier(call.Expression()) ||
		c.foreignCall(call) || slices.ContainsFunc(call.Arguments(), ast.IsSpreadElement) {
		return nil
	}
	sig := c.getResolvedSignature(call, nil, CheckModeNormal)
	if sig == nil || !soundConstrained(sig.declaration) {
		return nil
	}
	fn := sig.declaration
	if fn.Body() == nil && !strings.HasPrefix(ast.GetSourceFileOfNode(fn).Text(), core.SoundContractHeader) {
		return nil
	}
	for i, param := range fn.Parameters() {
		tag := SoundRequirement(param)
		if i < len(call.Arguments()) && strings.HasPrefix(tag, op) && strings.HasSuffix(tag, "; returns "+post) {
			if _, bound := soundRequirementFacts(param); bound >= 0 {
				return param
			}
		}
	}
	return nil
}

func (c *Checker) soundPart(ref *ast.Symbol) (*ast.Symbol, *ast.Symbol, int) {
	if ref == nil || !ast.IsBindingElement(ref.ValueDeclaration) {
		return nil, nil, -1
	}
	binding := ref.ValueDeclaration
	decl := binding.Parent.Parent
	if !ast.IsArrayBindingPattern(binding.Parent) || binding.AsBindingElement().DotDotDotToken != nil ||
		binding.Initializer() != nil || !ast.IsVariableDeclaration(decl) || !ast.IsVarConst(decl.Parent) {
		return nil, nil, -1
	}
	index := slices.Index(binding.Parent.Elements(), binding)
	call := decl.Initializer()
	if index < 0 || index > 1 {
		return nil, nil, -1
	}
	if param := c.soundResultContract(call, "split ", "parts"); param != nil {
		_, bound := soundRequirementFacts(param)
		i := slices.Index(param.Parent.Parameters(), param)
		source, k := c.soundStable(call.Arguments()[bound]), c.soundStable(call.Arguments()[i])
		if source != nil && k != nil {
			return source, k, index
		}
	}
	return nil, nil, -1
}

func (c *Checker) soundFactsAt(site, arg, seq *ast.Node) soundFacts {
	arg = ast.SkipParentheses(arg)
	bound := c.soundStable(seq)
	if c.soundLength(arg, bound) {
		return lengthFacts
	}
	if ast.IsNumericLiteral(arg) || ast.IsPrefixUnaryExpression(arg) && ast.IsNumericLiteral(arg.AsPrefixUnaryExpression().Operand) || ast.IsIdentifier(arg) {
		if t := c.getTypeOfExpression(arg); t.flags&TypeFlagsNumberLiteral != 0 {
			v := float64(getNumberLiteralValue(t))
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0
			}
			facts := finite
			if v != 0 {
				facts |= nonzero
			}
			if math.Trunc(v) == v && math.Abs(v) <= 9007199254740991 {
				facts |= integer
			}
			if v >= 0 {
				facts |= nonnegative
			}
			if seq != nil {
				if v == 0 {
					facts |= atMostLength
				}
				if t := c.getTypeOfExpression(seq); t.flags&TypeFlagsStringLiteral != 0 {
					n := float64(core.UTF16Len(getStringLiteralValue(t)))
					if v < n {
						facts |= belowLength | atMostLength
					} else if v == n {
						facts |= atMostLength | equalLength
					}
				}
			}
			return facts
		}
	}
	sym := c.soundStable(arg)
	last := false
	var offset ast.Kind
	if sym == nil && ast.IsBinaryExpression(arg) {
		b := arg.AsBinaryExpression()
		if bound != nil && ast.IsNumericLiteral(b.Right) && b.Right.Text() == "1" &&
			(b.OperatorToken.Kind == ast.KindPlusToken || b.OperatorToken.Kind == ast.KindMinusToken) {
			last = b.OperatorToken.Kind == ast.KindMinusToken && c.soundLength(b.Left, bound)
			if !last {
				sym, offset = c.soundStable(b.Left), b.OperatorToken.Kind
			}
		}
	}
	var other *ast.Symbol
	if bound != nil && ast.IsPropertyAccessExpression(arg) && arg.Name().Text() == "length" &&
		c.getTypeOfExpression(arg.Expression()).flags&TypeFlagsStringLike != 0 {
		other = c.soundStable(arg.Expression())
	}
	if sym == nil && !last && other == nil {
		return 0
	}
	var facts soundFacts
	if sym != nil && ast.IsParameterDeclaration(sym.ValueDeclaration) {
		p := sym.ValueDeclaration
		need, i := soundRequirementFacts(p)
		if i < 0 || bound != nil && p.Parent.Parameters()[i] == bound.ValueDeclaration {
			facts |= need
		}
	}
	budget := 128
	var assume func(*ast.Node) soundFacts
	assume = func(expr *ast.Node) soundFacts {
		budget--
		if budget < 0 {
			return 0
		}
		expr = ast.SkipParentheses(expr)
		if sym != nil && ast.IsCallExpression(expr) && len(expr.Arguments()) == 1 && c.soundStable(expr.Arguments()[0]) == sym {
			prop := expr.Expression()
			if ast.IsPropertyAccessExpression(prop) && ast.IsIdentifier(prop.Expression()) && prop.Expression().Text() == "Number" &&
				c.getResolvedSymbol(prop.Expression()) == c.getGlobalSymbol("Number", ast.SymbolFlagsValue, nil) {
				switch prop.Name().Text() {
				case "isFinite":
					return finite
				case "isSafeInteger":
					return integer | finite
				}
			}
		}
		if !ast.IsBinaryExpression(expr) {
			return 0
		}
		b := expr.AsBinaryExpression()
		op := b.OperatorToken.Kind
		switch op {
		case ast.KindAmpersandAmpersandToken:
			return assume(b.Left) | assume(b.Right)
		case ast.KindBarBarToken:
			return assume(b.Left) & assume(b.Right)
		}
		if other != nil {
			if op == ast.KindEqualsEqualsEqualsToken &&
				(c.soundLength(b.Left, bound) && c.soundLength(b.Right, other) || c.soundLength(b.Right, bound) && c.soundLength(b.Left, other)) {
				return lengthFacts
			}
			return 0
		}
		zero := ast.IsNumericLiteral(b.Right) && b.Right.Text() == "0"
		if last {
			if zero && op == ast.KindGreaterThanToken && c.soundLength(b.Left, bound) {
				return indexFacts
			}
			return 0
		}
		if ast.IsNumericLiteral(b.Left) && b.Left.Text() == "0" && c.soundStable(b.Right) == sym {
			switch op {
			case ast.KindLessThanToken:
				return nonnegative | nonzero
			case ast.KindLessThanEqualsToken:
				return nonnegative
			}
		}
		if c.soundStable(b.Left) != sym {
			return 0
		}
		if zero {
			switch op {
			case ast.KindExclamationEqualsEqualsToken:
				return nonzero
			case ast.KindGreaterThanToken:
				return nonzero | nonnegative
			case ast.KindGreaterThanEqualsToken:
				return nonnegative
			case ast.KindLessThanToken:
				return nonzero
			}
		}
		if c.soundLength(b.Right, bound) {
			switch op {
			case ast.KindLessThanToken:
				return belowLength | atMostLength
			case ast.KindLessThanEqualsToken:
				return atMostLength
			case ast.KindEqualsEqualsEqualsToken:
				return lengthFacts
			}
		}
		return 0
	}
	for child := site; child.Parent != nil && budget > 0; child = child.Parent {
		budget--
		parent := child.Parent
		switch {
		case ast.IsFunctionLike(parent):
			budget = 0
		case ast.IsIfStatement(parent) && parent.AsIfStatement().ThenStatement == child:
			facts |= assume(parent.Expression())
		case ast.IsConditionalExpression(parent) && parent.AsConditionalExpression().WhenTrue == child:
			facts |= assume(parent.AsConditionalExpression().Condition)
		case ast.IsBinaryExpression(parent) && parent.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken && parent.AsBinaryExpression().Right == child:
			facts |= assume(parent.AsBinaryExpression().Left)
		}
	}
	switch offset {
	case ast.KindMinusToken:
		if facts&(splitFacts|nonzero) == splitFacts|nonzero {
			return indexFacts
		}
		return 0
	case ast.KindPlusToken:
		if facts&indexFacts == indexFacts {
			return splitFacts | nonzero
		}
		return 0
	}
	return facts
}
