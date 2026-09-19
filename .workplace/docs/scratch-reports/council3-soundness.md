# Council v3 review — completeness and soundness

## 1. Inspected

- Full text: `sound-plan-v3.md` (2219 lines, all sections A-M + appendix),
  `sound-plan-v2.md` (for delta context), all five studies under
  `unsoundness/`.
- Full text, all rows: `ledger/01-classes-objects.md` (25 rows, C1-C25),
  `ledger/02-narrowing-flow.md` (47 rows, N1-N47), `ledger/03-type-operators-generics.md`
  (29 rows, G1-G29), `ledger/04-modules-runtime-interop.md` (70 rows, M1-M80),
  `ledger/05-dogfood-real-projects.md` (the false-positive/false-negative
  analysis across zod/hono/fastify/redux/zx).
- Every appendix row (171 IDs) read and cross-checked against its mapped
  section; this exceeds the 25-row sample floor.
- Checker source read directly: `checker.go:14162-14183` (`soundGateApplies`,
  `soundGateAppliesToSymbol`), `checker.go:5962-6055` (`checkVariableLikeDeclaration`),
  `checker.go:17217-17276` (`checkDeclarationInitializer`, binding-pattern
  padding), `checker.go:4328-4380` (`checkClassLikeDeclaration`, the
  `extends`/`implements` heritage check).
- Probes re-run against the shipped `tsgo-sound` binary (Version 7.1.0-dev):
  G1 (generic-receiver write, all vectors still open), G22 (tuple invariance
  dispatch, still open), N22 (narrowing survives a reaching call, still
  open), M40 (enum reverse map, still open) — all confirmed exit 0 under
  `--noEmit --strict --sound`, matching the ledgers' claims.

## 2. The plan in 5 lines

v3 keeps v2's architecture (gates inside the checker, structural typing,
invariance for mutable properties/arrays/tuples/Map/Set) and adds two
design invariants (relation purity, no asymptotic blowup) forced by a
dogfood pass that found the shipped Phase 1 gates were 86% false positives
on real code. It fixes the trust-boundary gating bug, makes narrowing and
conditional types always use the ordinary relation, makes freshness
recursive, scopes `exactOptionalPropertyTypes` to the trust boundary, and
closes several new "one level up" holes (generic-receiver writes, tuple
dispatch, Map/Set, detached `this`, base-constructor virtual calls). It
reorganizes phasing around measured dogfood cost rather than assumed cost,
and appends a 171-row hole inventory mapping every ledger finding to a
section, phase, or justified out-of-scope entry.

## 3. Findings

### [BLOCKER] Freshness conflates "container is unaliased" with "everything reachable from it is unaliased"

**Witness 1 — spread's own stated justification is false.** §B.3 claims,
verbatim: *"the result of any spread expression (already fresh by
construction, since spread copies)."* Object/array spread in JS is a
**shallow** copy: the top-level object is new, but any property holding a
reference type is the *same* reference as in the source. Constructed
witness (mechanism unbuilt, so not runnable, but every step follows
directly from the plan's own rules):

```ts
interface Box { arr: (string | number)[] }
const shared: string[] = ["a"];
const src = { arr: shared };
const wide: Box = { ...src };   // "fresh by construction" per §B.3
wide.arr.push(42);
shared[1].toUpperCase();        // TypeError at runtime
```

**Witness 2 — the same gap through a fresh-marked lib function.** §B.3
marks `Array.prototype.map`/`.filter`/`.slice`/`.concat` fresh. Each
returns a *new array*, but for an array of **objects**, each *element* is
the same object reference as in the source array:

```ts
const arr: { value: number }[] = [{ value: 1 }];
const wide: { value: number | string }[] = arr.map(x => x);  // map is `fresh`
wide[0].value = "oops";
arr[0].value.toFixed(2);        // TypeError at runtime
```

**Witness 3 — an object literal whose property value is a bound
reference.** §B.3's own reject example (`const w={v:"hello"}; const
g:{v:string|number}=w`) correctly rejects a *bound* value at the top
level. But the recursive-freshness text ("nested inside another fresh
literal") only illustrates literal-inside-literal (an array literal
inside an object literal, both syntax). It never states that a
non-literal value nested one level in — `{ items: existingArray }` — must
be independently disqualified. As written, the object literal itself is
"built directly at the widening site," so by the literal reading it is
fresh, and `existingArray` (still referenced elsewhere) rides through:

```ts
let existingArray: string[] = ["a"];
const box: { items: (string | number)[] } = { items: existingArray };  // object literal is "fresh"
box.items.push(42);
existingArray[1].toUpperCase(); // TypeError at runtime
```

All three witnesses are the *headline hole this entire plan exists to
close* (a covariant view over a mutable container corrupting a live
alias), reopened through the mechanism (§B.3) built to fix the false
positives the first version of this same fix produced. This is the
single highest-stakes spot in the plan, because §A.3 was written after one
freshness/invariance defect already cost 1386s/209GB and 86% false
positives — the exact same category of "provably safe" claim that turns
out false on inspection.

**Section to change:** §B.3 (freshness definition), §D.5 (the fresh-marker
table for `map`/`filter`/`slice`/`concat`/spread).
**Proposed rule text:** "A value is fresh at a widening site only if every
reference-typed value reachable from it — recursively, through every
property and element position that a target's own type structurally
exposes as writable — is *itself* independently fresh (a literal built at
this site, an evolving array not yet captured, or a fresh-marked call
result), or is never subsequently write-checked through the widened type.
Freshness of a container (a spread result, a `.map()`/`.slice()` result)
establishes only that the *container itself* has no other binding; it
does not establish that any reference-typed property or element the
container holds is unaliased. A shallow-copy operation (spread, `.slice()`,
`.concat()`, `Object.assign` onto a fresh target, a `.map()`/`.filter()`
callback that returns one of its own arguments unchanged) is fresh at the
top level only; invariance still applies at every nested writable
position unless that specific nested value is independently proven
fresh." Recommend adding this as its own numbered acceptance program
(§L) before Increment 2 ships, since it directly load-bears on §A.3's own
stated purpose.

### [BLOCKER] Trust-tier lookup for a merged (`.d.ts` + sound) symbol is undefined and verified order-dependent in the actual code

`soundGateAppliesToSymbol` (`checker.go:14172-14183`) is:

```go
func (c *Checker) soundGateAppliesToSymbol(target *ast.Symbol) bool {
	if target == nil { return false }
	decl := target.ValueDeclaration
	if decl == nil && len(target.Declarations) != 0 {
		decl = target.Declarations[0]
	}
	return c.soundGateApplies(decl)
}
```

This picks **one** representative declaration node for the whole symbol.
§D.10 explicitly *permits* a sound-mode file to augment a trusted ambient
module ("augmentation of a trusted ambient module stays legal"), which
means a merged symbol whose declarations span a `.d.ts` file and a
sound-compiled augmentation is a **legal, expected** construction under
v3 — yet nothing in §A.2, §B.2, §D.10, or §G.7 says which of the two
declarations governs `ValueDeclaration`/`Declarations[0]` for such a
symbol, and the binder's choice is not specified as stable or
sound-mode-aware anywhere in this plan. Depending on load order and the
pre-existing (non-sound-aware) binder rule for which declaration becomes
`ValueDeclaration`, the *same* merged property could be permanently
treated as `declared` tier (silently exempt from every sound gate even
though its "real" declaration is sound-compiled) or the reverse. This is
the same class of defect Invariant 1 exists to eliminate — dogfood 5.7's
"the answer depends on which file resolved it first" — relocated from
conditional-type instantiation caching to trust-tier resolution for a
declaration-merged symbol.

**Section to change:** §A.2 (trust tiers), §D.10 (augmentation rules),
`soundGateAppliesToSymbol`'s own contract comment.
**Proposed rule text:** "For a symbol with declarations in more than one
file, `soundGateAppliesToSymbol` returns true if *any* declaration is in a
sound-compiled file (maximally protective — a property a sound file
contributed to a merged symbol is gated even when a `.d.ts` also
contributes to the same symbol name), not the symbol's `ValueDeclaration`
or `Declarations[0]` alone." Add an acceptance program: an ambient
`.d.ts` interface augmented (§D.10-legal) by two sound-compiled files
loaded in each of two orders; assert identical gate behavior in both
orders.

### [SHOULD-FIX] A value-flow call site the plan's own enumeration misses: binding-pattern/parameter default values

§A.3 names exactly four value-flow call sites: `checkAssignmentOperator`,
argument checking, return checking, property construction. Reading the
checker directly: a destructuring/parameter default value is checked via
`checkVariableLikeDeclaration` → `checkTypeAssignableToAndOptionallyElaborate`
(`checker.go:6047`) and, for parameter binding-pattern padding, via
`checkDeclarationInitializer` (`checker.go:17217-17241`) — both distinct
call paths from the four named sites. Neither the plan text nor the
appendix names this site. If `soundValueFlowRelation` selection is wired
only into the four enumerated sites, a default value assigned to an
invariant target property — `function f({box = sharedDefault}: {box?:
{value: number | string}})`, where `sharedDefault` is a non-fresh,
elsewhere-referenced binding — silently uses the ordinary (covariant)
relation, reopening §B.1's headline hole one level up, in the same shape
ledger 03 already found twice (G1 for type parameters, G22 for tuples).

**Section to change:** §A.3 (enumerate this site explicitly), appendix
(no row currently covers it).
**Proposed rule text:** "Value-flow sites requiring the choice between
`assignableRelation` and `soundValueFlowRelation`: assignment, argument
passing, return, property/array-literal construction, spread, `satisfies`,
and a binding-pattern or parameter default-value initializer checked
against its own declared/contextual property type." Add a regression
program pairing a fresh-literal default (accept) against a bound,
non-fresh default (reject).

### [SHOULD-FIX] No structural enforcement of Invariant 1, only behavioral tests

§A.3's fix for the array-invariance bug depends on `getVariances`/
`isTypeRelatedTo` taking the chosen relation as a **plain parameter**,
never a mutable checker-instance field (`c.currentNode`, or any renamed
equivalent). As stated, this is architecturally correct. But the plan's
only enforcement mechanism is the acceptance-program list (§L, programs
37-45) — behavioral tests. The *original* bug passed the shipped seven
gates' own test suite; it was only found by dogfooding real code. A
behavioral test proves the specific programs it encodes are correct; it
does not prove no code path anywhere in `getVariances`'s call graph reads
checker-instance state. Recommend a structural safeguard in addition:
a CI check (grep- or lint-based) that forbids any read of a
checker-instance-scoped field inside the `getVariances`/`isTypeRelatedTo`/
`compareSignaturesRelated` call graph, so a future refactor cannot
silently reintroduce the same defect through a differently-named field.

### [SHOULD-FIX] §G.1 (detached `this`) is scheduled without the measurement gate its own ledgers ask for

Both ledgers rate this hole's frequency **High**: ledger 01 ("passing
`obj.method` as a bare callback... is extremely common," citing F86);
ledger 04, M31 ("High. §L Q7 defers it for exactly this reason.
Unmeasured."). §G.1's rule text covers "a callback-typed target position
(a **parameter**, variable, or property..." — meaning it applies to
argument positions too, not just assignment. Every stdlib callback
parameter with no explicit `this` (`Array.prototype.forEach`/`.map`,
`Map`/`Set.forEach` before the Tier B fix) qualifies as "no explicit
`this`" today, so `arr.forEach(this.processItem)` — an extremely common
shape for iterating and dispatching to an instance method — would be
rejected the same way `new Counter().increment` assigned to `()=>void`
is. §K.3 schedules this as a plain Phase 2 ship item with no dogfood
re-run, unlike §B.8 (readonly-parameter inference), which explicitly
defers exactly because "the array gate's own unmeasured-inference-rule
cost was the single largest false-positive source found." Given the
ledgers' own risk rating and the plan's own precedent, this asymmetry is
inconsistent. Recommend: run §G.1 (warning-only) against the five dogfood
projects before scheduling it as an enforced Phase 2 rule, symmetric to
§B.8.

**`.bind()` check:** verified separately that this is likely sound —
`CallableFunction.bind`'s signature already strips the bound `this` from
the result type, `strictBindCallApply` is already forced and already
verified correct (ledger 03, G20), and Tier B removes the untyped
`Function.prototype.bind` overload that would otherwise leak `any`. No
counter-example found for `.bind()` specifically.

### [SHOULD-FIX] Freshness and the C.2 "no other reference" exemption are two different, differently-powered mechanisms that should be one

§C.2 already builds a whole-declaration "no other reference reaches `o`
anywhere in the program" analysis for narrowing invalidation, explicitly
cached the way `isPastLastAssignment` is. This is *strictly more powerful*
than §B.3's freshness (literal-at-this-site, evolving array, or
fresh-marked call only). The two are never unified. Concrete cost: §E.3
rejects `Object.assign(t, patch)` for **any** `t` that isn't a literal at
the call site, even when `t` is a local variable §C.2's own analysis could
prove has no other reference anywhere in the program — an unforced,
unmeasured false-positive source for an extremely common mutate-in-place
idiom, banned "because aliasing is out of scope" when the plan's own
narrowing mechanism already has the machinery to rule the aliasing out
in the common case. Recommend building one shared escape-analysis
primitive ("is X provably unaliased from this point forward") used by
both §B.3/E.3 and §C.2, rather than shipping two different tests with
different power for what is the same underlying question.

### [SHOULD-FIX] No verification rule for a future user-facing `fresh` annotation

Unlike `unsafeCast` (§D.6) and type-guard bodies (§D.7), both of which
state exactly what is accepted unverified, `fresh` has no such rule. It
is safe for v1 only because §M's Open Question 1 recommends it stay a
closed, human-audited lib-only list. The moment that question is
revisited (as the plan itself anticipates — "add user-facing syntax only
if Phase 2 dogfooding shows real application code needs to mark its own
functions fresh"), `function id<T>(x: T): fresh T { return x }` becomes
silently unsound with no rule to reject it. Recommend specifying now,
ahead of that reopening: "`fresh` on a user-declared signature is
accepted only when the checker can prove the return expression is itself
fresh by this section's own rules (a fresh literal, a spread of an
already-fresh value, or a fresh-marked call on an argument that is itself
proven fresh); a bare parameter, captured variable, or `this` returned
unchanged is rejected, not silently trusted," matching D.7's own pattern.

### [NIT] §F.8/G16's cross-reference to §A.1 is false as the document stands

§F.8 states G16 (overload-implementation return checking, the uncovered
per-branch part) is "**Named explicitly in Section A.1's out-of-scope
list**." §A.1's out-of-scope list, verbatim, has exactly four entries:
termination, aliasing without ownership, host/`.d.ts`-lie bugs, and
unbound `this` (which the same section says is *no longer* on the list).
Overloads are not mentioned anywhere in §A.1. This is a direct,
easily-verified internal contradiction between two sections (the
"consistency" axis this review was asked to check). Fix: either add a
fifth §A.1 entry ("per-branch overload-implementation soundness,
Microsoft's own permanent 'Design Limitation' #47939, partial mitigation
only") or correct F.8's cross-reference.

### [NIT] C7 converts an explicitly open ledger question into a "Decision" without the verification the ledger itself asked for

Ledger 01 frames method-syntax write-blocking as unresolved: "I have not
proven no counterexample exists," and Question 1 asks the designer to
choose between commissioning a counterexample search or accepting the
weaker, tested-sufficient behavior. The appendix (C7) states: "Decision:
contravariance alone judged sufficient (no counterexample found); plan
text corrected, no separate fix scheduled" — with no additional search
performed. On the merits I believe this conclusion is likely *correct*:
a method reassignment is only ever observed by being *called*, and every
future call already type-checks against the declared (contravariantly-verified)
signature, unlike a mutable data property, whose read is not similarly
re-checked at each use. But the plan should say this reasoning
explicitly rather than asserting "no counterexample found" as if that
alone settles it — precisely the pattern (an unverified "this should be
fine" assumption) that produced the array-invariance and
`exactOptionalPropertyTypes` disasters this whole document exists to
correct.

### [NIT] Out-of-scope list: one missed cooperative, lint-level mitigation

Cross-realm `instanceof` (N4) is honestly scoped out (a JS runtime fact,
not reproducible in a single process, not a type-system defect). But the
plan misses its own precedent: `Array.isArray` exists specifically as the
cross-realm-safe alternative to `instanceof Array`, and the plan already
recommends an equivalent lint-level nudge elsewhere for an unfixable-at-the-type-level
case (N41, "recommends `Object.keys`/`Object.entries` over bare
`for...in`"). A parallel advisory diagnostic — recommend `Array.isArray`
specifically when narrowing via `instanceof Array` — would be free and
consistent with the plan's own pattern. Not blocking; a genuine but minor
completeness gap given the brief's specific prompt about this row.
Separately, confirmed `setTimeout`'s return type (M38) *is* already
handled cooperatively (an opaque `TimerHandle`, Tier B) — not an omission,
contrary to what the phrasing of the review prompt might suggest; and
generator `TReturn` (G27) is honestly flagged "not falsified either way,"
which is the correct posture for an unresolved item, not a misclassification.

### [Argued, no witness found] Narrowing/conditional-type exemption + a computed property type + a write

Attempted to construct a hole where §C.1/F.4's "narrowing and
conditional-type `extends` never select the sound relation" combines with
a mapped/conditional type computing a property type from `T extends
Animal[] ? X : Y`, then a write corrupts something. Two candidate
constructions (a generic-receiver mutating-method call fed by a
conditional-typed argument; a concrete assignment whose target type name
was itself computed by a conditional) are both independently closed: the
first by §B.5 vector 4's own generic-receiver mutating-method re-check,
which fires regardless of how the argument's type was named; the second
because the actual value-flow check (assignment/argument/property
construction) is a separate, structural, recursive comparison that
reapplies invariance to whatever concrete type a conditional expression
resolved to, independent of how that name was computed. I could not
construct a runtime-crashing witness. This holds **only if** every
value-flow site's invariance check is fully structural/recursive and
never short-circuited by a relation-tagged cache returning an
`assignableRelation`-computed "related" answer for a `soundValueFlowRelation`
query on the same type pair — which is exactly the same requirement as
the [SHOULD-FIX] Invariant-1-enforcement finding above. Recommend the
plan state this argument explicitly in §C.1/F.4 rather than leaving a
reviewer to reconstruct it, since the interaction between two
independently-stated rules is exactly the kind of gap this review was
built to look for.

## 4. Verdict against the user's bar

The bar, verbatim: "keep rethinking the design until sound is actually
something realistic across the board in TypeScript. All soundness issues
should be fixed if there's ways to do so, and with cooperation with the
rest of the language."

**v3 does not yet meet this bar as written**, though it is closer than
any prior version and the gap is narrow and fixable with the same kind
of cooperative, existing-machinery moves the rest of the document already
uses — no new architecture is required to close what I found.

What v3 gets right, at a level worth stating plainly: the dogfood-driven
discipline (measure before shipping a gate that touches array/tuple/Map/
Set relations, hold zod as a hard performance gate, require a false-positive
budget, not just a true-positive count) is exactly the rigor a "realistic
across the board" claim needs, and it is applied more consistently here
than in v2. The "one level up" pattern (a fix that works for concrete
receivers but not type parameters, not tuples, not Map/Set) is
correctly generalized in most places, and the appendix's 171-row mapping
is, on my full read, complete and mostly accurate — I found no missing
rows and only one clear mismatch (C7) and one clear cross-reference error
(F.8→A.1).

**Remaining gaps, in order of severity:**

1. Two blocker-level soundness holes are reopened by v3's own new
   mechanisms (recursive freshness's false "spread copies" and
   container-vs-graph conflation; the merged-symbol trust-tier lookup)
   — both are runtime-crash-reachable, both follow directly from the
   plan's own stated text, and both are the same *category* of defect
   (an unverified "this is provably safe" claim) that the whole document
   was rewritten to eliminate from the shipped Phase 1 gates. These must
   be closed before Increment 2 (which depends on recursive freshness)
   and before Phase 2's declaration-merging items ship.
2. One missing value-flow call site (binding/parameter defaults) and one
   unenforced design invariant (Invariant 1's structural safety) are
   should-fix items with real but bounded blast radius.
3. §G.1's unmeasured, potentially very common false-positive risk
   (bare method references passed to `forEach`/`map`) is scheduled
   without the measurement gate the plan itself insists on elsewhere.
4. The out-of-scope list itself is honest and, with one minor exception
   (a free lint nudge for cross-realm `Array.isArray`), appropriately
   scoped — nothing there looks like an avoidable cop-out.

## 5. Recommendation

**Revise, not rework.** The architecture (gates in the checker,
structural-by-default, invariance for mutable state, purity/no-blowup as
standing invariants, dogfood-gated phasing) is sound and should not be
restarted. Before Increment 2 and Phase 2's declaration-merging items are
scheduled to ship:

- Rewrite §B.3's freshness definition to require every reference-typed
  value *reachable* from a widened value be independently fresh, not just
  the top-level container; re-derive the fresh-marker table in §D.5 under
  this corrected definition (spread, `.map()`/`.filter()`/`.slice()`/`.concat()`
  over object-element arrays need re-justifying, not just re-asserting).
- Specify `soundGateAppliesToSymbol`'s behavior for a symbol with
  declarations split across a trust boundary (§A.2/§D.10), and add the
  paired acceptance program.
- Add binding/parameter defaults to §A.3's enumerated value-flow sites.
- Add a structural (not just behavioral) check enforcing Invariant 1.
- Gate §G.1 behind the same measurement discipline as §B.8, given both
  ledgers' own "High" frequency rating.
- Fix the F.8→A.1 cross-reference; make C7's "decision" state its actual
  reasoning instead of asserting the absence of a counterexample search
  that was never run.

None of this changes phase order, adds new machinery, or contradicts the
plan's own stated principles — it applies those principles (measure,
verify, don't trust an unverified "this is safe" claim) to the plan's
own newest mechanisms with the same rigor §A.3 already demands of the
array-invariance fix.

## 6. Confidence and unknowns

- **High confidence:** the freshness/spread witnesses (3), the merged-symbol
  trust-tier gap (verified directly against the actual `checker.go` source,
  not inferred), the F.8→A.1 cross-reference error (directly quoted from
  both sections), the missing default-value call site (verified against
  `checker.go:6047`/`17217`), and the re-confirmed-still-open ledger
  witnesses (G1, G22, N22, M40, re-run against the shipped binary).
- **Medium confidence:** the §G.1/`forEach` blast-radius estimate — I
  reasoned from the rule text and the stdlib's current callback
  signatures, but did not build the mechanism to measure it directly
  (it is not one of the seven shipped gates); this is exactly the
  measurement the finding recommends running.
  The C.2/freshness-unification recommendation is architecturally sound
  reasoning but I did not estimate its false-positive-reduction magnitude.
- **Lower confidence / explicitly flagged as such above:** whether
  user-defined generic mutable containers (§B.6's closing sentence)
  are actually left covariant-by-default in practice, versus already
  covered by variance measurement once method bivariance is removed (G3-G5);
  I talked myself into and out of this twice and did not reach a
  conclusion I'd stake a severity rating on, so I did not include it as a
  numbered finding — flagging it here as worth the designer's own check
  rather than reporting it as settled either way.
- **Not independently re-verified:** the freshness and merged-symbol
  findings describe mechanisms not yet built (Increment 2, Phase 2 items),
  so I could not run them against the binary; the analysis follows
  directly from the plan's own stated rules and the shipped code's actual
  trust-tier lookup, but is a design-review argument, not an empirical
  reproduction. I recommend both be added as acceptance programs (§L)
  precisely so they become empirically checkable once built.
