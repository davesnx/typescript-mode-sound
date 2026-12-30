package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

// Syntactic declaration-site variance.
//
// Under sound mode, for a generic interface, class or type alias whose every declaration is
// in checked source or a sound declaration contract, each parameter's variance is computed from
// the syntax of the declaration's own members, with no marker-type probing and no relation
// walk. That is what makes the sound method rule affordable: probing variance with the
// ordinary relation, under a rule that makes invariance common, is what cost zod 1,386 s.
//
// Occurrence in a method parameter, or in a parameter of a function-typed member with
// polarity flipped per nesting, is contravariant; a return type, a getter or a `readonly`
// property is covariant; a mutable storage slot is invariant, which is a mutable array or
// tuple element and a writable data property alike, the latter exempt when it holds a
// phantom variance marker; occurring in both directions is invariant; occurring nowhere is
// Independent, which is what TypeScript's unrelated-marker test reports. An occurrence inside another generic's type argument composes with that
// generic's own variance, recursively. A declared `in`/`out` annotation wins outright, and
// the existing relation-based annotation check still rejects an annotation the members
// contradict.
//
// A type declared in an ambient .d.ts keeps TypeScript's probe-based variance, including a lib
// interface that sound-compiled code augments: that is the trust boundary, and it is what
// keeps Array, Promise and Map measured exactly as they are today.
//
// Mutually recursive declarations are resolved as a least fixed point. TypeScript's own
// probe handles a circular measurement by restarting from the numerically smallest symbol
// and otherwise answering covariant, which is safe for a probe because the structural walk
// underneath still visits every member. Copied into a syntactic rule it answers Covariant
// for a parameter that is really Invariant, and which answer you get depends on which file
// was checked first. The iteration below starts every cycle edge at "not witnessed" and
// raises it until stable, so the result cannot depend on symbol order.

type synPolarity int8

const (
	synInv    synPolarity = 0 // both directions: invariant occurrence
	synCo     synPolarity = 1
	synContra synPolarity = -1
	synSkip   synPolarity = 2 // not an occurrence at all
	// synUnmeas is an occurrence whose direction cannot be read: a conditional type is not
	// monotone in its check or extends clause. Reading it as invariant is definite, and
	// definite is wrong here, because the relater then demands identical type arguments with
	// no structural comparison behind it, which TypeScript never does for a conditional type.
	synUnmeas synPolarity = 3
)

func synNegate(p synPolarity) synPolarity {
	switch p {
	case synCo:
		return synContra
	case synContra:
		return synCo
	}
	return p
}

// synCompose is polarity p applied through a type argument position whose own declared
// variance is v.
func synCompose(p synPolarity, v VarianceFlags) synPolarity {
	if p == synSkip {
		return synSkip
	}
	if p == synUnmeas {
		if v&VarianceFlagsVarianceMask&VarianceFlagsIndependent != 0 {
			return synSkip
		}
		return synUnmeas
	}
	if v&VarianceFlagsAllowsStructuralFallback != 0 {
		return synInv
	}
	m := v & VarianceFlagsVarianceMask
	if m&VarianceFlagsIndependent != 0 || m == VarianceFlagsBivariant {
		// Not witnessed, or witnessed in both directions by a relation that accepts
		// either: this position constrains nothing.
		return synSkip
	}
	switch m {
	case VarianceFlagsCovariant:
		return p
	case VarianceFlagsContravariant:
		return synNegate(p)
	}
	return synInv
}

type synvarWalker struct {
	c              *Checker
	names          map[string]int
	typeParameters []*Type
	shadow         map[string]int
	co             []bool
	contra         []bool
	receiver       []bool
	inReceiver     bool
	unmeas         []bool // an occurrence whose direction cannot be read
}

func (w *synvarWalker) record(i int, p synPolarity) {
	if w.inReceiver && p != synSkip {
		w.receiver[i] = true
	}
	switch p {
	case synCo:
		w.co[i] = true
	case synContra:
		w.contra[i] = true
	case synInv:
		w.co[i] = true
		w.contra[i] = true
	case synUnmeas:
		// Neither co nor contra: the mask keeps whatever the other occurrences gave it.
		w.unmeas[i] = true
	}
}

func (w *synvarWalker) recordAll(p synPolarity) {
	for i := range w.co {
		w.record(i, p)
	}
}

// synvarApplies reports whether every declaration contributing to symbol is a
// sound-compiled interface, class or type alias. A symbol with an ambient declaration
// keeps TypeScript's probe-based variance (the trust boundary of plan §A.2), which is
// what keeps Array/Promise/Map measured exactly as they are today, including a lib
// interface that sound-compiled code augments.
func (c *Checker) synvarApplies(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations) == 0 {
		return false
	}
	for _, d := range symbol.Declarations {
		// The syntactic rule reads these declaration forms; anything else keeps the probe.
		if d.Kind != ast.KindInterfaceDeclaration && d.Kind != ast.KindClassDeclaration &&
			d.Kind != ast.KindClassExpression && d.Kind != ast.KindTypeAliasDeclaration {
			return false
		}
		if ast.GetSourceFileOfNode(d) == nil || !soundSourceOrContract(d) {
			return false
		}
	}
	return true
}

func (c *Checker) synvarStackIndex(symbol *ast.Symbol) int {
	for i, s := range c.synvarStack {
		if s.symbol == symbol {
			return i
		}
	}
	return -1
}

// synvarBottom is the least element of the occurrence lattice: the type parameter is not
// witnessed at all. A cycle edge starts here, and the fixed-point iteration below raises
// it as occurrences are discovered.
func synvarBottom(n int) []VarianceFlags {
	v := make([]VarianceFlags, n)
	for i := range v {
		v[i] = VarianceFlagsIndependent
	}
	return v
}

// synvarVariances computes the least fixed point of the syntactic rule over the group of
// declarations reachable from symbol. A mutually recursive group cannot be resolved in one
// pass (ZodOptional's own type parameter is witnessed only through ZodType's type
// arguments, and ZodType's only through ZodOptional's), and resolving a cycle edge
// optimistically -- the way getVariancesWorker's own restart does for the probe, where the
// structural walk underneath still sees every member -- silently answers Covariant for a
// parameter that is really Invariant. Occurrences only accumulate as the estimates rise, so
// Kleene iteration from "not witnessed" terminates in at most one round per lattice step.
func (c *Checker) synvarVariances(symbol *ast.Symbol, typeParameters []*Type) []VarianceFlags {
	if c.synvarProv != nil {
		return c.synvarRound(symbol, typeParameters)
	}
	c.synvarProv = map[*ast.Symbol][]VarianceFlags{}
	defer func() { c.synvarProv = nil }()
	for round, limit := 0, 1; round < limit; round++ {
		known := len(c.synvarProv)
		c.synvarDirty = false
		c.synvarDone = map[*ast.Symbol]bool{}
		c.synvarRound(symbol, typeParameters)
		if !c.synvarDirty {
			break
		}
		if len(c.synvarProv) != known {
			limit = 1
			for _, v := range c.synvarProv {
				limit += 1 + 4*len(v)
			}
		}
	}
	if c.synvarDirty {
		return make([]VarianceFlags, len(typeParameters))
	}
	for sym, v := range c.synvarProv {
		if links := c.varianceLinks.Get(sym); links.variances == nil {
			links.variances = v
		}
	}
	return c.varianceLinks.Get(symbol).variances
}

func (c *Checker) synvarRound(symbol *ast.Symbol, typeParameters []*Type) []VarianceFlags {
	if c.synvarDone[symbol] || c.synvarStackIndex(symbol) >= 0 {
		if v, ok := c.synvarProv[symbol]; ok {
			return v
		}
		return synvarBottom(len(typeParameters))
	}
	v := c.getSyntacticVariances(symbol, typeParameters)
	old, ok := c.synvarProv[symbol]
	if !ok || !slices.Equal(old, v) {
		c.synvarDirty = true
	}
	c.synvarProv[symbol] = v
	c.synvarDone[symbol] = true
	return v
}

func (c *Checker) getSyntacticVariances(symbol *ast.Symbol, typeParameters []*Type) []VarianceFlags {
	w := &synvarWalker{
		c:              c,
		names:          make(map[string]int, len(typeParameters)),
		typeParameters: typeParameters,
		shadow:         map[string]int{},
		co:             make([]bool, len(typeParameters)),
		contra:         make([]bool, len(typeParameters)),
		receiver:       make([]bool, len(typeParameters)),
		unmeas:         make([]bool, len(typeParameters)),
	}
	for i, tp := range typeParameters {
		if tp.symbol != nil && tp.symbol.Name != "" {
			w.names[tp.symbol.Name] = i
		}
	}
	c.synvarStack = append(c.synvarStack, VarianceStackEntry{symbol, typeParameters})
	for _, d := range symbol.Declarations {
		if !ast.IsTypeAliasDeclaration(d) && soundHasReceiverMethod(d.Members()) {
			w.inReceiver = true
			break
		}
	}
	for _, d := range symbol.Declarations {
		w.walkDeclaration(d)
	}
	c.synvarStack = c.synvarStack[:len(c.synvarStack)-1]

	result := make([]VarianceFlags, len(typeParameters))
	for i, tp := range typeParameters {
		modifiers := c.getTypeParameterModifiers(tp)
		if modifiers != 0 && c.compilerOptions.SkipLibCheck.IsTrue() && slices.ContainsFunc(tp.symbol.Declarations, func(d *ast.Node) bool {
			return ast.GetSourceFileOfNode(d).IsDeclarationFile
		}) {
			w.co[i] = w.co[i] || modifiers&ast.ModifierFlagsOut != 0
			w.contra[i] = w.contra[i] || modifiers&ast.ModifierFlagsIn != 0
			modifiers = 0
		}
		switch {
		case modifiers&ast.ModifierFlagsOut != 0 && modifiers&ast.ModifierFlagsIn != 0:
			result[i] = VarianceFlagsInvariant
			continue
		case modifiers&ast.ModifierFlagsOut != 0:
			result[i] = VarianceFlagsCovariant
			continue
		case modifiers&ast.ModifierFlagsIn != 0:
			result[i] = VarianceFlagsContravariant
			continue
		}
		co, contra := w.co[i], w.contra[i]
		switch {
		case co && contra:
			result[i] = VarianceFlagsInvariant
		case co:
			result[i] = VarianceFlagsCovariant
		case contra:
			result[i] = VarianceFlagsContravariant
		default:
			// Not witnessed anywhere in the declaration, exactly what TypeScript's own
			// unrelated-marker test reports as Independent.
			result[i] = VarianceFlagsIndependent
		}
		result[i] = synvarApplyUnmeasurable(result[i], w.unmeas[i])
	}
	for i, receiver := range w.receiver {
		if receiver {
			result[i] |= VarianceFlagsReceiver
		}
	}
	return result
}

// synvarApplyUnmeasurable marks a parameter whose occurrence direction could not be read, so
// that the relater tries identity first and then falls back to a structural comparison
// instead of demanding identical type arguments outright.
//
// The lift out of Independent is not optional. typeArgumentsRelatedTo skips an Independent
// argument before it ever looks at the flag, so without the lift the occurrence vanishes and
// the rule degenerates into ignoring the clause, which re-imports TypeScript's own
// conditional-type hole. Bivariant is the weakest mask that survives, and it is also what
// TypeScript's marker probe reports for the declarations this rule exists for.
//
// A parameter with an `in` or `out` annotation never reaches here: the modifier
// short-circuit above returns first, exactly as getVariancesWorker does.
func synvarApplyUnmeasurable(v VarianceFlags, unmeasurable bool) VarianceFlags {
	if !unmeasurable {
		return v
	}
	if v&VarianceFlagsVarianceMask == VarianceFlagsIndependent {
		v = VarianceFlagsBivariant
	}
	return v | VarianceFlagsUnmeasurable
}

// ---- the walk ----

func (w *synvarWalker) walkDeclaration(d *ast.Node) {
	switch d.Kind {
	case ast.KindTypeAliasDeclaration:
		w.walkType(d.AsTypeAliasDeclaration().Type, synCo)
		return
	case ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindClassExpression:
		for _, kw := range []ast.Kind{ast.KindExtendsKeyword, ast.KindImplementsKeyword} {
			if clause := ast.GetHeritageClause(d, kw); clause != nil {
				for _, e := range clause.AsHeritageClause().Types.Nodes {
					w.walkReferenceArguments(e, synCo)
				}
			}
		}
		w.walkMembers(d.Members(), synCo)
	}
}

func soundHasReceiverMethod(members []*ast.Node) bool {
	for _, m := range members {
		if (ast.IsMethodSignatureDeclaration(m) || ast.IsMethodDeclaration(m)) && !ast.IsStatic(m) &&
			!ast.IsInJSFile(m) && ast.GetThisParameter(m) == nil && soundUsesReceiver(m) {
			return true
		}
	}
	return false
}

func (w *synvarWalker) walkMembers(members []*ast.Node, p synPolarity) {
	for _, m := range members {
		w.walkMember(m, p)
	}
}

func (w *synvarWalker) walkMember(m *ast.Node, p synPolarity) {
	if m == nil {
		return
	}
	mods := m.ModifierFlags()
	if mods&ast.ModifierFlagsStatic != 0 {
		return
	}
	switch m.Kind {
	case ast.KindPropertySignature, ast.KindPropertyDeclaration:
		t := m.Type()
		if t == nil {
			// No annotation: the property's type is inferred and invisible to a syntactic
			// scan. Fall back to the checker's own syntactic reachability test and record
			// a conservative invariant occurrence for every parameter it could mention.
			w.recordPossiblyReferenced(m, synInv)
			return
		}
		w.walkType(t, w.propertyPolarity(mods, t, p))
	case ast.KindMethodSignature, ast.KindMethodDeclaration:
		w.walkSignatureLike(m, p)
	case ast.KindGetAccessor:
		if t := m.Type(); t != nil {
			w.walkType(t, p)
		} else {
			w.recordPossiblyReferenced(m, synCo)
		}
	case ast.KindSetAccessor:
		for _, param := range m.Parameters() {
			if pt := param.Type(); pt != nil {
				w.walkType(pt, synNegate(p))
			} else {
				w.recordPossiblyReferenced(m, synContra)
			}
		}
	case ast.KindIndexSignature:
		for _, param := range m.Parameters() {
			if pt := param.Type(); pt != nil {
				w.walkType(pt, synInv)
			}
		}
		if t := m.Type(); t != nil {
			if m.ModifierFlags()&ast.ModifierFlagsReadonly == 0 {
				p = synvarStoragePolarity(p)
			}
			w.walkType(t, p)
		}
	case ast.KindCallSignature, ast.KindConstructSignature:
		w.walkSignatureLike(m, p)
	case ast.KindConstructor:
		// The constructor belongs to the static side, so its parameters are not members of
		// the instance type. Parameter properties are.
		for _, param := range m.Parameters() {
			if param.ModifierFlags()&ast.ModifierFlagsParameterPropertyModifier == 0 {
				continue
			}
			if pt := param.Type(); pt != nil {
				w.walkType(pt, w.propertyPolarity(param.ModifierFlags(), pt, p))
			} else {
				w.recordPossiblyReferenced(param, synInv)
			}
		}
	}
}

// walkSignatureLike walks a method, call/construct signature, function type or
// constructor type: parameters at the opposite polarity, the return type at this one.
func (w *synvarWalker) walkSignatureLike(m *ast.Node, p synPolarity) {
	shadowed := w.pushShadow(m)
	defer w.popShadow(shadowed)
	ret := m.Type()
	paramPolarity := synNegate(p)
	for _, param := range m.Parameters() {
		if pt := param.Type(); pt != nil {
			w.walkType(pt, paramPolarity)
		} else if paramPolarity != synSkip {
			w.recordPossiblyReferenced(param, paramPolarity)
		}
	}
	if ret != nil {
		w.walkType(ret, p)
		return
	}
	// No return type annotation: the inferred type can only be read, so a conservative
	// covariant occurrence for every parameter the body could mention is enough.
	if m.Body() != nil || m.Kind == ast.KindMethodSignature {
		w.recordPossiblyReferenced(m, synCo)
	}
}

// walkSignatureLikeSkippingParameters reads only a method's return type. The parameters
// are bivariant, so they witness nothing.
func (w *synvarWalker) walkType(n *ast.Node, p synPolarity) {
	if n == nil || p == synSkip {
		return
	}
	switch n.Kind {
	case ast.KindTypeReference:
		name := n.AsTypeReferenceNode().TypeName
		if name.Kind == ast.KindIdentifier && len(n.TypeArguments()) == 0 {
			if i, ok := w.lookup(name.Text()); ok {
				w.record(i, p)
				return
			}
		}
		w.walkReferenceArguments(n, p)
	case ast.KindExpressionWithTypeArguments, ast.KindImportType:
		w.walkReferenceArguments(n, p)
	case ast.KindThisType:
		// `this` is the declaration's own instance type: the recursive occurrence
		// contributes the variance being computed, assumed covariant.
		w.recordAll(p)
	case ast.KindArrayType:
		// Mutable array: the element position is written through, hence invariant.
		w.walkType(n.AsArrayTypeNode().ElementType, synvarStoragePolarity(p))
	case ast.KindTupleType:
		for _, e := range n.AsTupleTypeNode().Elements.Nodes {
			w.walkType(e, synvarStoragePolarity(p))
		}
	case ast.KindTypeOperator:
		op := n.AsTypeOperatorNode()
		switch op.Operator {
		case ast.KindKeyOfKeyword:
			w.walkType(op.Type, synNegate(p))
		case ast.KindReadonlyKeyword:
			// `readonly T[]` / `readonly [A, B]`: no write position left.
			switch inner := op.Type; inner.Kind {
			case ast.KindArrayType:
				w.walkType(inner.AsArrayTypeNode().ElementType, p)
			case ast.KindTupleType:
				for _, e := range inner.AsTupleTypeNode().Elements.Nodes {
					w.walkType(e, p)
				}
			default:
				w.walkType(inner, p)
			}
		}
	case ast.KindUnionType:
		for _, t := range n.AsUnionTypeNode().Types.Nodes {
			w.walkType(t, p)
		}
	case ast.KindIntersectionType:
		for _, t := range n.AsIntersectionTypeNode().Types.Nodes {
			w.walkType(t, p)
		}
	case ast.KindParenthesizedType:
		w.walkType(n.AsParenthesizedTypeNode().Type, p)
	case ast.KindOptionalType:
		w.walkType(n.AsOptionalTypeNode().Type, p)
	case ast.KindRestType, ast.KindNamedTupleMember:
		inner := ast.SkipTypeParentheses(n.Type())
		if ast.IsRestTypeNode(n) || hasDotDotDotToken(n) {
			switch {
			case ast.IsTupleTypeNode(inner):
				for _, e := range inner.Elements() {
					w.walkType(e, p)
				}
				return
			case ast.IsArrayTypeNode(inner):
				inner = inner.AsArrayTypeNode().ElementType
			case ast.IsTypeReferenceNode(inner) && len(inner.TypeArguments()) == 1 &&
				w.c.resolveTypeReferenceName(inner, ast.SymbolFlagsType, true) == w.c.globalArrayType.symbol:
				inner = inner.TypeArguments()[0]
			}
		}
		w.walkType(inner, p)
	case ast.KindFunctionType, ast.KindConstructorType:
		w.walkSignatureLike(n, p)
	case ast.KindTypeLiteral:
		outer := w.inReceiver
		w.inReceiver = outer || soundHasReceiverMethod(n.AsTypeLiteralNode().Members.Nodes)
		w.walkMembers(n.AsTypeLiteralNode().Members.Nodes, p)
		w.inReceiver = outer
	case ast.KindIndexedAccessType:
		// T[K] is covariant in T for a fixed K; the index itself is a classification
		// position.
		ia := n.AsIndexedAccessTypeNode()
		w.walkType(ia.ObjectType, p)
		w.walkType(ia.IndexType, synInv)
	case ast.KindConditionalType:
		// A conditional type is not monotone in its check or extends type. Reading an
		// occurrence there as invariant is a definite answer the measurement never gave,
		// and treating it as no occurrence at all imports TypeScript's own conditional-type
		// hole, which sound mode may not do. So it is an occurrence whose direction cannot
		// be read, and the relater falls back to a structural comparison. The branches are
		// ordinary type positions either way.
		ct := n.AsConditionalTypeNode()
		w.walkType(ct.CheckType, synUnmeas)
		w.walkType(ct.ExtendsType, synUnmeas)
		w.walkType(ct.TrueType, p)
		w.walkType(ct.FalseType, p)
	case ast.KindMappedType:
		mt := n.AsMappedTypeNode()
		if tp := mt.TypeParameter; tp != nil {
			if cons := tp.AsTypeParameterDeclaration().Constraint; cons != nil &&
				!(cons.Kind == ast.KindTypeOperator && cons.AsTypeOperatorNode().Operator == ast.KindKeyOfKeyword) {
				w.walkType(cons, synInv)
			}
		}
		w.walkType(mt.NameType, synInv)
		if mt.Type != nil {
			if mt.ReadonlyToken == nil || mt.ReadonlyToken.Kind == ast.KindMinusToken {
				p = synvarStoragePolarity(p)
			}
			w.walkType(mt.Type, p)
		}
	case ast.KindTypePredicate:
		w.walkType(n.AsTypePredicateNode().Type, synInv)
	case ast.KindTemplateLiteralType:
		n.ForEachChild(func(child *ast.Node) bool {
			if child.Kind == ast.KindTemplateLiteralTypeSpan {
				w.walkType(child.AsTemplateLiteralTypeSpan().Type, p)
			}
			return false
		})
	case ast.KindTypeQuery, ast.KindLiteralType, ast.KindInferType:
		// `typeof x` and `infer U` cannot name one of this declaration's type parameters
		// in a position this rule measures.
	}
}

// walkReferenceArguments walks the type arguments of a reference to another generic,
// composing this position's polarity with that generic's own variance.
func (w *synvarWalker) walkReferenceArguments(n *ast.Node, p synPolarity) {
	args := n.TypeArguments()
	if len(args) == 0 {
		return
	}
	variances := w.referencedVariances(n)
	for i, a := range args {
		ap := synInv
		outer := w.inReceiver
		if i < len(variances) {
			ap = synCompose(p, variances[i])
			w.inReceiver = outer || variances[i]&VarianceFlagsReceiver != 0
		}
		w.walkType(a, ap)
		w.inReceiver = outer
	}
}

func (w *synvarWalker) referencedVariances(n *ast.Node) []VarianceFlags {
	c := w.c
	sym := c.resolveTypeReferenceName(n, ast.SymbolFlagsType, true /*ignoreErrors*/)
	if sym == nil || sym == c.unknownSymbol {
		return nil
	}
	switch {
	case sym == c.globalArrayType.symbol:
		return []VarianceFlags{VarianceFlagsInvariant}
	case sym.Flags&ast.SymbolFlagsTypeAlias != 0:
		c.getDeclaredTypeOfSymbol(sym)
		if len(c.typeAliasLinks.Get(sym).typeParameters) == 0 {
			return nil
		}
		return c.getAliasVariances(sym)
	case sym.Flags&(ast.SymbolFlagsClass|ast.SymbolFlagsInterface) != 0:
		t := c.getDeclaredTypeOfSymbol(sym)
		if t == nil || t.objectFlags&ObjectFlagsClassOrInterface == 0 {
			return nil
		}
		tps := t.AsInterfaceType().TypeParameters()
		if len(tps) == 0 {
			return nil
		}
		return c.soundIteratorVariances(t, c.getVariances(t))
	}
	return nil
}

// recordPossiblyReferenced is the fallback for a member with no type annotation: the
// checker's own syntactic reachability test decides which type parameters the inferred
// type could mention, and each of those gets an occurrence at polarity p.
func (w *synvarWalker) recordPossiblyReferenced(node *ast.Node, p synPolarity) {
	for name, i := range w.names {
		if _, shadowed := w.shadow[name]; shadowed {
			continue
		}
		tp := w.typeParameterAt(i)
		if tp == nil || w.c.isTypeParameterPossiblyReferenced(tp, node) {
			w.record(i, p)
		}
	}
}

func (w *synvarWalker) typeParameterAt(i int) *Type {
	if i < len(w.typeParameters) {
		return w.typeParameters[i]
	}
	return nil
}

func (w *synvarWalker) lookup(name string) (int, bool) {
	if _, shadowed := w.shadow[name]; shadowed {
		return 0, false
	}
	i, ok := w.names[name]
	return i, ok
}

func (w *synvarWalker) pushShadow(m *ast.Node) []string {
	var pushed []string
	for _, tp := range m.TypeParameters() {
		name := tp.Name().Text()
		if _, ours := w.names[name]; ours {
			w.shadow[name]++
			pushed = append(pushed, name)
		}
	}
	return pushed
}

func (w *synvarWalker) popShadow(pushed []string) {
	for _, name := range pushed {
		w.shadow[name]--
		if w.shadow[name] == 0 {
			delete(w.shadow, name)
		}
	}
}

// synvarStoragePolarity is the polarity a mutable storage slot takes: an array or tuple
// element, or a writable data property. The slot is read and written through the same
// declared type, so an occurrence in it is invariant. Inside a conditional type's check or
// extends clause there is no value: `[T] extends [Box<infer X>] ? X : never` writes the slot
// nowhere, it only defeats distribution, so the slot keeps the incoming occurrence and the
// projection helper stays measurable.
func synvarStoragePolarity(p synPolarity) synPolarity {
	if p == synUnmeas {
		return synUnmeas
	}
	return synInv
}

// propertyPolarity is the polarity of a data-property position, including a constructor
// parameter property.
//
// Two references to the same generic are decided by its variance table and never reach the
// structural property comparison, so a writable property has to be invariant here or the
// property rule is silently off for every such pair: `Box<Dog>` stands in for `Box<Animal>`
// with a writable `value`, which is the hole the rule exists to close.
//
// `readonly` has no write position and keeps the incoming polarity. So does a phantom
// variance marker, for the reason Rule P gives at the structural rule: an uncallable
// function's type argument cannot be observed, so no write through one alias can be read
// back through the other. The test is the structural rule's own, so the table cannot demand
// invariance where the rule itself would exempt the property.
func (w *synvarWalker) propertyPolarity(mods ast.ModifierFlags, t *ast.Node, p synPolarity) synPolarity {
	if mods&ast.ModifierFlagsReadonly != 0 {
		return p
	}
	if synvarMarkerCandidate(t) && w.c.soundPropUninhabitedMarker(w.c.getTypeFromTypeNode(t)) {
		return p
	}
	return synvarStoragePolarity(p)
}

// synvarMarkerCandidate reports whether a type node could denote a call-signature-only
// object type, which is the only shape Rule P exempts. A keyword, a union, an array or a
// conditional cannot be one, and the syntactic rule exists to avoid resolving a type for
// every member it reads, so those are answered without asking the checker.
func synvarMarkerCandidate(n *ast.Node) bool {
	for n != nil && n.Kind == ast.KindParenthesizedType {
		n = n.AsParenthesizedTypeNode().Type
	}
	if n == nil {
		return false
	}
	switch n.Kind {
	case ast.KindFunctionType, ast.KindTypeReference, ast.KindImportType, ast.KindTypeLiteral:
		return true
	}
	return false
}
