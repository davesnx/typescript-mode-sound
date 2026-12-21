package checker

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

// The inferred tier. A `.js` or `.jsx` file under checkJs gets its types from JSDoc comments
// and from inference, never from annotation syntax a checker verified, so the sound gates do
// not apply to the code inside it: a comment a human wrote for documentation is not a
// declaration, and holding it to the sound rules produces noise rather than findings.
//
// This is a site choice, not something the relater reads. Every value-flow site already
// chooses its relation before asking anything, so choosing the ordinary relation for a
// JavaScript site keeps the relater a pure function of the relation and the two types, and
// keeps the choice a pure function of the site node.
func (c *Checker) vfSiteIsInferredTier(site *ast.Node) bool {
	return site != nil && ast.IsInJSFile(site)
}

func (c *Checker) soundCallableRest(param *ast.Node, t *Type) bool {
	if param.AsParameterDeclaration().DotDotDotToken == nil || !c.isArrayType(t) || t.Target() != c.globalArrayType || c.getTypeArguments(t)[0] != c.unknownType {
		return false
	}
	fn := param.Parent
	if !ast.IsFunctionTypeNode(fn) || len(fn.Parameters()) != 1 || len(fn.TypeParameters()) != 0 ||
		fn.Type().Kind != ast.KindAnyKeyword || ast.GetThrowsType(fn) != nil ||
		!ast.IsTypeParameterDeclaration(fn.Parent) || fn.Parent.AsTypeParameterDeclaration().Constraint != fn {
		return false
	}
	node := param.Type()
	return ast.IsArrayTypeNode(node) && node.AsArrayTypeNode().ElementType.Kind == ast.KindAnyKeyword ||
		ast.IsTypeReferenceNode(node) && len(node.TypeArguments()) == 1 && node.TypeArguments()[0].Kind == ast.KindAnyKeyword &&
			c.getSymbolFromTypeReference(node) == c.globalArrayType.symbol
}

func (c *Checker) soundCurriedFactory(sig *Signature) bool {
	if len(sig.typeParameters) != 2 || len(sig.parameters) != 2 || c.getTypeAtPosition(sig, 1) != sig.typeParameters[1] ||
		c.getTypeAtPosition(sig, 0) == sig.typeParameters[0] {
		return false
	}
	result := c.getReturnTypeOfSignature(sig)
	if result.flags&TypeFlagsIntersection == 0 || !slices.Equal(result.Types(), sig.typeParameters) {
		return false
	}
	for _, tp := range sig.typeParameters {
		bound := c.getSingleCallSignature(c.getConstraintOrUnknownFromTypeParameter(tp))
		if bound == nil || c.getEffectiveRestType(bound) != c.neverType || !c.isTopSignature(bound) {
			return false
		}
	}
	return true
}

func (c *Checker) soundCurriedSignatures(contextual *Type) ([]*Signature, *Signature) {
	calls := c.getSignaturesOfType(contextual, SignatureKindCall)
	if len(calls) < 2 {
		return nil, nil
	}
	n := 0
	for _, call := range calls {
		n = max(n, len(call.parameters))
	}
	var direct *Signature
	hasPartial := false
	for _, call := range calls {
		switch len(call.parameters) {
		case n:
			if !c.soundFixedCall(call, n) {
				return nil, nil
			}
			if direct == nil || len(call.typeParameters) <= len(direct.typeParameters) {
				direct = call
			}
		case n - 1:
			hasPartial = true
		default:
			return nil, nil
		}
	}
	if !hasPartial {
		return nil, nil
	}
	return calls, direct
}

func (c *Checker) soundCheckedOverloads(sig *Signature, args []*Type, fn *ast.Node, calls []*Signature) *Type {
	arity := c.instantiateType(c.getTypeAtPosition(sig, 0), newTypeMapper(sig.typeParameters, args))
	n := c.soundCurriedArity(arity, args[1])
	if n == 0 {
		return nil
	}
	var partials, forwarded []*Signature
	for _, call := range calls {
		switch len(call.parameters) {
		case n - 1:
			partials = append(partials, call)
		case n:
			if c.isTypeRelatedTo(args[1], c.getOrCreateTypeFromSignature(call), c.soundValueFlowRelation) {
				continue
			}
			if len(calls) <= 2 || !c.soundForwardedOverload(fn, call) {
				return nil
			}
			forwarded = append(forwarded, call)
		default:
			return nil
		}
	}
	callback := args[1]
	if len(forwarded) != 0 {
		callback = c.newAnonymousType(nil, nil, slices.Concat(forwarded, c.getSignaturesOfType(callback, SignatureKindCall)), nil, nil)
	}
	for _, partial := range partials {
		if !c.soundSupportsPartial(callback, n, partial) {
			return nil
		}
	}
	if len(partials) == 1 && len(forwarded) == 0 {
		return c.getOrCreateTypeFromSignature(partials[0])
	}
	return c.newAnonymousType(nil, nil, append(partials, forwarded...), nil, nil)
}

func (c *Checker) soundForwardedContext(fn *ast.Node) *Type {
	call := fn.Body()
	params := fn.Parameters()
	if ast.IsInJSFile(fn) || fn.Type() != nil || len(fn.TypeParameters()) != 0 || len(params) < 2 || ast.GetFunctionFlags(fn)&ast.FunctionFlagsAsync != 0 ||
		!ast.IsIdentifier(call.Expression()) || ast.IsOptionalChain(call) || len(call.TypeArguments()) != 0 {
		return nil
	}
	callee := c.getResolvedSymbol(call.Expression())
	positions := make(map[*ast.Symbol]int, len(params))
	for i, p := range params {
		decl := p.AsParameterDeclaration()
		if !ast.IsIdentifier(p.Name()) || p.Type() != nil || p.Initializer() != nil || decl.QuestionToken != nil || decl.DotDotDotToken != nil || p.Symbol() == callee {
			return nil
		}
		positions[p.Symbol()] = i
	}
	sig := c.getSingleCallSignature(c.getTypeOfExpression(call.Expression()))
	if sig == nil || sig.declaration == nil || ast.IsInJSFile(sig.declaration) || ast.GetSourceFileOfNode(sig.declaration).IsDeclarationFile ||
		!c.soundFixedCall(sig, len(call.Arguments())) {
		return nil
	}
	forwarded := make([]*ast.Symbol, 0, len(params))
	for i, arg := range call.Arguments() {
		if ast.IsSpreadElement(arg) {
			return nil
		}
		if !ast.IsIdentifier(arg) {
			continue
		}
		pos, ok := positions[c.getResolvedSymbol(arg)]
		if !ok {
			continue
		}
		if pos != len(forwarded) {
			return nil
		}
		forwarded = append(forwarded, sig.parameters[i])
	}
	if len(forwarded) != len(params) {
		return nil
	}
	context := c.newSignature(SignatureFlagsNone, nil, sig.typeParameters, nil, forwarded, c.unknownType, nil, len(forwarded))
	return c.newAnonymousType(nil, nil, []*Signature{context}, nil, nil)
}

func (c *Checker) soundForwardedOverload(fn *ast.Node, call *Signature) bool {
	if !ast.IsArrowFunction(fn) || fn.Type() != nil || len(fn.TypeParameters()) != 0 ||
		len(fn.Parameters()) != len(call.parameters) || ast.GetFunctionFlags(fn)&ast.FunctionFlagsAsync != 0 {
		return false
	}
	params := make(map[*ast.Symbol]*Type)
	for i, param := range fn.Parameters() {
		if !ast.IsIdentifier(param.Name()) || param.Type() != nil || param.Initializer() != nil {
			return false
		}
		params[param.Symbol()] = c.getTypeAtPosition(call, i)
	}
	return c.soundForwardedCall(fn.Body(), params, c.getReturnTypeOfSignature(call), true)
}

func (c *Checker) soundForwardedCall(node *ast.Node, params map[*ast.Symbol]*Type, expected *Type, allowNested bool) bool {
	if !ast.IsCallExpression(node) || ast.IsOptionalChain(node) || len(node.TypeArguments()) != 0 {
		return false
	}
	name := node.Expression()
	if ast.IsPropertyAccessExpression(name) {
		name = name.Expression()
	}
	if !ast.IsIdentifier(name) {
		return false
	}
	sym := c.getResolvedSymbol(name)
	if params[sym] != nil || name != node.Expression() && (len(sym.Declarations) != 1 || !ast.IsNamespaceImport(sym.Declarations[0])) {
		return false
	}
	args := node.Arguments()
	types := make([]*Type, len(args))
	for i, arg := range args {
		if ast.IsIdentifier(arg) {
			types[i] = params[c.getResolvedSymbol(arg)]
			if types[i] == nil {
				return false
			}
		} else if !allowNested || !ast.IsCallExpression(arg) {
			return false
		}
	}
	for _, sig := range c.getSignaturesOfType(c.getTypeOfExpression(node.Expression()), SignatureKindCall) {
		if sig.declaration == nil || ast.IsInJSFile(sig.declaration) || ast.GetSourceFileOfNode(sig.declaration).IsDeclarationFile ||
			!c.soundFixedCall(sig, len(args)) {
			continue
		}
		if len(sig.typeParameters) != 0 {
			context := c.newInferenceContext(sig.typeParameters, sig, InferenceFlagsNone, nil)
			c.inferTypes(context.inferences, expected, c.getReturnTypeOfSignature(sig), InferencePriorityReturnType, false)
			for i, t := range types {
				if t != nil {
					c.inferTypes(context.inferences, t, c.getTypeAtPosition(sig, i), InferencePriorityNone, false)
				}
			}
			sig = c.getSignatureInstantiation(sig, c.getInferredTypes(context), false, nil)
		}
		if !c.isTypeRelatedTo(c.getReturnTypeOfSignature(sig), expected, c.soundValueFlowRelation) {
			continue
		}
		fits := true
		for i, t := range types {
			target := c.getTypeAtPosition(sig, i)
			if t != nil {
				fits = c.isTypeRelatedTo(t, target, c.soundValueFlowRelation)
			} else {
				fits = c.soundForwardedCall(args[i], params, target, false)
			}
			if !fits {
				break
			}
		}
		if fits {
			return true
		}
	}
	return false
}

func (c *Checker) soundCurriedArity(arity, callback *Type) int {
	body := c.getSingleCallSignature(callback)
	if body == nil || arity.flags&TypeFlagsNumberLiteral == 0 {
		return 0
	}
	n := c.getParameterCount(body)
	if n < 2 || float64(getNumberLiteralValue(arity)) != float64(n) || !c.soundFixedArity(body, n) {
		return 0
	}
	return n
}

func (c *Checker) soundSupportsPartial(callback *Type, n int, partial *Signature) bool {
	if n == 0 || partial == nil || !c.soundFixedCall(partial, n-1) {
		return false
	}
	unary := c.getSingleCallSignature(c.getReturnTypeOfSignature(partial))
	if unary == nil || !c.soundFixedCall(unary, 1) {
		return false
	}
	params := append([]*ast.Symbol{unary.parameters[0]}, partial.parameters...)
	typeParams := slices.Concat(unary.typeParameters, partial.typeParameters)
	flat := c.newSignature(SignatureFlagsNone, nil, typeParams, nil, params, c.getReturnTypeOfSignature(unary), nil, n)
	required := c.newAnonymousType(nil, nil, []*Signature{flat}, nil, nil)
	return c.isTypeRelatedTo(callback, required, c.soundValueFlowRelation)
}

func (c *Checker) soundFixedCall(sig *Signature, n int) bool {
	return !signatureHasRestParameter(sig) && c.soundFixedArity(sig, n)
}

func (c *Checker) soundFixedArity(sig *Signature, n int) bool {
	return c.getParameterCount(sig) == n && c.getMinArgumentCount(sig) == n && !c.hasEffectiveRestParameter(sig) &&
		sig.thisParameter == nil && !soundConstrained(sig.declaration) && ast.GetThrowsType(sig.declaration) == nil &&
		c.getTypePredicateOfSignature(sig) == nil
}

func soundUsesReceiver(fn *ast.Node) bool {
	if fn.Body() == nil {
		return true
	}
	var visit func(*ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindThisKeyword || node.Kind == ast.KindSuperKeyword {
			return ast.GetThisContainer(node, false, false) == fn
		}
		return node.ForEachChild(visit)
	}
	return fn.ForEachChild(visit)
}

func (c *Checker) soundImplicitReceiver(sig *Signature) *Type {
	if sig.target != nil {
		return c.instantiateType(c.soundImplicitReceiver(sig.target), sig.mapper)
	}
	if sig.composite != nil {
		receivers := core.MapNonNil(sig.composite.signatures, c.soundImplicitReceiver)
		if len(receivers) == 0 {
			return nil
		}
		return c.getIntersectionType(receivers)
	}
	fn := sig.declaration
	if fn == nil || !(ast.IsMethodSignatureDeclaration(fn) || ast.IsMethodDeclaration(fn) || ast.IsFunctionExpression(fn) && getContainingObjectLiteral(fn) != nil) {
		return nil
	}
	if ast.IsMethodSignatureDeclaration(fn) && ast.IsInterfaceDeclaration(fn.Parent) &&
		fn.Parent.Name().Text() == "Iterable" && c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(fn).Path()) {
		return c.getGlobalIterableType()
	}
	if ast.IsInJSFile(fn) || !soundSourceOrContract(fn) || !soundUsesReceiver(fn) {
		return nil
	}
	if ast.IsTypeLiteralNode(fn.Parent) {
		return c.getTypeFromTypeNode(fn.Parent)
	}
	if ast.IsClassLike(fn.Parent) || ast.IsInterfaceDeclaration(fn.Parent) {
		symbol := c.getSymbolOfDeclaration(fn.Parent)
		if ast.IsStatic(fn) {
			return c.getTypeOfSymbol(symbol)
		}
		return c.getDeclaredTypeOfSymbol(symbol)
	}
	return c.getContextualThisParameterType(fn)
}

func (c *Checker) checkSoundImplicitReceiver(node *ast.Node, sig *Signature) {
	if sig.thisParameter != nil || !ast.IsCallExpression(node) && !ast.IsTaggedTemplateExpression(node) {
		return
	}
	receiver := c.soundImplicitReceiver(sig)
	if receiver == nil || receiver == c.voidType {
		return
	}
	arg := c.getThisArgumentOfCall(node)
	actual := c.getThisArgumentType(arg)
	var member *ast.Symbol
	if arg != nil {
		member = c.getResolvedSymbolOrNil(arg.Parent)
	}
	if soundOwnsMethod(member, sig) {
		return
	}
	if member != nil && sig.composite != nil && sig.composite.isUnion && actual.flags&TypeFlagsUnion != 0 {
		if core.Every(actual.AsUnionType().types, func(part *Type) bool {
			method := c.getTypeOfPropertyOfType(part, member.Name)
			if method == nil {
				return false
			}
			branch := c.getSingleCallSignature(method)
			if branch == nil || !slices.Contains(sig.composite.signatures, branch) {
				return false
			}
			required := c.soundImplicitReceiver(branch)
			return required == nil || c.isTypeRelatedTo(part, required, c.soundValueFlowRelation)
		}) {
			return
		}
	}
	c.checkSoundMethodReceiver(actual, receiver, member, sig, core.OrElse(arg, node))
}

func soundDeclaresMethod(symbol *ast.Symbol) bool {
	return symbol != nil && core.Some(symbol.Declarations, func(d *ast.Node) bool {
		return ast.IsMethodSignatureDeclaration(d) || ast.IsMethodDeclaration(d)
	})
}

func (c *Checker) soundBindsReceiver(sig *Signature) bool {
	if sig.thisParameter != nil {
		return false
	}
	if sig.composite != nil {
		return core.Every(sig.composite.signatures, c.soundBindsReceiver)
	}
	return sig.declaration != nil && ast.IsMethodSignatureDeclaration(sig.declaration) && c.soundErasesReceiver(sig)
}

func (c *Checker) soundErasesReceiver(sig *Signature) bool {
	if sig.thisParameter != nil {
		return false
	}
	if sig.composite != nil {
		return core.Every(sig.composite.signatures, c.soundErasesReceiver)
	}
	return sig.declaration != nil && soundSourceOrContract(sig.declaration) && c.soundImplicitReceiver(sig) != nil
}

func soundOwnsMethod(member *ast.Symbol, sig *Signature) bool {
	if member == nil {
		return false
	}
	if sig.composite != nil {
		return core.Every(sig.composite.signatures, func(s *Signature) bool { return soundOwnsMethod(member, s) })
	}
	return sig.declaration != nil && ast.IsMethodSignatureDeclaration(sig.declaration) && soundSourceOrContract(sig.declaration) &&
		slices.Contains(member.Declarations, sig.declaration)
}

func (c *Checker) soundOwnsReceiver(object *Type, method *Type, related func(source, target *Type) bool) bool {
	return everyType(method, func(t *Type) bool {
		return core.Every(c.getSignaturesOfType(t, SignatureKindCall), func(sig *Signature) bool {
			receiver := c.soundImplicitReceiver(sig)
			return receiver == nil || sig.declaration != nil && ast.IsMethodSignatureDeclaration(sig.declaration) ||
				object == receiver || c.isTypeDerivedFrom(object, receiver) || related(object, receiver)
		})
	})
}

func (c *Checker) soundSameReceiver(node *ast.Node, t *Type) *Type {
	if !c.sound {
		return t
	}
	parent := node.Parent
	var site, receiver *ast.Node
	switch {
	case ast.IsPropertyAccessExpression(parent) && parent.Expression() == node && ast.IsCallExpression(parent.Parent) &&
		parent.Parent.Expression() == parent && slices.Contains([]string{"call", "apply", "bind"}, parent.Name().Text()):
		site = parent.Parent
		if args := site.Arguments(); len(args) != 0 {
			receiver = args[0]
		}
	case ast.IsCallExpression(parent) && len(parent.Arguments()) >= 2 && parent.Arguments()[0] == node:
		if callee := c.getTypeOfExpression(parent.Expression()).symbol; callee != nil && c.soundReflectApply(callee.ValueDeclaration) {
			site, receiver = parent, parent.Arguments()[1]
		}
	}
	if site == nil || !someType(t, func(t *Type) bool {
		return core.Some(c.getSignaturesOfType(t, SignatureKindCall), c.soundBindsReceiver)
	}) {
		return t
	}
	if receiver != nil && ast.IsAccessExpression(node) && c.isMatchingReference(node.Expression(), receiver) {
		return c.soundWithReceiver(t, c.getTypeOfExpression(node.Expression()))
	}
	c.error(core.OrElse(receiver, site), diagnostics.Sound_mode_Colon_cannot_prove_0, "that the method runs on the object it was read from")
	return c.soundWithReceiver(t, c.anyType)
}

func (c *Checker) soundWithoutReceiver(t *Type) *Type {
	return c.soundWithReceiver(t, c.voidType)
}

func (c *Checker) soundWithReceiver(t *Type, receiver *Type) *Type {
	return c.mapType(t, func(t *Type) *Type {
		if t.flags&TypeFlagsObject == 0 {
			return t
		}
		if erased, ok := c.soundReceiverless[t]; ok && receiver == c.voidType {
			return erased
		}
		erased := t
		resolved := c.resolveStructuredTypeMembers(t)
		sigs := resolved.CallSignatures()
		if len(resolved.properties) == 0 && len(resolved.indexInfos) == 0 && len(resolved.ConstructSignatures()) == 0 &&
			core.Some(sigs, c.soundErasesReceiver) {
			erased = c.newAnonymousType(nil, nil, core.Map(sigs, func(s *Signature) *Signature {
				if !c.soundErasesReceiver(s) {
					return s
				}
				clone := c.cloneSignature(s)
				clone.thisParameter = c.newParameter("this", receiver)
				return clone
			}), nil, nil)
		}
		if receiver == c.voidType {
			c.soundReceiverless[t] = erased
		}
		return erased
	})
}

func (c *Checker) checkSoundMethodReceiver(actual, receiver *Type, member *ast.Symbol, sig *Signature, site *ast.Node) {
	if sig.thisParameter == nil && member != nil && sig.composite == nil && receiver.objectFlags&(ObjectFlagsClassOrInterface|ObjectFlagsReference) != 0 &&
		slices.Contains(member.Declarations, sig.declaration) && c.isTypeDerivedFrom(actual, receiver) {
		return
	}
	c.checkTypeRelatedToEx(actual, receiver, c.soundValueFlowRelation, site, diagnostics.The_this_context_of_type_0_is_not_assignable_to_method_s_this_of_type_1, nil)
}

func (c *Checker) soundArrayIteratorMethod(t *Type) bool {
	if t.symbol == nil || t.symbol.Flags&ast.SymbolFlagsMethod == 0 {
		return false
	}
	decl := t.symbol.ValueDeclaration
	return decl != nil && ast.IsMethodSignatureDeclaration(decl) && ast.IsInterfaceDeclaration(decl.Parent) &&
		(decl.Parent.Name().Text() == "Array" || decl.Parent.Name().Text() == "ReadonlyArray") &&
		(t.symbol.Name == "values" || t.symbol.Name == "entries" || t.symbol.Name == c.getPropertyNameForKnownSymbolName("iterator")) &&
		c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path())
}

func (c *Checker) soundNeedsIteratorOrigin(t *Type) bool {
	fn := c.getSingleCallSignature(t)
	if fn == nil || fn.thisParameter != nil || fn.declaration == nil || !ast.IsMethodSignatureDeclaration(fn.declaration) {
		return false
	}
	member := c.getSymbolOfDeclaration(fn.declaration)
	if member == nil || member.Name != c.getPropertyNameForKnownSymbolName("iterator") {
		return false
	}
	receiver := c.soundImplicitReceiver(fn)
	return receiver != nil && (c.isReferenceToType(receiver, c.getGlobalIterableType()) ||
		c.isTypeRelatedTo(c.createArrayType(c.neverType), receiver, c.soundValueFlowRelation))
}

func (c *Checker) checkSoundIteratorStore(node *ast.Node, t *Type) {
	if t.symbol == nil || t.symbol.Flags&ast.SymbolFlagsMethod == 0 || t.symbol.Name != c.getPropertyNameForKnownSymbolName("iterator") {
		return
	}
	value := node
	for ast.IsParenthesizedExpression(value.Parent) || ast.IsNonNullExpression(value.Parent) {
		value = value.Parent
	}
	parent := value.Parent
	if ast.IsCallExpression(parent) && len(parent.Arguments()) >= 2 && parent.Arguments()[0] == value {
		if sym := c.getTypeOfExpression(parent.Expression()).symbol; sym != nil && c.soundReflectApply(sym.ValueDeclaration) {
			return
		}
	}
	if ast.IsCallOrNewExpression(parent) && value != parent.Expression() ||
		ast.IsPropertyAssignment(parent) || ast.IsPropertyDeclaration(parent) || ast.IsShorthandPropertyAssignment(parent) ||
		ast.IsArrayLiteralExpression(parent) || ast.IsAssignmentExpression(parent, true) || ast.IsParameterDeclaration(parent) ||
		ast.IsArrowFunction(parent) || ast.IsReturnStatement(parent) || ast.IsYieldExpression(parent) ||
		ast.IsAssertionExpression(parent) || ast.IsSatisfiesExpression(parent) || ast.IsAwaitExpression(parent) ||
		ast.IsConditionalExpression(parent) && parent.AsConditionalExpression().Condition != value ||
		ast.IsLogicalOrCoalescingBinaryExpression(parent) || ast.IsCommaExpression(parent) && parent.AsBinaryExpression().Right == value ||
		ast.IsExportAssignment(parent) || ast.IsExportSpecifier(parent) ||
		ast.IsVariableDeclaration(parent) && (parent.Type() != nil || !ast.IsVarConst(parent.Parent) || ast.GetCombinedModifierFlags(parent)&ast.ModifierFlagsExport != 0) {
		if c.soundNeedsIteratorOrigin(t) {
			c.error(value, diagnostics.Sound_mode_Colon_cannot_prove_0, "the original receiver of the iterable method")
		}
	}
}

func (c *Checker) soundReflectApply(decl *ast.Node) bool {
	return decl != nil && ast.IsFunctionDeclaration(decl) && decl.Name() != nil && decl.Name().Text() == "apply" &&
		ast.IsModuleBlock(decl.Parent) && decl.Parent.Parent.Name().Text() == "Reflect" &&
		c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path())
}

func (c *Checker) checkSoundIteratorRebind(call *ast.Node, sig *Signature, args []*ast.Node) {
	decl := sig.declaration
	var method, arg *ast.Node
	if decl != nil && ast.IsMethodSignatureDeclaration(decl) && ast.IsInterfaceDeclaration(decl.Parent) && decl.Parent.Name().Text() == "CallableFunction" &&
		c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path()) {
		method, arg = c.getThisArgumentOfCall(call), args[0]
	} else if len(args) >= 2 && c.soundReflectApply(decl) {
		method, arg = args[0], args[1]
	}
	if method == nil || !c.soundNeedsIteratorOrigin(c.getTypeOfExpression(method)) {
		return
	}
	access := ast.SkipOuterExpressions(method, ast.OEKParentheses|ast.OEKNonNullAssertions)
	for range 16 {
		init := c.soundConstInitializer(access)
		if init == nil {
			break
		}
		access = init
	}
	if ref := c.soundStable(ast.SkipParentheses(arg)); ref != nil && ast.IsAccessExpression(access) && c.soundStable(ast.SkipParentheses(access.Expression())) == ref {
		return
	}
	c.error(arg, diagnostics.Sound_mode_Colon_cannot_prove_0, "the original receiver of the iterable method")
}

func (c *Checker) soundArrayIteratorSignature(t *Type, receiver *Type) *Type {
	if !c.soundArrayIteratorMethod(t) {
		return t
	}
	sig := c.getSingleCallSignature(t)
	if sig == nil || sig.thisParameter != nil {
		return t
	}
	result := c.getReturnTypeOfSignature(sig)
	if result.objectFlags&ObjectFlagsReference == 0 || result.symbol == nil || result.symbol.Name != "ArrayIterator" {
		return t
	}
	element := c.getTypeArguments(result)[0]
	entries := t.symbol.Name == "entries"
	if entries {
		if !isTupleType(element) || len(c.getTypeArguments(element)) != 2 {
			return t
		}
		element = c.getTypeArguments(element)[1]
	}
	value := c.getUnionType([]*Type{element, c.undefinedType})
	if entries {
		value = c.createTupleType([]*Type{c.numberType, value})
	}
	checked := c.cloneSignature(sig)
	if receiver == nil {
		receiver = c.createArrayTypeEx(element, true)
	}
	checked.thisParameter = c.newParameter(ast.InternalSymbolNameThis, receiver)
	checked.resolvedReturnType = c.createTypeReference(result.Target(), []*Type{value})
	return c.getOrCreateTypeFromSignature(checked)
}

func (c *Checker) soundSparseArray(t *Type) bool {
	if t.flags&TypeFlagsInstantiableNonPrimitive != 0 {
		t = c.getBaseConstraintOrType(t)
	}
	if t.flags&TypeFlagsUnion != 0 {
		return someType(t, c.soundSparseArray)
	}
	if isTupleType(t) {
		return t.TargetTupleType().combinedFlags&ElementFlagsVariable != 0
	}
	return c.isArrayType(t) || c.hasBaseType(t, c.globalArrayType) || c.hasBaseType(t, c.globalReadonlyArrayType)
}

func (c *Checker) soundSparseIteration(input *Type, site *ast.Node) bool {
	if !c.soundSparseArray(input) {
		return false
	}
	if site == nil {
		return true
	}
	site = ast.SkipParentheses(site)
	if ast.IsConditionalExpression(site) {
		branch := site.AsConditionalExpression()
		return c.soundSparseIteration(c.getTypeOfExpression(branch.WhenTrue), branch.WhenTrue) ||
			c.soundSparseIteration(c.getTypeOfExpression(branch.WhenFalse), branch.WhenFalse)
	}
	if literal := core.OrElse(c.soundFrozenInput(site), site); ast.IsArrayLiteralExpression(literal) {
		return slices.ContainsFunc(literal.Elements(), func(n *ast.Node) bool {
			return ast.IsOmittedExpression(n) || ast.IsSpreadElement(n)
		})
	}
	return !c.soundDenseSequence(site)
}

func (c *Checker) soundSetElement(node *ast.Node, sig *Signature, input *Type) *Type {
	if !ast.IsNewExpression(node) || !ast.IsIdentifier(node.Expression()) || node.Expression().Text() != "Set" ||
		!c.soundProtectedGlobal(c.getResolvedSymbol(node.Expression())) || sig.declaration == nil ||
		!c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sig.declaration).Path()) {
		return nil
	}
	if !everyType(input, func(t *Type) bool {
		if !isTupleType(t) && !c.soundSparseArray(t) {
			return false
		}
		method := c.getTypeOfPropertyOfType(t, c.getPropertyNameForKnownSymbolName("iterator"))
		return method != nil && c.soundArrayIteratorMethod(method) && c.getSingleCallSignature(method) != nil
	}) {
		return nil
	}
	result := c.getReturnTypeOfSignature(sig)
	if result.objectFlags&ObjectFlagsReference != 0 && result.symbol != nil && result.symbol.Name == "Set" {
		return c.getTypeArguments(result)[0]
	}
	return nil
}

func (c *Checker) forEachSoundIterator(input *Type, use IterationUse, check func(*Type, *ast.Symbol, *Signature), visit func(*Type, *IterationTypesResolver)) {
	walk := func(actual *Type, resolver *IterationTypesResolver) bool {
		member := c.getPropertyOfType(actual, c.getPropertyNameForKnownSymbolName(resolver.iteratorSymbolName))
		if member == nil {
			return false
		}
		method := c.getTypeOfSymbol(member)
		forEachType(method, func(branch *Type) {
			for _, sig := range c.getSignaturesOfType(branch, SignatureKindCall) {
				if c.getMinArgumentCount(sig) != 0 {
					continue
				}
				if check != nil {
					check(actual, member, sig)
				}
				forEachType(c.getReturnTypeOfSignature(sig), func(iterator *Type) { visit(iterator, resolver) })
			}
		})
		return member.Flags&ast.SymbolFlagsOptional == 0 && !c.hasTypeFacts(method, TypeFactsEQUndefinedOrNull)
	}
	forEachType(input, func(actual *Type) {
		if use&IterationUseAllowsAsyncIterablesFlag != 0 && walk(actual, c.asyncIterationTypesResolver) {
			return
		}
		walk(actual, c.syncIterationTypesResolver)
	})
}

func (c *Checker) soundDelegatedNextType(input *Type, use IterationUse, next *Type) *Type {
	var inputs []*Type
	c.forEachSoundIterator(input, use, nil, func(iterator *Type, resolver *IterationTypesResolver) {
		t := c.getIterationTypesOfMethod(iterator, resolver, "next", nil, nil).nextType
		if t != nil && !IsTypeAny(t) {
			inputs = append(inputs, t)
		}
	})
	if len(inputs) == 0 {
		return next
	}
	return c.getIntersectionType(inputs)
}

func (c *Checker) checkSoundIterationReceivers(input *Type, use IterationUse, site *ast.Node) {
	check := func(actual *Type, member *ast.Symbol, sig *Signature) {
		receiver := c.getThisTypeOfSignature(sig)
		if receiver == nil {
			receiver = c.soundImplicitReceiver(sig)
		}
		if receiver != nil && receiver != c.voidType {
			c.checkSoundMethodReceiver(actual, receiver, member, sig, site)
		}
	}
	c.forEachSoundIterator(input, use, check, func(iterator *Type, _ *IterationTypesResolver) {
		method := func(name string) {
			if member := c.getPropertyOfType(iterator, name); member != nil {
				forEachType(c.getTypeOfSymbol(member), func(branch *Type) {
					for _, sig := range c.getSignaturesOfType(branch, SignatureKindCall) {
						check(iterator, member, sig)
					}
				})
			}
		}
		method("next")
		if use&(IterationUseYieldStarFlag|IterationUseForOfFlag|IterationUseDestructuringFlag) != 0 {
			method("return")
		}
		if use&IterationUseYieldStarFlag != 0 {
			method("throw")
		}
	})
}

func soundIgnoresExtraArguments(fn *ast.Node) bool {
	if !ast.IsFunctionLikeDeclaration(fn) || fn.Body() == nil || hasRestParameter(fn) {
		return false
	}
	if ast.IsArrowFunction(fn) {
		return true
	}
	var observesArgs func(*ast.Node) bool
	observesArgs = func(node *ast.Node) bool {
		if ast.IsIdentifier(node) {
			return node.Text() == "arguments" || node.Text() == "eval"
		}
		return node.ForEachChild(observesArgs)
	}
	return !fn.ForEachChild(observesArgs)
}

func (c *Checker) soundProtectedGlobal(sym *ast.Symbol) bool {
	if sym == nil || sym.ValueDeclaration == nil {
		return false
	}
	switch sym.Name {
	case "Object", "Symbol", "Boolean", "Number", "String", "Set", "Promise":
		return sym == c.getGlobalSymbol(sym.Name, ast.SymbolFlagsValue, nil) &&
			c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sym.ValueDeclaration).Path())
	}
	return false
}

func (c *Checker) soundConversion(sym *ast.Symbol) bool {
	return sym != nil && (sym.Name == "Boolean" || sym.Name == "Number" || sym.Name == "String") && c.soundProtectedGlobal(sym)
}

func (c *Checker) soundProtectedBuiltin(sym *ast.Symbol) bool {
	if sym != nil && (sym.Name == "create" || sym.Name == "assign" || sym.Name == "defineProperty" || sym.Name == "hasOwn") {
		decl := sym.ValueDeclaration
		return decl != nil && ast.IsMethodSignatureDeclaration(decl) && ast.IsInterfaceDeclaration(decl.Parent) && decl.Parent.Name().Text() == "ObjectConstructor" &&
			c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path())
	}
	return c.soundProtectedGlobal(sym)
}

func (c *Checker) soundObjectCall(call *ast.Node, name string) bool {
	if !ast.IsCallExpression(call) || !ast.IsPropertyAccessExpression(call.Expression()) || call.Expression().Name().Text() != name {
		return false
	}
	obj := call.Expression().Expression()
	if !ast.IsIdentifier(obj) || obj.Text() != "Object" {
		return false
	}
	sym := c.getResolvedSymbol(obj)
	if !c.soundProtectedGlobal(sym) {
		return false
	}
	method := c.getPropertyOfType(c.getTypeOfSymbol(sym), name)
	return c.soundProtectedBuiltin(method) && !slices.ContainsFunc(method.Declarations, func(d *ast.Node) bool {
		return !c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(d).Path())
	})
}

func (c *Checker) soundCreatedTarget(call *ast.Node) *ast.Node {
	if !c.soundObjectCall(call, "assign") || len(call.Arguments()) == 0 {
		return nil
	}
	target := ast.SkipParentheses(call.Arguments()[0])
	if c.soundObjectCall(target, "create") {
		return target
	}
	return nil
}

func (c *Checker) soundGetterDescriptor(call *ast.Node) *ast.Node {
	if !c.soundObjectCall(call, "defineProperty") || len(call.TypeArguments()) != 0 || len(call.Arguments()) != 3 {
		return nil
	}
	args := call.Arguments()
	if !ast.IsStringLiteralLike(args[1]) || !ast.IsObjectLiteralExpression(args[2]) || len(args[2].Properties()) != 1 {
		return nil
	}
	get := args[2].Properties()[0]
	if !ast.IsMethodDeclaration(get) || !ast.IsIdentifier(get.Name()) || get.Name().Text() != "get" ||
		ast.GetFunctionFlags(get) != ast.FunctionFlagsNormal || len(get.Parameters()) != 0 || get.Body() == nil {
		return nil
	}
	return get
}

func (c *Checker) soundFreshObjectWrite(call *ast.Node) bool {
	var key *ast.Node
	if getter := c.soundGetterDescriptor(call); getter != nil {
		body := getter.Body().Statements()
		if len(body) != 1 || !ast.IsReturnStatement(body[0]) || body[0].Expression() == nil {
			return false
		}
		value := ast.SkipParentheses(body[0].Expression())
		if !ast.IsStringOrNumericLiteralLike(value) && !ast.IsBooleanLiteral(value) && value.Kind != ast.KindNullKeyword {
			return false
		}
		key = call.Arguments()[1]
		call = call.Arguments()[0]
	}
	if !c.soundObjectCall(call, "assign") || len(call.Arguments()) == 0 || len(call.TypeArguments()) != 0 {
		return false
	}
	target := ast.SkipParentheses(call.Arguments()[0])
	proto := target
	if c.soundObjectCall(target, "create") && len(target.Arguments()) == 1 {
		proto = ast.SkipParentheses(target.Arguments()[0])
		if proto.Kind == ast.KindNullKeyword {
			return key == nil && c.soundNullAssignRead(call)
		}
	} else if key != nil || !ast.IsObjectLiteralExpression(target) || len(target.Properties()) != 0 {
		return false
	}
	inherited := make(map[string]*ast.Node)
	own := make(map[string]*ast.Node)
	for _, arg := range call.Arguments()[1:] {
		arg = ast.SkipParentheses(arg)
		if !ast.IsObjectLiteralExpression(target) || len(own) == 0 {
			if !c.soundAssignFields(arg, own, nil, false) {
				return false
			}
			continue
		}
		next := make(map[string]*ast.Node)
		if !c.soundAssignFields(arg, next, nil, false) {
			return false
		}
		for name, field := range next {
			if prior := own[name]; prior != nil {
				if !ast.IsObjectLiteralExpression(prior.Parent) || !ast.IsObjectLiteralExpression(field.Parent) {
					return false
				}
				t := c.soundAssignPrimitive(prior.Parent, name)
				if t == nil || t != c.soundAssignPrimitive(field.Parent, name) {
					return false
				}
			}
			own[name] = field
		}
	}
	var hooks []*ast.Node
	if !c.soundAssignFields(c.soundLiteralOrigin(proto), inherited, &hooks, true) {
		return false
	}
	if key != nil {
		name := key.Text()
		if own[name] != nil || inherited[name] != nil || name == "__proto__" || name == "then" || name == "toJSON" ||
			c.getPropertyOfObjectType(c.globalObjectType, name) != nil {
			return false
		}
		own[name] = key
	}
	if !ast.IsObjectLiteralExpression(proto) {
		for name := range own {
			if inherited[name] != nil {
				if !c.soundUnexposedPrototype(proto, call) {
					return false
				}
				break
			}
		}
	}
	text := core.OrElse(own["toString"], inherited["toString"])
	json := core.OrElse(own["toJSON"], inherited["toJSON"])
	var formatter *SoundFormatter
	if text != nil {
		if ast.GetSourceFileOfNode(text) == ast.GetSourceFileOfNode(call) {
			formatter = c.soundProjectedFormatter(text, own)
		}
		if formatter == nil && !c.soundPrototypeMethod(text, "toString", own, inherited) {
			return false
		}
	}
	delegates := formatter != nil && json != nil && c.soundStringDelegate(json, "toString")
	if json != nil && !delegates && !c.soundPrototypeMethod(json, "toJSON", own, inherited) {
		return false
	}
	for _, hook := range hooks {
		if !(delegates && c.soundStringDelegate(hook, "toJSON")) && !c.soundPrototypeMethod(hook, "symbol", own, inherited) {
			return false
		}
	}
	if formatter != nil {
		if c.soundFormatters == nil {
			c.soundFormatters = make(map[*ast.Node]*SoundFormatter)
		}
		c.soundFormatters[call] = formatter
	}
	return true
}

func (c *Checker) soundAssignSource(arg *ast.Node) *ast.Node {
	decl := c.soundConstDeclaration(c.getResolvedSymbol(arg))
	if decl == nil || decl.Type() != nil || !ast.IsIdentifier(decl.Name()) || !ast.IsVariableStatement(decl.Parent.Parent) ||
		ast.GetCombinedModifierFlags(decl)&ast.ModifierFlagsExport != 0 || decl.End() >= arg.Pos() ||
		ast.GetSourceFileOfNode(decl) != ast.GetSourceFileOfNode(arg) || ast.GetContainingFunction(decl) != ast.GetContainingFunction(arg) {
		return nil
	}
	literal := ast.SkipParentheses(decl.Initializer())
	scope := decl.Parent.Parent.Parent
	if !ast.IsObjectLiteralExpression(literal) || !ast.IsBlock(scope) && !ast.IsSourceFile(scope) {
		return nil
	}
	if ast.IsSourceFile(scope) && !ast.IsExternalModule(scope.AsSourceFile()) {
		for _, file := range c.program.SourceFiles() {
			if file.AsNode() != scope && !file.IsDeclarationFile && !ast.IsExternalModule(file) {
				return nil
			}
		}
	}
	var otherUse func(*ast.Node) bool
	otherUse = func(n *ast.Node) bool {
		return ast.IsIdentifier(n) && n.Text() == arg.Text() && n != decl.Name() && n != arg || n.ForEachChild(otherUse)
	}
	if scope.ForEachChild(otherUse) {
		return nil
	}
	return literal
}

func (c *Checker) soundParameterFields(id *ast.Node) []*ast.Node {
	if !ast.IsIdentifier(id) {
		return nil
	}
	fn := ast.GetContainingFunction(id)
	if fn == nil || !ast.IsArrowFunction(fn) || len(fn.Parameters()) != 1 || !ast.IsVariableDeclaration(fn.Parent) ||
		ast.GetFunctionFlags(fn) != ast.FunctionFlagsNormal {
		return nil
	}
	decl, param := fn.Parent, fn.Parameters()[0]
	if !ast.IsVarConst(decl.Parent) || !ast.IsIdentifier(decl.Name()) || decl.Type() != nil || !ast.IsVariableStatement(decl.Parent.Parent) ||
		!ast.IsSourceFile(decl.Parent.Parent.Parent) || !ast.IsExternalModule(ast.GetSourceFileOfNode(decl)) ||
		ast.GetCombinedModifierFlags(decl)&ast.ModifierFlagsExport != 0 || !ast.IsIdentifier(param.Name()) ||
		c.getResolvedSymbol(id).ValueDeclaration != param || param.Initializer() != nil || hasDotDotDotToken(param) ||
		param.Type() == nil || !ast.IsTypeLiteralNode(param.Type()) {
		return nil
	}
	write := id
	if ast.IsSpreadAssignment(id.Parent) {
		write = id.Parent.Parent
	}
	if c.soundObjectCall(write.Parent, "assign") {
		write = write.Parent
	}
	if write != fn.Body() {
		binding := write.Parent
		if !ast.IsBlock(fn.Body()) || len(fn.Body().Statements()) == 0 || !ast.IsVariableDeclaration(binding) ||
			!ast.IsVariableDeclarationList(binding.Parent) || !ast.IsVarConst(binding) || binding.Initializer() != write ||
			binding.Parent.Parent != fn.Body().Statements()[0] || binding.Parent.AsVariableDeclarationList().Declarations.Nodes[0] != binding {
			return nil
		}
	}
	members := param.Type().Members()
	keys := make(map[string]bool, len(members))
	for _, p := range members {
		if !ast.IsPropertySignatureDeclaration(p) || !hasReadonlyModifier(p) || !ast.IsIdentifier(p.Name()) || p.Name().Text() == "__proto__" {
			return nil
		}
		keys[p.Name().Text()] = true
	}
	called := false
	var invalid func(*ast.Node) bool
	invalid = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) {
			if n.Text() == id.Text() && n != id && n != param.Name() && n.Pos() >= fn.Body().Pos() && n.End() <= fn.Body().End() {
				if n.Pos() < id.End() || !ast.IsPropertyAccessExpression(n.Parent) || n.Parent.Expression() != n ||
					ast.GetContainingFunction(n) != fn || getAssignmentTargetKind(n.Parent) != AssignmentKindNone ||
					ast.IsDeleteExpression(n.Parent.Parent) || c.isMethodAccessForCall(n.Parent) {
					return true
				}
			}
			if n.Text() == decl.Name().Text() && n != decl.Name() {
				call := n.Parent
				if !ast.IsCallExpression(call) || call.Expression() != n || len(call.Arguments()) != 1 {
					return true
				}
				arg := ast.SkipParentheses(call.Arguments()[0])
				if !ast.IsObjectLiteralExpression(arg) || len(arg.Properties()) != len(keys) {
					return true
				}
				seen := make(map[string]bool, len(keys))
				for _, p := range arg.Properties() {
					if !ast.IsPropertyAssignment(p) && !ast.IsShorthandPropertyAssignment(p) || !ast.IsIdentifier(p.Name()) ||
						!keys[p.Name().Text()] || seen[p.Name().Text()] {
						return true
					}
					seen[p.Name().Text()] = true
				}
				called = true
			}
		}
		return n.ForEachChild(invalid)
	}
	if decl.Parent.Parent.Parent.ForEachChild(invalid) || !called {
		return nil
	}
	return members
}

func (c *Checker) soundAssignPrimitive(source *ast.Node, name string) *Type {
	t := c.getTypeOfPropertyOfType(c.getTypeOfExpression(source), name)
	if t == c.stringType || t == c.numberType || t == c.booleanType {
		return t
	}
	if t != nil && t.flags&TypeFlagsBooleanLiteral != 0 && ast.IsObjectLiteralExpression(source) {
		if context := c.getContextualType(source, ContextFlagsNone); context != nil && c.getTypeOfPropertyOfType(context, name) == c.booleanType {
			return c.booleanType
		}
	}
	return nil
}

func (c *Checker) soundNullAssignRead(call *ast.Node) bool {
	access := ast.WalkUpParenthesizedExpressions(call.Parent)
	if !ast.IsPropertyAccessExpression(access) || getAssignmentTargetKind(access) != AssignmentKindNone || ast.IsDeleteExpression(access.Parent) {
		return false
	}
	name := access.Name().Text()
	var result *Type
	for _, arg := range call.Arguments()[1:] {
		fields := make(map[string]*ast.Node)
		if !c.soundAssignFields(ast.SkipParentheses(arg), fields, nil, false) {
			return false
		}
		if fields[name] != nil {
			t := c.soundAssignPrimitive(arg, name)
			if t == nil || result != nil && result != t {
				return false
			}
			result = t
		}
	}
	return result != nil
}

type SoundFormatter struct {
	Method          *ast.Node
	MayInvokeGetter bool
}

func (c *Checker) SoundFormatterForCall(call *ast.Node) *SoundFormatter {
	return c.soundFormatters[call]
}

func (c *Checker) soundAssignFields(literal *ast.Node, fields map[string]*ast.Node, hooks *[]*ast.Node, allowSpread bool) bool {
	if hooks == nil && ast.IsIdentifier(literal) {
		if source := c.soundAssignSource(literal); source != nil {
			literal = source
		} else {
			members := c.soundParameterFields(literal)
			if len(members) == 0 {
				return false
			}
			for _, m := range members {
				name := m.Name().Text()
				if fields[name] != nil || name == "then" || name == "toJSON" || c.getPropertyOfObjectType(c.globalObjectType, name) != nil {
					return false
				}
				fields[name] = m
			}
			return true
		}
	}
	if !ast.IsObjectLiteralExpression(literal) {
		return false
	}
	for _, p := range literal.Properties() {
		if hooks == nil && ast.IsSpreadAssignment(p) && ast.IsIdentifier(p.Expression()) {
			if !c.soundAssignFields(p.Expression(), fields, nil, false) {
				return false
			}
			continue
		}
		if allowSpread && ast.IsSpreadAssignment(p) {
			base := c.soundPrototypeSpread(ast.SkipParentheses(p.Expression()))
			if base == nil || !c.soundAssignFields(base, fields, hooks, false) {
				return false
			}
			continue
		}
		if p.Name() == nil || ast.IsAccessor(p) {
			return false
		}
		name, known := c.getEffectivePropertyNameForPropertyNameNode(p.Name())
		if !known || hooks == nil && fields[name] != nil || name == "__proto__" || name == "then" ||
			name != "toString" && c.getPropertyOfObjectType(c.globalObjectType, name) != nil {
			return false
		}
		if ast.IsComputedPropertyName(p.Name()) && c.getTypeOfExpression(p.Name().Expression()).flags&TypeFlagsUniqueESSymbol != 0 {
			key := ast.SkipParentheses(p.Name().Expression())
			if hooks != nil && name == c.getPropertyNameForKnownSymbolName("iterator") {
				if !c.soundPrototypeMethod(p, "iterator", nil, nil) {
					return false
				}
			} else {
				init := c.soundConstInitializer(key)
				if init == nil || !c.isSymbolOrSymbolForCall(init) || hooks == nil && c.soundStable(key) == nil {
					return false
				}
				if !ast.IsIdentifier(init.Expression()) {
					if hooks == nil {
						return false
					}
					*hooks = append(*hooks, p)
				}
			}
		}
		fields[name] = p
	}
	return true
}

func (c *Checker) soundConstDeclaration(sym *ast.Symbol) *ast.Node {
	sym = c.resolveSymbol(c.getExportSymbolOfValueSymbolIfExported(sym))
	if c.unverifiedModule(sym) {
		return nil
	}
	decl := sym.ValueDeclaration
	if !ast.IsVariableDeclaration(decl) || !ast.IsVarConst(decl.Parent) || decl.Initializer() == nil {
		return nil
	}
	return decl
}

func (c *Checker) soundConstInitializer(id *ast.Node) *ast.Node {
	if !ast.IsIdentifier(id) {
		return nil
	}
	decl := c.soundConstDeclaration(c.getResolvedSymbol(id))
	if decl == nil || decl.Type() != nil {
		return nil
	}
	return ast.SkipParentheses(decl.Initializer())
}

func (c *Checker) soundPrototypeSpread(expr *ast.Node) *ast.Node {
	switch {
	case ast.IsObjectLiteralExpression(expr):
		return expr
	case ast.IsCallExpression(expr):
		fn := c.soundConstInitializer(expr.Expression())
		if fn == nil || !ast.IsArrowFunction(fn) || ast.GetFunctionFlags(fn) != ast.FunctionFlagsNormal ||
			fn.Type() != nil || len(fn.TypeParameters()) != 0 {
			return nil
		}
		return ast.SkipParentheses(fn.Body())
	case ast.IsIdentifier(expr):
		if init := c.soundConstInitializer(expr); init != nil {
			return init
		}
	}
	return c.soundMethodSpread(expr)
}

func (c *Checker) soundBinding(expr *ast.Node) *ast.Symbol {
	if ast.IsIdentifier(expr) {
		return c.getResolvedSymbol(expr)
	}
	if ast.IsPropertyAccessExpression(expr) && ast.IsIdentifier(expr.Expression()) {
		ns := c.getResolvedSymbol(expr.Expression())
		if len(ns.Declarations) == 1 && ast.IsNamespaceImport(ns.Declarations[0]) {
			return c.getPropertyOfType(c.getTypeOfExpression(expr.Expression()), expr.Name().Text())
		}
	}
	return nil
}

func (c *Checker) soundMethodSpread(expr *ast.Node) *ast.Node {
	sym := c.soundBinding(expr)
	if sym == nil {
		return nil
	}
	decl := c.soundConstDeclaration(sym)
	if decl == nil || decl.Type() == nil {
		return nil
	}
	base := ast.SkipParentheses(decl.Initializer())
	view := c.getTypeOfSymbol(sym)
	if !ast.IsObjectLiteralExpression(base) || view.flags&TypeFlagsObject == 0 || len(c.getIndexInfosOfType(view)) != 0 ||
		len(c.getPropertiesOfType(view)) != len(base.Properties()) {
		return nil
	}
	for _, p := range base.Properties() {
		if !ast.IsMethodDeclaration(p) {
			return nil
		}
		name, known := c.getEffectivePropertyNameForPropertyNameNode(p.Name())
		if !known || ast.IsComputedPropertyName(p.Name()) && !isLateBoundName(name) {
			return nil
		}
		prop := c.getPropertyOfObjectType(view, name)
		if prop == nil || prop.Flags&(ast.SymbolFlagsMethod|ast.SymbolFlagsOptional) != ast.SymbolFlagsMethod {
			return nil
		}
	}
	return base
}

func (c *Checker) soundUnexposedPrototype(proto, call *ast.Node) bool {
	file := ast.GetSourceFileOfNode(proto)
	if !ast.IsIdentifier(proto) || !ast.IsExternalModule(file) {
		return false
	}
	container := call.Parent
	if ast.IsCallExpression(container) && len(container.Arguments()) != 0 && container.Arguments()[0] == call {
		container = container.Parent
	}
	if !ast.IsVariableDeclaration(container) || !ast.IsSourceFile(container.Parent.Parent.Parent) {
		return false
	}
	private := func(decl *ast.Node) bool {
		return decl != nil && ast.IsVariableDeclaration(decl) && ast.IsIdentifier(decl.Name()) && ast.IsVarConst(decl.Parent) &&
			ast.IsSourceFile(decl.Parent.Parent.Parent) && ast.GetCombinedModifierFlags(decl)&ast.ModifierFlagsExport == 0
	}
	decl := c.getResolvedSymbol(proto).ValueDeclaration
	if !private(decl) {
		return false
	}
	var previous *ast.Node
	var escaped func(*ast.Node) bool
	escaped = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) && n.Text() == decl.Name().Text() && n != decl.Name() && n != proto {
			if ast.IsExportSpecifier(n.Parent) || ast.GetContainingFunction(n) != nil {
				return true
			}
			if n.Pos() < call.End() {
				create := n.Parent
				assign := create.Parent
				if previous != nil || !ast.IsCallExpression(create) || len(create.Arguments()) != 1 || !ast.IsCallExpression(assign) ||
					c.soundCreatedTarget(assign) != create {
					return true
				}
				owner := assign.Parent
				if c.soundGetterDescriptor(owner) != nil && owner.Arguments()[0] == assign {
					owner = owner.Parent
				}
				if !private(owner) || owner.End() >= call.Pos() {
					return true
				}
				previous = owner
			}
		}
		return n.ForEachChild(escaped)
	}
	if file.AsNode().ForEachChild(escaped) {
		return false
	}
	if previous == nil {
		return true
	}
	decl = previous
	return !file.AsNode().ForEachChild(escaped)
}

func soundPrototypeResult(method *ast.Node) *ast.Node {
	if !ast.IsMethodDeclaration(method) || ast.GetFunctionFlags(method) != ast.FunctionFlagsNormal ||
		!soundIgnoresExtraArguments(method) || len(method.Parameters()) != 0 && (len(method.Parameters()) != 1 || ast.GetThisParameter(method) == nil) {
		return nil
	}
	stmts := method.Body().Statements()
	if len(stmts) != 1 || !ast.IsReturnStatement(stmts[0]) || stmts[0].Expression() == nil {
		return nil
	}
	return ast.SkipParentheses(stmts[0].Expression())
}

func (c *Checker) soundStringDelegate(method *ast.Node, name string) bool {
	call := soundPrototypeResult(method)
	return call != nil && ast.IsCallExpression(call) && len(call.Arguments()) == 0 && len(call.TypeArguments()) == 0 &&
		ast.IsPropertyAccessExpression(call.Expression()) && call.Expression().Expression().Kind == ast.KindThisKeyword &&
		call.Expression().Name().Text() == name && c.getNonCircularReturnTypeOfSignature(c.getSignatureFromDeclaration(method)) == c.stringType
}

func (c *Checker) soundFormatterHelper(call *ast.Node) bool {
	sym := c.soundBinding(call.Expression())
	if sym == nil || len(call.TypeArguments()) != 0 {
		return false
	}
	decl := c.soundConstDeclaration(sym)
	if decl == nil || decl.Type() != nil {
		return false
	}
	fn := ast.SkipParentheses(decl.Initializer())
	if !ast.IsArrowFunction(fn) || ast.GetFunctionFlags(fn) != ast.FunctionFlagsNormal || len(fn.TypeParameters()) != 0 ||
		len(fn.Parameters()) != 1 || !ast.IsIdentifier(fn.Parameters()[0].Name()) || !c.soundFixedCall(c.getSignatureFromDeclaration(fn), 1) {
		return false
	}
	if ast.GetSourceFileOfNode(fn) != ast.GetSourceFileOfNode(call) {
		return true
	}
	param := fn.Parameters()[0].Name().Text()
	var captures ast.Visitor
	captures = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) {
			return n.Text() != param && !((ast.IsPropertyAccessExpression(n.Parent) || ast.IsPropertyAssignment(n.Parent)) && n.Parent.Name() == n)
		}
		return n.Kind == ast.KindThisKeyword || n.Kind == ast.KindSuperKeyword || ast.IsFunctionLikeDeclaration(n) || n.ForEachChild(captures)
	}
	return !captures(fn.Body())
}

func (c *Checker) soundProjectedFormatter(method *ast.Node, own map[string]*ast.Node) *SoundFormatter {
	call := soundPrototypeResult(method)
	if call == nil || !ast.IsCallExpression(call) || len(call.TypeArguments()) != 0 || len(call.Arguments()) != 1 ||
		call.Arguments()[0].Kind != ast.KindThisKeyword || ast.GetThisParameter(method) == nil {
		return nil
	}
	fn := c.soundConstInitializer(call.Expression())
	if fn == nil || ast.GetSourceFileOfNode(fn) != ast.GetSourceFileOfNode(method) ||
		!ast.IsArrowFunction(fn) || ast.GetFunctionFlags(fn) != ast.FunctionFlagsNormal || len(fn.TypeParameters()) != 0 ||
		len(fn.Parameters()) != 1 || !ast.IsIdentifier(fn.Parameters()[0].Name()) || fn.Parameters()[0].Type() == nil {
		return nil
	}
	sig := c.getSignatureFromDeclaration(fn)
	if !c.soundFixedCall(sig, 1) || c.getNonCircularReturnTypeOfSignature(sig) != c.stringType ||
		c.getNonCircularReturnTypeOfSignature(c.getSignatureFromDeclaration(method)) != c.stringType {
		return nil
	}
	view := c.getTypeAtPosition(sig, 0)
	if view.flags&TypeFlagsObject == 0 {
		return nil
	}
	formatter := &SoundFormatter{Method: method}
	primitive := func(t *Type) bool {
		return t.flags&(TypeFlagsStringLike|TypeFlagsNumberLike|TypeFlagsBooleanLike|TypeFlagsBigIntLike|TypeFlagsNull|TypeFlagsUndefined) != 0
	}
	param := fn.Parameters()[0].Name().Text()
	projection := func(expr *ast.Node) bool {
		if !everyType(c.getTypeOfExpression(expr), primitive) {
			return false
		}
		if ast.IsCallExpression(expr) && len(expr.Arguments()) == 1 {
			if !c.soundFormatterHelper(expr) {
				return false
			}
			expr = expr.Arguments()[0]
			if !everyType(c.getTypeOfExpression(expr), primitive) {
				formatter.MayInvokeGetter = true
			}
		}
		if !ast.IsPropertyAccessExpression(expr) || !ast.IsIdentifier(expr.Expression()) || expr.Expression().Text() != param {
			return false
		}
		name := expr.Name().Text()
		prop := c.getPropertyOfObjectType(view, name)
		return prop != nil && c.isReadonlySymbol(prop) && c.soundAssignedField(own[name], name, c.getTypeOfSymbol(prop))
	}
	body := ast.SkipParentheses(fn.Body())
	if ast.IsTemplateExpression(body) {
		for _, span := range body.AsTemplateExpression().TemplateSpans.Nodes {
			if !projection(span.Expression()) {
				return nil
			}
		}
	} else if !projection(body) {
		return nil
	}
	return formatter
}

func (c *Checker) soundPrototypeMethod(method *ast.Node, name string, own, inherited map[string]*ast.Node) bool {
	result := soundPrototypeResult(method)
	if result == nil {
		return false
	}
	var unsafe func(*ast.Node) bool
	unsafe = func(n *ast.Node) bool {
		if n.Kind == ast.KindSuperKeyword || ast.IsFunctionLikeDeclaration(n) {
			return true
		}
		if n.Kind != ast.KindThisKeyword {
			return n.ForEachChild(unsafe)
		}
		parent := ast.WalkUpParenthesizedExpressions(n.Parent)
		if ast.IsPropertyAccessExpression(parent) {
			field := parent.Name().Text()
			parent = ast.WalkUpParenthesizedExpressions(parent.Parent)
			if field == "toJSON" && ast.IsCallExpression(parent) && len(parent.Arguments()) == 0 &&
				(own["toJSON"] != nil || inherited["toJSON"] != nil) {
				if name == "symbol" && parent == result {
					return own["toJSON"] == nil && c.getReturnTypeOfSignature(c.getSignatureFromDeclaration(method)) != c.unknownType
				}
				if name == "toString" && parent.Parent == result && c.soundUnknownArgument(result, false) && result.Arguments()[0] == parent {
					return false
				}
			}
			if name == "toJSON" && ast.IsPropertyAssignment(parent) && parent.Parent == result {
				return !c.soundPrototypeRead(method, field, own[field], inherited[field])
			}
		}
		return !c.soundUnknownArgument(parent, name == "iterator" && parent == result)
	}
	if unsafe(result) {
		return false
	}
	if name == "toString" || name == "iterator" {
		t := c.getReturnTypeOfSignature(c.getSignatureFromDeclaration(method))
		if name == "toString" {
			return !IsTypeAny(t) && c.isTypeAssignableTo(t, c.stringType)
		}
		iteration := c.getIterationTypesOfIterator(t, c.syncIterationTypesResolver, nil, nil)
		return !IsTypeAny(t) && iteration.hasTypes()
	}
	return true
}

func (c *Checker) soundPrototypeRead(method *ast.Node, field string, own, inherited *ast.Node) bool {
	receiver := c.getThisTypeOfSignature(c.getSignatureFromDeclaration(method))
	if receiver == nil || receiver.flags&TypeFlagsObject == 0 {
		return false
	}
	prop := c.getPropertyOfObjectType(receiver, field)
	if prop == nil {
		return false
	}
	expected := c.getTypeOfSymbol(prop)
	if own != nil && ast.IsPropertyAssignment(own) && ast.IsStringLiteralLike(own.Initializer()) {
		return c.isTypeRelatedTo(c.getStringLiteralType(own.Initializer().Text()), expected, c.soundValueFlowRelation)
	}
	if !c.isReadonlySymbol(prop) {
		return false
	}
	if own == nil {
		return prop.Flags&ast.SymbolFlagsOptional != 0 && inherited == nil && field != "__proto__" &&
			c.getPropertyOfObjectType(c.globalObjectType, field) == nil
	}
	return c.soundAssignedField(own, field, expected)
}

func (c *Checker) soundAssignedField(own *ast.Node, field string, expected *Type) bool {
	if own == nil || !ast.IsShorthandPropertyAssignment(own) && !ast.IsPropertyAssignment(own) {
		return false
	}
	actual := c.getTypeOfPropertyOfType(c.getWidenedType(c.getTypeOfExpression(own.Parent)), field)
	return actual != nil && !IsTypeAny(actual) && c.isTypeRelatedTo(actual, expected, c.soundValueFlowRelation)
}

func (c *Checker) soundUnknownArgument(call *ast.Node, iterator bool) bool {
	kind := SignatureKindCall
	if iterator && ast.IsNewExpression(call) {
		kind = SignatureKindConstruct
	} else if !ast.IsCallExpression(call) {
		return false
	}
	if !ast.IsIdentifier(call.Expression()) || len(call.TypeArguments()) != 0 || len(call.Arguments()) != 1 {
		return false
	}
	sig := c.getSingleSignature(c.getTypeOfExpression(call.Expression()), kind, true)
	if sig == nil || sig.declaration == nil || ast.IsInJSFile(sig.declaration) || ast.GetSourceFileOfNode(sig.declaration).IsDeclarationFile ||
		sig.thisParameter != nil || soundConstrained(sig.declaration) || len(sig.parameters) == 0 {
		return false
	}
	t := c.getTypeAtPosition(sig, 0)
	return t == c.unknownType || kind == SignatureKindConstruct && slices.Contains(sig.typeParameters, t) && c.getConstraintOfTypeParameter(t) == nil
}

func (c *Checker) soundReturnsRejectingPromise(sig *Signature) bool {
	return someType(c.getNonCircularReturnTypeOfSignature(sig), func(t *Type) bool {
		return c.GetPromisedTypeOfPromise(t) != nil && c.GetPromiseRejectionType(t) != c.neverType
	})
}

func (c *Checker) soundDirectImport(use *ast.Node, binding *ast.Symbol, decl *ast.Node) bool {
	if binding.Flags&ast.SymbolFlagsAlias == 0 || len(binding.Declarations) != 1 {
		return false
	}
	alias := binding.Declarations[0]
	if !ast.IsImportSpecifier(alias) && !ast.IsNamespaceImport(alias) {
		return false
	}
	file := ast.GetSourceFileOfNode(decl)
	if !c.program.SourceFileMayBeEmitted(file, false) || file.ContentMapper() != "" || file.CheckJsDirective != nil && !file.CheckJsDirective.Enabled {
		return false
	}
	spec := ast.GetExternalModuleName(ast.FindAncestorKind(alias, ast.KindImportDeclaration))
	return spec != nil && ast.IsStringLiteral(spec) && tspath.PathIsRelative(spec.Text()) && !strings.ContainsAny(spec.Text(), "%?#") &&
		tspath.ResolvePath(tspath.GetDirectoryPath(ast.GetSourceFileOfNode(use).FileName()), spec.Text()) == file.FileName()
}

func (c *Checker) soundDiscardsCallbackResult(call *ast.Node, sig *Signature, i int, source, target *Type) bool {
	fn := sig.declaration
	if ast.IsNewExpression(call) {
		if i != 0 || len(call.Arguments()) != 1 || !ast.IsIdentifier(call.Expression()) || call.Expression().Text() != "Promise" ||
			!c.soundProtectedGlobal(c.getResolvedSymbol(call.Expression())) || fn == nil ||
			!c.program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(fn).Path()) {
			return false
		}
		executor := ast.SkipParentheses(call.Arguments()[0])
		got := c.getSingleCallSignature(source)
		want := c.getSingleCallSignature(target)
		return got != nil && got.declaration == executor && want != nil && c.getReturnTypeOfSignature(want) == c.voidType &&
			c.soundExecutorResult(executor) && c.soundDiscardFits(source, want, executor)
	}
	if fn == nil || !ast.IsFunctionDeclaration(fn) || fn.Body() == nil || sig.thisParameter != nil ||
		!ast.IsCallExpression(call) || !ast.IsIdentifier(call.Expression()) || i >= len(fn.Parameters()) {
		return false
	}
	param := fn.Parameters()[i]
	if param.AsParameterDeclaration().DotDotDotToken != nil || !ast.IsIdentifier(param.Name()) || param.Type() == nil ||
		!ast.IsFunctionTypeNode(param.Type()) || param.Type().Type().Kind != ast.KindVoidKeyword ||
		ast.IsInJSFile(fn) || fn.Flags&ast.NodeFlagsAmbient != 0 {
		return false
	}
	file, caller := ast.GetSourceFileOfNode(fn), ast.GetSourceFileOfNode(call)
	binding := c.getResolvedSymbol(call.Expression())
	if file == caller {
		if binding.ValueDeclaration != fn {
			return false
		}
	} else if !c.soundDirectImport(call, binding, fn) || !ast.IsImportSpecifier(binding.Declarations[0]) || c.resolveSymbol(binding).ValueDeclaration != fn {
		return false
	}
	want := c.getSingleCallSignature(target)
	got := c.getSingleCallSignature(source)
	if want == nil || want.declaration != param.Type() || got == nil || len(got.typeParameters) != 0 {
		return false
	}
	result := c.getNonCircularReturnTypeOfSignature(got)
	if result == c.voidType || !everyType(result, func(t *Type) bool {
		return c.GetPromiseRejectionType(t) == c.neverType ||
			c.isTypeAssignableToKindEx(t, TypeFlagsPrimitive|TypeFlagsNever, true) && c.getPropertyOfType(t, "then") == nil
	}) {
		return false
	}
	var observed func(*ast.Node) bool
	observed = func(node *ast.Node) bool {
		if ast.IsIdentifier(node) {
			if node.Text() == "arguments" || node.Text() == "eval" {
				return true
			}
			if node != param.Name() && node.Text() == param.Name().Text() {
				use := node.Parent
				return !ast.IsCallExpression(use) || use.Expression() != node || !ast.IsExpressionStatement(use.Parent) ||
					file != caller && ast.GetContainingFunction(use) != fn
			}
		}
		return node.ForEachChild(observed)
	}
	if fn.ForEachChild(observed) {
		return false
	}
	return c.soundDiscardFits(source, want, core.ElementOrNil(call.Arguments(), i))
}

func (c *Checker) soundDiscardFits(source *Type, want *Signature, expr *ast.Node) bool {
	view := c.cloneSignature(want)
	view.resolvedReturnType = c.unknownType
	target := c.getOrCreateTypeFromSignature(view)
	return c.isTypeRelatedTo(source, target, c.soundValueFlowRelation) || c.soundCallbackFits(source, target, expr, c.soundValueFlowRelation)
}

func (c *Checker) soundExecutorResult(fn *ast.Node) bool {
	if !ast.IsArrowFunction(fn) || ast.IsAsyncFunction(fn) || len(fn.TypeParameters()) != 0 {
		return false
	}
	for _, param := range fn.Parameters() {
		if !ast.IsIdentifier(param.Name()) || param.Initializer() != nil || param.AsParameterDeclaration().DotDotDotToken != nil {
			return false
		}
	}
	body := ast.SkipParentheses(fn.Body())
	if ast.IsCallExpression(body) && ast.IsIdentifier(body.Expression()) && len(body.Arguments()) == 1 && len(fn.Parameters()) != 0 &&
		ast.IsIdentifier(body.Arguments()[0]) && c.getResolvedSymbol(body.Arguments()[0]) == fn.Parameters()[0].Symbol() {
		decl := c.getResolvedSymbol(body.Expression()).ValueDeclaration
		if decl == nil || !ast.IsVariableDeclaration(decl) || !ast.IsIdentifier(decl.Name()) || !ast.IsVarConst(decl.Parent) ||
			decl.Initializer() == nil || ast.GetSourceFileOfNode(decl) != ast.GetSourceFileOfNode(fn) {
			return false
		}
		fn = ast.SkipParentheses(decl.Initializer())
		if !ast.IsArrowFunction(fn) || ast.IsAsyncFunction(fn) || len(fn.Parameters()) != 1 ||
			!ast.IsIdentifier(fn.Parameters()[0].Name()) || fn.Parameters()[0].Initializer() != nil || hasRestParameter(fn) {
			return false
		}
		body = ast.SkipParentheses(fn.Body())
	}
	literal := func(n *ast.Node) bool {
		return ast.IsStringLiteralLike(n) || ast.IsNumericLiteral(n) || ast.IsBigIntLiteral(n) || ast.IsBooleanLiteral(n) || n.Kind == ast.KindNullKeyword
	}
	if ast.IsBlock(body) {
		stmts := body.Statements()
		if len(stmts) == 2 && ast.IsExpressionStatement(stmts[0]) && len(fn.Parameters()) != 0 {
			notify := stmts[0].Expression()
			if !ast.IsCallExpression(notify) || !ast.IsIdentifier(notify.Expression()) || c.getResolvedSymbol(notify.Expression()) != fn.Parameters()[0].Symbol() ||
				len(notify.Arguments()) > 1 || len(notify.Arguments()) == 1 && !literal(notify.Arguments()[0]) {
				return false
			}
			stmts = stmts[1:]
		}
		if len(stmts) != 1 || !ast.IsReturnStatement(stmts[0]) || stmts[0].Expression() == nil {
			return false
		}
		body = ast.SkipParentheses(stmts[0].Expression())
	}
	return literal(body) || ast.IsFunctionExpressionOrArrowFunction(body)
}

func (c *Checker) soundCallbackOrigin(expr *ast.Node) *ast.Node {
	for range 16 {
		if expr == nil {
			return nil
		}
		expr = ast.SkipParentheses(expr)
		if ast.IsAccessExpression(expr) && ast.IsIdentifier(expr.Expression()) && c.getResolvedSymbol(expr.Expression()) == c.globalThisSymbol {
			if sym := c.getResolvedSymbolOrNil(expr); c.soundConversion(sym) {
				return sym.ValueDeclaration
			}
			return nil
		}
		if !ast.IsIdentifier(expr) && !ast.IsPropertyAccessExpression(expr) {
			return expr
		}
		binding := c.soundBinding(expr)
		if binding == nil {
			return nil
		}
		sym := c.resolveSymbol(c.getExportSymbolOfValueSymbolIfExported(binding))
		decl := sym.ValueDeclaration
		if decl == nil {
			return nil
		}
		if c.soundConversion(sym) {
			return decl
		}
		if ast.IsPropertyAccessExpression(expr) {
			binding = c.getResolvedSymbol(expr.Expression())
		}
		if ast.IsInJSFile(decl) || ast.GetSourceFileOfNode(decl) != ast.GetSourceFileOfNode(expr) && !c.soundDirectImport(expr, binding, decl) {
			return nil
		}
		if ast.IsClassDeclaration(decl) || ast.IsFunctionDeclaration(decl) && len(sym.Declarations) == 1 {
			return decl
		}
		if !ast.IsVariableDeclaration(decl) || !ast.IsIdentifier(decl.Name()) || !ast.IsVarConst(decl.Parent) {
			return nil
		}
		expr = decl.Initializer()
	}
	return nil
}

func (c *Checker) soundCallbackImplementation(expr *ast.Node) *ast.Node {
	fn := c.soundCallbackOrigin(expr)
	if fn != nil && ast.IsCallExpression(fn) {
		factory := c.soundCallbackOrigin(fn.Expression())
		if factory == nil || !ast.IsArrowFunction(factory) {
			return nil
		}
		fn = ast.SkipParentheses(factory.Body())
	}
	return fn
}

func soundIgnoresArgumentsAfter(fn *ast.Node, count int) bool {
	return fn != nil && soundIgnoresExtraArguments(fn) && len(fn.Parameters()) <= count+core.IfElse(ast.GetThisParameter(fn) != nil, 1, 0)
}

func (c *Checker) soundLiteralCallbackFits(literal *Type, prop *ast.Symbol, source, target *Type, beforeSpread bool) bool {
	if literal.objectFlags&ObjectFlagsFreshLiteral == 0 || prop == nil || source.flags&TypeFlagsObject == 0 {
		return false
	}
	decl := prop.ValueDeclaration
	if decl == nil || !ast.IsObjectLiteralExpression(decl.Parent) || decl.Parent.Symbol() != literal.symbol {
		return false
	}
	if beforeSpread {
		target = c.getNonNullableTypeIfNeeded(target)
		if c.getSingleCallSignature(target) == nil {
			return false
		}
	}
	var value *ast.Node
	switch decl.Kind {
	case ast.KindPropertyAssignment:
		value = ast.SkipParentheses(decl.Initializer())
	case ast.KindShorthandPropertyAssignment:
		value = decl.Name()
	case ast.KindMethodDeclaration:
		value = decl
	default:
		return false
	}
	for _, later := range slices.Backward(decl.Parent.Properties()) {
		if later == decl {
			return !beforeSpread && c.soundCallbackFits(source, target, value, c.soundValueFlowRelation)
		}
		if ast.IsSpreadAssignment(later) {
			if !beforeSpread {
				return false
			}
			beforeSpread = false
		} else if ast.IsComputedPropertyName(later.Name()) {
			return false
		}
	}
	return false
}

func soundSingleReturnedLiteral(fn *ast.Node) *ast.Node {
	if fn == nil || !ast.IsFunctionLikeDeclaration(fn) || fn.Type() != nil || fn.Body() == nil || ast.IsInJSFile(fn) {
		return nil
	}
	body := fn.Body()
	if ast.IsBlock(body) {
		var returned *ast.Node
		if ast.ForEachReturnStatement(body, func(stmt *ast.Node) bool {
			if returned != nil || stmt.Expression() == nil {
				return true
			}
			returned = stmt.Expression()
			return false
		}) || returned == nil {
			return nil
		}
		body = returned
	}
	literal := ast.SkipParentheses(body)
	if !ast.IsObjectLiteralExpression(literal) {
		return nil
	}
	return literal
}

func (c *Checker) soundCallbackFits(source, target *Type, expr *ast.Node, relation *Relation) bool {
	if expr == nil || source.flags&TypeFlagsObject == 0 || target.flags&(TypeFlagsObject|TypeFlagsUnion) == 0 {
		return false
	}
	if target.flags&TypeFlagsUnion != 0 {
		return core.Some(target.Types(), func(t *Type) bool { return c.soundCallbackFits(source, t, expr, relation) })
	}
	calls := c.getSignaturesOfType(source, SignatureKindCall)
	var sig *Signature
	switch {
	case len(calls) == 1:
		sig = calls[0]
		want := c.getSingleCallSignature(target)
		if want == nil || signatureHasRestParameter(sig) {
			return false
		}
		extra := c.getParameterCount(want) > len(sig.parameters) || c.hasEffectiveRestParameter(want)
		var literal *ast.Node
		if relation == c.soundValueFlowRelation {
			literal = soundSingleReturnedLiteral(sig.declaration)
		}
		if literal != nil && c.soundCallbackOrigin(expr) == sig.declaration {
			dict := c.getNonCircularReturnTypeOfSignature(want)
			if dict.flags&TypeFlagsObject != 0 && len(c.getIndexInfosOfType(dict)) != 0 && len(c.getPropertiesOfType(dict)) == 0 {
				result := c.getNonCircularReturnTypeOfSignature(sig)
				if soundLiteralNodeOf(result) == literal && !core.Some(literal.Properties(), func(p *ast.Node) bool {
					return ast.IsSpreadAssignment(p) && !c.soundClosedLiteral(p.Expression())
				}) {
					resolved := c.resolveStructuredTypeMembers(result)
					fresh := c.newAnonymousType(result.symbol, resolved.members, resolved.CallSignatures(), resolved.ConstructSignatures(), resolved.indexInfos)
					fresh.objectFlags |= result.objectFlags | ObjectFlagsFreshLiteral
					sig = c.cloneSignature(sig)
					sig.resolvedReturnType = fresh
					if !extra {
						return c.isTypeRelatedTo(c.getOrCreateTypeFromSignature(sig), target, relation)
					}
				}
			}
		}
		if !extra {
			if literal == nil || expr != sig.declaration || len(literal.Properties()) != 1 {
				return false
			}
			prop := literal.Properties()[0]
			value := prop
			if ast.IsPropertyAssignment(prop) {
				value = ast.SkipParentheses(prop.Initializer())
			} else if ast.IsShorthandPropertyAssignment(prop) {
				value = prop.Name()
			} else if !ast.IsMethodDeclaration(prop) {
				return false
			}
			fn := c.soundCallbackOrigin(value)
			if fn == nil || !soundIgnoresExtraArguments(fn) {
				return false
			}
			result := c.getNonCircularReturnTypeOfSignature(sig)
			if soundLiteralNodeOf(result) != literal {
				return false
			}
			resolved := c.resolveStructuredTypeMembers(result)
			if len(resolved.properties) != 1 {
				return false
			}
			member := resolved.properties[0]
			callback := c.getSingleCallSignature(c.getTypeOfSymbol(member))
			if callback == nil || callback.declaration != fn || signatureHasRestParameter(callback) {
				return false
			}
			updated := c.createSymbolWithType(member, c.soundIgnoringRest(callback))
			fresh := c.newAnonymousType(result.symbol, ast.SymbolTable{member.Name: updated}, nil, nil, resolved.indexInfos)
			fresh.objectFlags |= result.objectFlags
			view := c.cloneSignature(sig)
			view.resolvedReturnType = fresh
			view.resolvedTypePredicate = c.getTypePredicateOfSignature(sig)
			return c.isTypeRelatedTo(c.getOrCreateTypeFromSignature(view), target, relation)
		}
		fn := c.soundCallbackImplementation(expr)
		if fn == nil {
			return false
		}
		if ast.IsVariableDeclaration(fn) {
			if len(sig.parameters) == 0 {
				return false
			}
		} else if !soundIgnoresArgumentsAfter(fn, len(sig.parameters)) {
			return false
		} else if c.getNonCircularReturnTypeOfSignature(sig) == c.voidType && c.soundReturnsRejectingPromise(c.getSignatureFromDeclaration(fn)) {
			return false
		}
	case len(calls) == 0 && source.symbol != nil && source.symbol.Flags&ast.SymbolFlagsClass != 0:
		decl := c.soundCallbackOrigin(expr)
		if decl == nil || !ast.IsClassLike(decl) || decl != source.symbol.ValueDeclaration || decl.Flags&ast.NodeFlagsAmbient != 0 ||
			ast.GetClassExtendsHeritageElement(decl) != nil || len(decl.Decorators()) != 0 || ast.IsInJSFile(decl) {
			return false
		}
		sig = c.getSingleSignature(source, SignatureKindConstruct, true)
		if sig == nil || sig.declaration != nil || c.getSingleSignature(target, SignatureKindConstruct, false) == nil {
			return false
		}
	default:
		return false
	}
	return c.isTypeRelatedTo(c.soundIgnoringRest(sig), target, relation)
}

func (c *Checker) soundIgnoringRest(sig *Signature) *Type {
	view := c.cloneSignature(sig)
	view.resolvedReturnType = c.getNonCircularReturnTypeOfSignature(sig)
	view.resolvedTypePredicate = c.getTypePredicateOfSignature(sig)
	view.parameters = append(slices.Clip(sig.parameters), c.newParameter("ignored", c.createArrayTypeEx(c.unknownType, true)))
	view.flags |= SignatureFlagsHasRestParameter
	return c.getOrCreateTypeFromSignature(view)
}

func (c *Checker) unverifiedModule(target *ast.Symbol) bool {
	return target == nil || c.unverifiedDeclaration(target.ValueDeclaration)
}

func (c *Checker) unverifiedDeclaration(decl *ast.Node) bool {
	if decl == nil {
		return true
	}
	file := ast.GetSourceFileOfNode(decl)
	return file == nil || ast.IsInJSFile(decl) || file.IsDeclarationFile &&
		!strings.HasPrefix(file.Text(), core.SoundContractHeader) && !c.program.IsSourceFileDefaultLibrary(file.Path())
}

func (c *Checker) uncheckedGlobal(node *ast.Node, sym *ast.Symbol) bool {
	return c.sound && !ast.IsInJSFile(node) && !ast.GetSourceFileOfNode(node).IsDeclarationFile && sym != nil &&
		sym.ValueDeclaration != nil && c.globals[sym.Name] == sym && !slices.ContainsFunc(sym.Declarations, func(d *ast.Node) bool {
		return !c.unverifiedDeclaration(d)
	})
}

func (c *Checker) unverifiedImport(node *ast.Node, local, target *ast.Symbol) bool {
	if local.Flags&ast.SymbolFlagsAlias == 0 || len(local.Declarations) == 0 || !c.unverifiedModule(target) {
		return false
	}
	var imp, specifier *ast.Node
	if decl := ast.FindAncestorKind(local.Declarations[0], ast.KindImportDeclaration); decl != nil {
		imp, specifier = decl, decl.AsImportDeclaration().ModuleSpecifier
	} else if decl := ast.FindAncestorKind(local.Declarations[0], ast.KindImportEqualsDeclaration); decl != nil &&
		ast.IsExternalModuleReference(decl.AsImportEqualsDeclaration().ModuleReference) {
		imp, specifier = decl, decl.AsImportEqualsDeclaration().ModuleReference.Expression()
	}
	if imp == nil || !ast.IsStringLiteralLike(specifier) {
		return true
	}
	src := ast.GetSourceFileOfNode(node)
	if src != ast.GetSourceFileOfNode(imp) {
		return true
	}
	if target == c.unknownSymbol && (c.nodeLinks.Get(imp).flags|c.nodeLinks.Get(local.Declarations[0]).flags)&NodeCheckFlagsReportedImportError != 0 {
		return false
	}
	before := src.Text()[imp.Pos():scanner.GetTokenPosOfNode(imp, src, false)]
	if !strings.HasSuffix(strings.TrimSpace(before), "/* @sound assume "+specifier.Text()+" */") {
		return true
	}
	module := c.resolveExternalModuleName(imp, specifier, true, nil)
	return module == nil || module.ValueDeclaration == nil || target.ValueDeclaration == nil ||
		soundPackageRoot(ast.GetSourceFileOfNode(module.ValueDeclaration).FileName()) != soundPackageRoot(ast.GetSourceFileOfNode(target.ValueDeclaration).FileName())
}

func soundPackageRoot(file string) string {
	const marker = "/node_modules/"
	i := strings.LastIndex(file, marker)
	if i < 0 {
		return file
	}
	parts := strings.SplitN(file[i+len(marker):], "/", 3)
	n := 1
	if strings.HasPrefix(parts[0], "@") {
		n = 2
	}
	if len(parts) <= n {
		return file
	}
	return file[:i+len(marker)] + strings.Join(parts[:n], "/")
}

func (c *Checker) vfRelationAt(site *ast.Node) *Relation {
	if c.sound && !c.vfSiteIsInferredTier(site) {
		return c.soundValueFlowRelation
	}
	return c.assignableRelation
}

func (c *Checker) checkTypeAssignableToVF(source *Type, target *Type, errorNode *ast.Node, headMessage *diagnostics.Message) bool {
	return c.checkTypeRelatedToEx(source, target, c.vfRelationAt(errorNode), errorNode, headMessage, nil)
}

func (c *Checker) checkTypeAssignableToElabVF(source *Type, target *Type, errorNode *ast.Node, expr *ast.Node, headMessage *diagnostics.Message) bool {
	return c.checkTypeRelatedToAndOptionallyElaborate(source, target, c.vfRelationAt(errorNode), errorNode, expr, headMessage, nil)
}

func (c *Checker) isAssignableKind(relation *Relation) bool {
	return relation == c.assignableRelation || relation == c.varianceRelation || relation == c.libraryInheritanceRelation ||
		relation == c.soundValueFlowRelation || relation == c.soundReceiverRelation || relation == c.soundOverrideRelation
}

// soundVFGate is what a sound gate inside the relater consults. It is a pure function of the
// relation the caller chose.
func (r *Relater) soundVFGate() bool {
	return r.c.sound && r.relation == r.c.soundValueFlowRelation
}

func (c *Checker) soundPrimitiveOverload(arg *ast.Node, selected *Signature, remaining []*Signature) *Signature {
	plainVoid := func(sig *Signature) bool {
		return sig.declaration != nil && sig.thisParameter == nil && !signatureHasRestParameter(sig) &&
			!soundConstrained(sig.declaration) && ast.GetThrowsType(sig.declaration) == nil &&
			sig.declaration.Type() != nil && sig.declaration.Type().Kind == ast.KindVoidKeyword
	}
	if !ast.IsLiteralExpression(arg) && !ast.IsIdentifier(arg) || !plainVoid(selected) {
		return selected
	}
	param := c.getTypeAtPosition(selected, 0)
	if param.objectFlags&ObjectFlagsMapped == 0 {
		return selected
	}
	value := c.getTypeOfExpression(arg)
	if value.flags&TypeFlagsPrimitive == 0 || c.isTypeRelatedTo(value, param, c.soundValueFlowRelation) {
		return selected
	}
	for _, sig := range remaining {
		if len(sig.typeParameters) == 0 && len(sig.parameters) == 1 && plainVoid(sig) {
			t := c.getTypeAtPosition(sig, 0)
			if c.GetNonNullableType(t).flags&TypeFlagsPrimitive != 0 && c.isTypeRelatedTo(value, t, c.soundValueFlowRelation) {
				return sig
			}
		}
	}
	return selected
}

func (c *Checker) checkSoundReceiverConstraints(node *ast.Node, explicit []*ast.Node, signature *Signature) {
	if c.vfSiteIsInferredTier(node) {
		return
	}
	for i, tp := range signature.target.typeParameters {
		if bound := c.getConstraintOfTypeParameter(tp); bound != nil {
			argument := c.instantiateType(tp, signature.mapper)
			constraint := c.getTypeWithThisArgument(c.instantiateType(bound, signature.mapper), argument, false)
			site := core.OrElse(core.ElementOrNil(explicit, i), node)
			if len(explicit) == 0 && ast.IsCallExpression(node) && len(node.Arguments()) == 1 &&
				len(signature.target.parameters) == 1 && c.getTypeAtPosition(signature.target, 0) == tp &&
				c.soundCallbackFits(argument, constraint, node.Arguments()[0], c.soundReceiverRelation) &&
				c.getNonCircularReturnTypeOfSignature(signature.target).flags&(TypeFlagsPrimitive|TypeFlagsVoid) != 0 {
				continue
			}
			c.checkTypeRelatedToEx(argument, constraint, c.soundReceiverRelation, site, diagnostics.Type_0_does_not_satisfy_the_constraint_1, nil)
		}
	}
}

func (c *Checker) soundNextReceiver(call *ast.Node) *ast.Node {
	if ast.IsCallExpression(call) {
		if arg := c.getThisArgumentOfCall(call); arg != nil {
			if name, ok := c.getAccessedPropertyName(arg.Parent); ok && name == "next" {
				return arg
			}
		}
	}
	return nil
}

func (c *Checker) soundIteratorStep(call *ast.Node) (*ast.Node, *ast.Node) {
	if receiver := c.soundNextReceiver(call); receiver != nil {
		return receiver, call
	}
	if !ast.IsCallExpression(call) || !ast.IsIdentifier(call.Expression()) {
		return nil, nil
	}
	fn := c.getResolvedSymbol(call.Expression()).ValueDeclaration
	if fn != nil && ast.IsVariableDeclaration(fn) && ast.IsVarConst(fn.Parent) {
		fn = fn.Initializer()
	}
	if fn == nil || !(ast.IsFunctionDeclaration(fn) || ast.IsFunctionExpression(fn) || ast.IsArrowFunction(fn)) ||
		fn.Body() == nil || ast.GetFunctionFlags(fn)&ast.FunctionFlagsGenerator != 0 ||
		ast.GetSourceFileOfNode(call) != ast.GetSourceFileOfNode(fn) {
		return nil, nil
	}
	step := fn.Body()
	if ast.IsBlock(step) {
		stmts := step.Statements()
		if len(stmts) != 1 || !(ast.IsReturnStatement(stmts[0]) || ast.IsExpressionStatement(stmts[0])) {
			return nil, nil
		}
		step = stmts[0].Expression()
		if step == nil {
			return nil, nil
		}
	}
	receiver := c.soundNextReceiver(step)
	if receiver == nil || !ast.IsIdentifier(receiver) {
		return nil, nil
	}
	for i, param := range fn.Parameters() {
		if c.isMatchingReference(receiver, param.Name()) {
			return core.ElementOrNil(call.Arguments(), i), step
		}
	}
	return receiver, step
}

func (c *Checker) soundIteratorBeforeAssignment(ref, target *ast.Node) *ast.Node {
	var value *ast.Node
	if ast.IsVariableDeclaration(target) {
		value = target.Initializer()
	} else if ast.IsAssignmentExpression(target.Parent, true) {
		value = target.Parent.AsBinaryExpression().Right
	}
	if c.isMatchingReference(ref, target) {
		return value
	}
	if ast.IsAccessExpression(ref) && c.isMatchingReference(ref.Expression(), target) {
		if name, ok := c.getAccessedPropertyName(ref); ok && value != nil && ast.IsObjectLiteralExpression(value) {
			for _, p := range value.Properties() {
				if (ast.IsPropertyAssignment(p) || ast.IsShorthandPropertyAssignment(p)) && ast.IsIdentifier(p.Name()) && p.Name().Text() == name {
					if ast.IsShorthandPropertyAssignment(p) {
						return p.Name()
					}
					return p.Initializer()
				}
			}
		}
		return nil
	}
	return ref
}

func (c *Checker) soundIteratorAdvanced(call, receiver *ast.Node) bool {
	type state struct {
		flow       *ast.FlowNode
		ref, prior *ast.Node
	}
	pending := []state{{getFlowNodeOfNode(ast.SkipOuterExpressions(call.Expression(), ast.OEKAll)), receiver, nil}}
	seen := make(map[state]bool)
	for len(pending) > 0 {
		s := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if s.flow == nil || seen[s] {
			continue
		}
		seen[s] = true
		ref := ast.SkipOuterExpressions(s.ref, ast.OEKAll)
		if ast.IsConditionalExpression(ref) {
			cond := ref.AsConditionalExpression()
			pending = append(pending, state{s.flow, cond.WhenTrue, s.prior}, state{s.flow, cond.WhenFalse, s.prior})
			continue
		}
		if !ast.IsIdentifier(ref) && !ast.IsAccessExpression(ref) {
			continue
		}
		prior := s.prior
		if prior != nil {
			prior = ast.SkipOuterExpressions(prior, ast.OEKAll)
			if c.isMatchingReference(ref, prior) {
				return true
			}
			if ast.IsConditionalExpression(prior) {
				pending = append(pending, state{s.flow, prior, ref})
				continue
			}
		}
		flow := s.flow
		switch {
		case flow.Flags&ast.FlowFlagsLabel != 0:
			for edge := flow.Antecedents; edge != nil; edge = edge.Next {
				pending = append(pending, state{edge.Flow, ref, prior})
			}
			continue
		case flow.Flags&ast.FlowFlagsAssignment != 0:
			ref = c.soundIteratorBeforeAssignment(ref, flow.Node)
			if ref == nil {
				continue
			}
			if prior != nil {
				prior = c.soundIteratorBeforeAssignment(prior, flow.Node)
				if prior == nil {
					continue
				}
			}
		case prior == nil && flow.Flags&(ast.FlowFlagsEffect|ast.FlowFlagsCall) != 0:
			if other, _ := c.soundIteratorStep(flow.Node); other != nil {
				pending = append(pending, state{flow.Antecedent, ref, other})
			}
		}
		pending = append(pending, state{flow.Antecedent, ref, prior})
	}
	return false
}

func (c *Checker) checkSoundOmittedInput(call *ast.Node) {
	receiver, step := c.soundIteratorStep(call)
	if receiver == nil {
		return
	}
	for _, arg := range step.Arguments() {
		if !ast.IsSpreadElement(arg) || everyType(c.checkExpressionCached(arg.Expression()), func(t *Type) bool {
			return isTupleType(t) && t.TargetTupleType().minLength > 0
		}) {
			return
		}
	}
	forEachType(c.getThisArgumentType(receiver), func(t *Type) {
		for _, resolver := range []*IterationTypesResolver{c.syncIterationTypesResolver, c.asyncIterationTypesResolver} {
			input := c.getIterationTypesOfIteratorFast(t, resolver).nextType
			if input != nil && !c.isTypeAssignableTo(c.undefinedType, input) && c.soundIteratorAdvanced(call, receiver) {
				c.checkTypeAssignableToVF(c.undefinedType, input, call, diagnostics.Argument_of_type_0_is_not_assignable_to_parameter_of_type_1)
			}
		}
	})
}

func (c *Checker) soundUnionCallFits(node *ast.Node, branches []*Signature, count int) bool {
	if !ast.IsCallExpression(node) {
		return false
	}
	fits := func(t *Type, expr *ast.Node) bool {
		sig := c.getSingleCallSignature(t)
		if sig == nil || sig.composite != nil || signatureHasRestParameter(sig) {
			return false
		}
		if !slices.Contains(branches, sig) && (sig.thisParameter != nil || c.findMatchingSignature(branches, sig, false, false, false) == nil) {
			return false
		}
		return len(sig.parameters) >= count || expr != nil && soundIgnoresArgumentsAfter(c.soundCallbackImplementation(expr), len(sig.parameters))
	}
	alternative := func(expr *ast.Node) bool {
		return fits(c.checkExpressionCached(expr), expr)
	}
	callee := ast.SkipParentheses(node.Expression())
	if ast.IsIdentifier(callee) {
		decl := c.getResolvedSymbol(callee).ValueDeclaration
		if decl != nil && ast.IsBindingElement(decl) && decl.Initializer() != nil && ast.IsObjectBindingPattern(decl.Parent) {
			v := decl.Parent.Parent
			if !ast.IsVariableDeclaration(v) || !ast.IsVarConst(v.Parent) || v.Type() != nil || v.Initializer() == nil ||
				!ast.IsIdentifier(decl.PropertyNameOrName()) || ast.GetSourceFileOfNode(v) != ast.GetSourceFileOfNode(node) {
				return false
			}
			prop := c.getTypeOfDestructuredProperty(c.checkExpressionCached(v.Initializer()), decl.PropertyNameOrName())
			return fits(c.getNonUndefinedType(prop), nil) && alternative(decl.Initializer())
		}
	}
	origin := c.soundCallbackOrigin(callee)
	if origin == nil || ast.GetSourceFileOfNode(origin) != ast.GetSourceFileOfNode(node) {
		return false
	}
	if ast.IsBinaryExpression(origin) && origin.AsBinaryExpression().OperatorToken.Kind == ast.KindQuestionQuestionToken {
		choice := origin.AsBinaryExpression()
		return fits(c.GetNonNullableType(c.checkExpressionCached(choice.Left)), nil) && alternative(choice.Right)
	}
	if ast.IsConditionalExpression(origin) {
		choice := origin.AsConditionalExpression()
		return alternative(choice.WhenTrue) && alternative(choice.WhenFalse)
	}
	if ast.IsCallExpression(origin) {
		fn := ast.SkipParentheses(origin.Expression())
		if ast.IsArrowFunction(fn) && fn.Type() == nil && ast.IsBlock(fn.Body()) {
			seen := false
			failed := ast.ForEachReturnStatement(fn.Body(), func(stmt *ast.Node) bool {
				seen = true
				return stmt.Expression() == nil || !alternative(stmt.Expression())
			})
			return seen && !failed
		}
	}
	return false
}

// soundRecheckCall is the argument half of the mechanism. Overload resolution selects a
// candidate with the ordinary relation, because choosing which overload applies is a
// classification question; only the chosen signature's arguments are then re-checked under
// the value-flow relation. Argument errors are otherwise reported only when every candidate
// failed the ordinary relation, so without this pass the value-flow relation would never
// reach an argument site at all.
func (c *Checker) soundRecheckCall(node *ast.Node, args []*ast.Node, signature *Signature) {
	if !c.sound || signature == nil || c.vfSiteIsInferredTier(node) {
		return
	}
	if len(args) != 0 && len(c.typeResolutions) != 0 && node.Parent != nil {
		if container := ast.GetThisContainer(node, false, false); ast.IsMethodDeclaration(container) {
			for i := range c.typeResolutions {
				resolution := &c.typeResolutions[i]
				if resolution.propertyName == TypeSystemPropertyNameResolvedReturnType && resolution.target.(*Signature).declaration == container {
					resolution.soundRechecks = append(resolution.soundRechecks, func() { c.soundRecheckCall(node, args, signature) })
					return
				}
			}
		}
	}
	var diags []*ast.Diagnostic
	c.isSignatureApplicable(node, args, signature, c.soundValueFlowRelation, CheckModeNormal, true /*reportErrors*/, &diags)
	base := signature
	for base.target != nil {
		base = base.target
	}
	if base.composite != nil && base.composite.isUnion {
		for _, branch := range base.composite.signatures {
			if n := c.getParameterCount(branch); n < len(args) && !c.hasEffectiveRestParameter(branch) {
				if !c.soundUnionCallFits(node, base.composite.signatures, len(args)) {
					c.error(args[n], diagnostics.Sound_mode_Colon_cannot_prove_0, "that every possible function ignores extra arguments")
				}
				break
			}
		}
	}
	if len(diags) == 0 && len(args) != 0 {
		c.checkSoundIteratorRebind(node, signature, args)
	}
	c.checkSoundImplicitReceiver(node, signature)
	c.checkSoundOmittedInput(node)
	if len(args) == 2 && signature.target != nil && c.soundCurriedFactory(signature.target) &&
		c.soundCurriedArity(c.getTypeAtPosition(signature, 0), c.getTypeAtPosition(signature, 1)) == 0 {
		c.error(args[0], diagnostics.Sound_mode_Colon_cannot_prove_0, "fixed arity for both call forms")
	}
	c.checkSoundArguments(node, args, signature.declaration)
	for _, d := range diags {
		c.addDiagnostic(d)
	}
}

// ---- Freshness carried through an inferred return type ----
//
// The relater already asks the freshness question at every level and gets it right: the
// enclosing source object type at depth n is that level's own literal, and a literal bound to
// a variable first carries no literal flags, so it is judged on its own merits. What breaks
// the idiom is widening, outside the relater. The inferred return type of every function goes
// through getWidenedType, which rebuilds an object-literal type and keeps only two of its
// flags, recursively, so by the time any comparison runs the literal's provenance is gone at
// every level.
//
// The carrier is a type rather than walk state, because types are already the relation-cache
// key and anything the relater reads has to be a pure function of the types compared. At the
// one place that knows both a function and its return type, the source side of a signature's
// return-type comparison, the source return type is replaced by a memoised copy marked with a
// private flag, and the property rule treats that flag exactly as it treats a fresh literal.

// soundReturnedLiteralOf reports whether node is an object literal that this function returns,
// reachable from a return expression through property assignments only. That restriction is
// the recursive half of the rule: `{a: {b: 1}}` in a return position constructs both objects
// right there, so both are unaliased at their own level, while `{a: bound}` carries a
// reference in and leaves `bound`'s own type, which is never an object-literal type and so is
// never marked, to be judged one level down.
func soundReturnedLiteralOf(node *ast.Node, fn *ast.Node) bool {
	if node == nil || fn == nil || !ast.IsObjectLiteralExpression(node) {
		return false
	}
	for range 64 {
		p := node.Parent
		switch {
		case p == nil:
			return false
		case ast.IsParenthesizedExpression(p), ast.IsSatisfiesExpression(p):
			node = p
		case ast.IsReturnStatement(p):
			return ast.GetContainingFunction(p) == fn
		case ast.IsArrowFunction(p) && p.Body() == node:
			// A concise-body arrow: the body expression is the returned value.
			return p == fn
		case ast.IsPropertyAssignment(p) && p.Parent != nil && ast.IsObjectLiteralExpression(p.Parent):
			node = p.Parent
		default:
			return false
		}
	}
	return false
}

// soundLiteralNodeOf recovers the object-literal expression a type came from. Creating an
// object-literal type sets the literal's symbol on it, and every rebuild of that type passes
// the same symbol on, so even the widened form still names its own literal.
func soundLiteralNodeOf(t *Type) *ast.Node {
	if t == nil || t.symbol == nil || t.flags&TypeFlagsObject == 0 {
		return nil
	}
	for _, d := range t.symbol.Declarations {
		if ast.IsObjectLiteralExpression(d) {
			return d
		}
	}
	return nil
}

// soundFreshReturnView returns t unchanged unless t, or a member of it when a function has
// several return statements, is the widened type of a literal this function returns.
func (c *Checker) soundFreshReturnView(sig *Signature, t *Type) *Type {
	if !c.sound || sig == nil || sig.declaration == nil || t == nil {
		return t
	}
	return c.soundFreshView(t, sig.declaration)
}

func (c *Checker) soundFreshView(t *Type, fn *ast.Node) *Type {
	if t.flags&TypeFlagsUnion != 0 {
		types := core.SameMap(t.Types(), func(m *Type) *Type { return c.soundFreshView(m, fn) })
		if core.Same(types, t.Types()) {
			return t
		}
		return c.getUnionType(types)
	}
	node := soundLiteralNodeOf(t)
	if node == nil || !soundReturnedLiteralOf(node, fn) {
		return t
	}
	return c.soundMarkFresh(t)
}

// soundMarkFresh copies t with the carrier flag set, recursively over the properties whose own
// type is a nested literal of the same expression. It is memoised per type, so one literal
// always yields one marked type: a pure function of the type, which is what anything the
// relater reads has to be.
func (c *Checker) soundMarkFresh(t *Type) *Type {
	if t.objectFlags&ObjectFlagsSoundFreshReturn != 0 {
		return t
	}
	key := CachedTypeKey{kind: CachedTypeKindSoundFreshReturn, typeId: t.id}
	if cached := c.cachedTypes[key]; cached != nil {
		return cached
	}
	node := soundLiteralNodeOf(t)
	if node == nil {
		return t
	}
	resolved := c.resolveStructuredTypeMembers(t)
	members := make(ast.SymbolTable)
	for _, prop := range c.getPropertiesOfObjectType(t) {
		original := c.getTypeOfSymbol(prop)
		updated := original
		if inner := soundLiteralNodeOf(original); inner != nil && inner.Parent != nil &&
			ast.IsPropertyAssignment(inner.Parent) && inner.Parent.Parent == node {
			updated = c.soundMarkFresh(original)
		}
		if updated != original {
			prop = c.createSymbolWithType(prop, updated)
		}
		members[prop.Name] = prop
	}
	marked := c.newAnonymousType(t.symbol, members, resolved.CallSignatures(), resolved.ConstructSignatures(), resolved.indexInfos)
	marked.flags = resolved.flags
	marked.objectFlags |= resolved.objectFlags | ObjectFlagsSoundFreshReturn
	c.cachedTypes[key] = marked
	return marked
}
