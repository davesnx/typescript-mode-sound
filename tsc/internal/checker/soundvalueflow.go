package checker

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
)

// The value-flow relation.
//
// A sound gate has to know whether the thing being written to belongs to sound-compiled
// source. Reading that from the node the checker happens to be on makes the answer depend on
// checking order, and worse, the answer is then cached in a relation keyed on the type pair
// alone, so which file asked first decides what every later site sees.
//
// So the decision moves to the call site. A write, an argument, a return or a construction
// decides once, before it asks any relation question, whether this target's own declaration
// is sound-compiled, and passes either the ordinary assignable relation or this one. Gates
// inside the relater then read the relation instead of a mutable field, which makes them pure
// functions of the question asked, and the relation is part of the cache key, so two sites
// that disagree no longer share an answer.
//
// The trust boundary moves with it, and becomes what it should always have been: a call
// written in sound-compiled source into a signature declared in a `.d.ts` is checked the
// ordinary way, because the program does not choose how its dependencies were declared.
// Classification questions, declaration conformance and variance measurement keep the
// ordinary relation throughout.

// The inferred tier. A `.js` or `.jsx` file under checkJs gets its types from JSDoc comments
// and from inference, never from annotation syntax a checker verified, so the sound gates do
// not apply to the code inside it: a comment a human wrote for documentation is not a
// declaration, and holding it to the sound rules produces noise rather than findings.
//
// Its declarations are still consumed as checked from the outside, so a TypeScript site
// writing into a JSDoc-annotated target is governed exactly as it would be for a TypeScript
// declaration. Only the site moves the boundary, never the target.
//
// This is a site choice, not something the relater reads. Every value-flow site already
// chooses its relation before asking anything, so choosing the ordinary relation for a
// JavaScript site keeps the relater a pure function of the relation and the two types, and
// keeps the choice a pure function of the site node and the target declaration.
func (c *Checker) vfSiteIsInferredTier(site *ast.Node) bool {
	return site != nil && ast.IsInJSFile(site)
}

// vfRelation is the relation for one value-flow site, chosen from the target's declaration.
func (c *Checker) vfRelation(targetDecl *ast.Node) *Relation {
	if c.sound && c.soundGateApplies(targetDecl) {
		return c.soundValueFlowRelation
	}
	return c.assignableRelation
}

// vfRelationSym is vfRelation for a target symbol. A symbol whose declarations legally span a
// declaration file and a sound-compiled augmentation is gated when any contributing
// declaration is sound-compiled, never by the value declaration alone.
func (c *Checker) vfRelationSym(target *ast.Symbol) *Relation {
	if !c.sound || target == nil {
		return c.assignableRelation
	}
	if slices.ContainsFunc(target.Declarations, c.soundGateApplies) || c.soundGateApplies(target.ValueDeclaration) {
		return c.soundValueFlowRelation
	}
	return c.assignableRelation
}

// vfRelationForWriteTarget is vfRelationSym for an assignment's left-hand side, which the
// caller holds as an expression rather than as a symbol.
func (c *Checker) vfRelationForWriteTarget(left *ast.Node) *Relation {
	if !c.sound || c.vfSiteIsInferredTier(left) {
		return c.assignableRelation
	}
	if sym := c.symbolNodeLinks.Get(left).resolvedSymbol; sym != nil {
		return c.vfRelationSym(sym)
	}
	// An element access, or a target whose symbol did not resolve: fall back to the file the
	// write itself is written in.
	return c.vfRelation(left)
}

// The relation-parameterised forms of the three entry points that hardcode the assignable
// relation. A value-flow site calls one of these with the target declaration in hand; every
// classification and declaration-conformance site keeps calling the plain form.
func (c *Checker) checkTypeAssignableToVF(source *Type, target *Type, errorNode *ast.Node, headMessage *diagnostics.Message, targetDecl *ast.Node) bool {
	return c.checkTypeRelatedToEx(source, target, c.vfRelationAt(errorNode, targetDecl), errorNode, headMessage, nil)
}

// vfRelationAt is vfRelation with the inferred tier applied: a site in a JavaScript file asks
// the ordinary relation whatever the target is.
func (c *Checker) vfRelationAt(site *ast.Node, targetDecl *ast.Node) *Relation {
	if c.vfSiteIsInferredTier(site) {
		return c.assignableRelation
	}
	return c.vfRelation(targetDecl)
}

func (c *Checker) checkTypeAssignableToElabVF(source *Type, target *Type, errorNode *ast.Node, expr *ast.Node, headMessage *diagnostics.Message, targetDecl *ast.Node) bool {
	return c.checkTypeRelatedToAndOptionallyElaborate(source, target, c.vfRelationAt(errorNode, targetDecl), errorNode, expr, headMessage, nil)
}

func (c *Checker) checkTypeAssignableToElabVFRel(source *Type, target *Type, errorNode *ast.Node, expr *ast.Node, headMessage *diagnostics.Message, relation *Relation) bool {
	return c.checkTypeRelatedToAndOptionallyElaborate(source, target, relation, errorNode, expr, headMessage, nil)
}

// isAssignableKind reports whether relation is the assignable relation or the value-flow
// relation, which is the assignable relation plus the sound gates. Every leniency the
// ordinary assignable relation has must apply to both, or the value-flow relation differs
// from assignable in ways that have nothing to do with any sound gate.
func (c *Checker) isAssignableKind(relation *Relation) bool {
	return relation == c.assignableRelation || relation == c.soundValueFlowRelation
}

// soundVFGate is what a sound gate inside the relater consults. It is a pure function of the
// relation the caller chose.
func (r *Relater) soundVFGate() bool {
	return r.c.sound && r.relation == r.c.soundValueFlowRelation
}

// soundRecheckCall is the argument half of the mechanism. Overload resolution selects a
// candidate with the ordinary relation, because choosing which overload applies is a
// classification question; only the chosen signature's arguments are then re-checked under
// the value-flow relation. Argument errors are otherwise reported only when every candidate
// failed the ordinary relation, so without this pass the value-flow relation would never
// reach an argument site at all.
func (c *Checker) soundRecheckCall(node *ast.Node, args []*ast.Node, signature *Signature) {
	if !c.sound || signature == nil || c.vfSiteIsInferredTier(node) || !c.soundGateApplies(signature.declaration) {
		return
	}
	var diags []*ast.Diagnostic
	c.isSignatureApplicable(node, args, signature, c.soundValueFlowRelation, CheckModeNormal, true /*reportErrors*/, &diags)
	for _, d := range diags {
		c.addDiagnostic(d)
	}
}

// ---- Element reachability ----
//
// Sound array and tuple invariance applies only when at least one of the two element types is
// reachable from sound-compiled source. An element type is reachable when it is a primitive,
// literal, template literal, string mapping, `any`, `unknown`, `never` or the non-primitive
// `object` type, since those have no declaration file and are written in the program's own
// source at every use; or its own declaration lives in a sound-compiled file; or, for a
// structural type, at least one of its property declarations does; or it is itself an array or
// tuple with a reachable element type. Otherwise the array is a trust-boundary value and keeps
// the ordinary covariant rule.
//
// Either side is enough: an array with one sound-declared element type is a value the program
// can write through, whichever side of the comparison it is on. The primitive clause is
// load-bearing. Without it `string[]` into `(string | number)[]` stops being rejected, because
// `string` has no declaration file.
//
// This removes a class of finding the trust boundary should never have produced: an array of
// two element types the program cannot name in its own source. It was measured to cost nothing
// in diagnostics or time on five projects, eighty-nine package configurations and
// sixty-three witnesses. Its original performance motivation was measured false and retracted;
// this is the soundness-precision argument, which is a different one.
//
// A variance measurement instantiates the generic with marker type parameters, which have no
// symbol and no declaration, so an array occurrence inside a third-party generic is not
// reachable and measures covariant.

const soundReachDepth = 4

// soundElemReachable is the cached predicate. An in-progress answer reads as "not reachable",
// which makes a cyclic type non-invariant rather than looping.
func (c *Checker) soundElemReachable(t *Type) bool {
	if c.soundReachCache == nil {
		c.soundReachCache = make(map[*Type]bool)
	}
	if v, ok := c.soundReachCache[t]; ok {
		return v
	}
	c.soundReachCache[t] = false
	v := c.soundElemReachableWorker(t, 0)
	c.soundReachCache[t] = v
	return v
}

func (c *Checker) soundElemReachableWorker(t *Type, depth int) bool {
	if t.flags&(TypeFlagsPrimitive|TypeFlagsAnyOrUnknown|TypeFlagsNever|TypeFlagsTemplateLiteral|TypeFlagsStringMapping|TypeFlagsNonPrimitive) != 0 {
		return true
	}
	if t.flags&TypeFlagsUnionOrIntersection != 0 {
		if depth >= soundReachDepth {
			return false
		}
		for _, m := range t.Types() {
			if c.soundElemReachableWorker(m, depth+1) {
				return true
			}
		}
		return false
	}
	if c.soundSymbolReachable(t.symbol) {
		return true
	}
	if t.alias != nil && c.soundSymbolReachable(t.alias.symbol) {
		return true
	}
	if t.flags&TypeFlagsObject == 0 {
		// A type parameter, an indexed access, a conditional: nothing the program's own
		// source declares. A variance marker has no symbol at all.
		return false
	}
	if depth >= soundReachDepth {
		return false
	}
	if c.isArrayOrTupleType(t) {
		return slices.ContainsFunc(c.getTypeArguments(t), func(a *Type) bool { return c.soundElemReachableWorker(a, depth+1) })
	}
	return slices.ContainsFunc(c.getPropertiesOfType(t), c.soundSymbolReachable)
}

func (c *Checker) soundSymbolReachable(sym *ast.Symbol) bool {
	if sym == nil {
		return false
	}
	return slices.ContainsFunc(sym.Declarations, c.soundGateApplies)
}

// soundArrElemsReachable answers for the element-identity fast path: the element pair itself.
func (c *Checker) soundArrElemsReachable(se *Type, te *Type) bool {
	return c.soundElemReachable(se) || c.soundElemReachable(te)
}

// soundRefElemsReachable answers for the variance-table branch. It decides only for an array,
// readonly array or tuple target; every other generic keeps whatever the caller decided.
func (c *Checker) soundRefElemsReachable(source *Type, target *Type) bool {
	tgt := source.Target()
	if tgt != c.globalArrayType && tgt != c.globalReadonlyArrayType && tgt.objectFlags&ObjectFlagsTuple == 0 {
		return true
	}
	if slices.ContainsFunc(c.getTypeArguments(source), c.soundElemReachable) {
		return true
	}
	if slices.ContainsFunc(c.getTypeArguments(target), c.soundElemReachable) {
		return true
	}
	return false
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
