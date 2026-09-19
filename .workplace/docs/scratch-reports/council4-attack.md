# Council v4 — Adversary report on sound-plan-v3.md (v3.2)

Angle: break the rules **as written** with concrete programs, or show a safe
program with no cooperative escape. Witness files under
`scratchpad/council4-witness/`. Binaries used: `scratchpad/tsgo-sound`
(shipped seven gates, pre-Phase-1' — called MIXED below) and
`scratchpad/perf/tsgo-b2` (instrumented, `SOUND_EXP=varord` selects R3,
`SOUND_EXP=arrid` selects R4). Source cross-checked against
`scratchpad/perf/tsc/internal/checker/{checker,relater,jsx}.go` (verified
faithful to the real checkout per `perf-design.md` §1). Runtime checked with
`node --experimental-strip-types`.

---

## 1. R3's "same generic" exclusion — the boundary is not well defined, and it is a hole, not an out-of-scope corner

**Verified.** `g3.ts` (`Both<T>{produce():T;consume(x:T):void}`, direct):
MIXED rejects, R3 (`varord`) accepts — matches the plan's own claim exactly.

**But the plan's own scoping language — "witnessed only through a type
parameter of the same generic, with no other comparison reaching the
contravariant occurrence" — is false once ordinary subclassing enters.**
Witness `store.ts`, a realistic generic mutable-cell pattern (the same
shape as a reactive store, DI-container-held repository, or any
"class Foo extends GenericBase<Concrete> {}" specialization with no
override — one of the most common ways real code narrows a generic base):

```ts
class Store<T> {
  private value: T;
  constructor(initial: T) { this.value = initial; }
  get(): T { return this.value; }
  set(next: T): void { this.value = next; }
}
class DogStore extends Store<Dog> {}      // no override at all
type AnimalStore = Store<Animal>;
function resetToDefault(store: AnimalStore): void { store.set(new Animal()); }
const dogStore: DogStore = new DogStore(new Dog());
resetToDefault(dogStore);
dogStore.get().bark();
```

- MIXED: rejects (`TS2345`, `set`'s parameter types incompatible).
- R3 (`varord`): **accepts.** Full R1-R4 together (`varord,arrid` +
  `structfallback,recheckfailures`): **still accepts.**
- Runtime (`node --experimental-strip-types store.ts`): `TypeError:
  dogStore.get(...).bark is not a function`. Verified.

`DogStore` and `AnimalStore`'s underlying `Store` are the same generic
*declaration*, so by the strict reading "same generic" this is exactly
the case R3 already disclaims — but the disclaimer's own wording implies a
narrow, synthetic corner case, and this is neither: it is the single most
common way application code specializes a generic container, with zero
generics syntax visible at the call site (`resetToDefault` takes a plain
type alias, `dogStore` is a plain class instance). I also checked whether
adding *any* override defeats the exemption (`g3sub2.ts`,
`g3sub3.ts`): an override with a matching signature is caught (forces a
distinct declaration comparison); a subclass with **no override at all**
is not. So the exclusion's real boundary is "no member on the subclass
touches the contravariant occurrence," not "the same generic" — a much
larger, much more commonly-hit surface than ledger 03 G3/G5 states, and
the appendix's "no dogfood project exercises this shape" claim (G3/G5 rows)
needs to be re-examined against ordinary subclassing, not just direct
generic aliasing.

**Severity: blocker.** This is an in-scope soundness break (R3 is being
adopted, not deferred), reachable by an idiom, not a construction.

**Cheapest cooperative fix, argued, not measured — flag this precisely.**
`perf-design.md` §4 refuted every *measurement*-based fix that tries to
compute correct variance via recursive relation comparison with a
budget/fallback (`varcap`, `varsoft`, `varsoft2`, `structfirst` — all
blow up on zod's mutually-recursive types, because the cost is in walking
the *instantiated* structure). The idea named by the task brief — mark a
type parameter Invariant whenever it occurs in **any** method parameter
position, decided by a **syntactic** scan of the generic's own declared
member list at binder time, cached once per symbol, with **no** relation
walk and no recursion into the parameter types' own structure — is a
different lever than any of those. It never enters `relater.go`'s
recursive comparison at all; it is bounded by the declaration's own arity
(a handful of members), not by the depth of `ZodType`'s recursive
instantiation graph, which is what made `varcap`/`varsoft` expensive. I
could not build or measure this (read-only, no repo edits), so it is
unmeasured, not refuted — it is a genuinely different design point from
everything `perf-design.md` tried, and should be built and run against
zod before G3/G5 are finalized as permanently out-of-scope. If it is
still too expensive, the fallback is narrower than R3's current blanket
exemption: keep R3, but explicitly widen its named boundary from "the
same generic" to "the same generic **and its subclasses that do not
locally re-declare the contravariant member**," so the appendix's claim
matches what R3 actually does.

---

## 2. R4 array/tuple identity — the core rule is solid; the real hole is dispatch, not identity semantics

**Good news, verified, reported honestly.** I tried to break "identity"
as raw type-pointer identity (the language in §4.2 of `perf-design.md`,
"reference identity," suggested this risk): two independently-declared,
structurally-identical interfaces (`r4-structid.ts`), union member order
(`r4-unionorder.ts`), a type alias vs. its expansion (`r4-alias.ts`),
`Array<string>` vs. `string[]` (`r4-arrayctor.ts`), and nested `readonly`
(`r4-readonly-nested.ts`) — **all five accept cleanly** under `arrid`.
Source check (`relater.go`, `arrid` calls `c.isTypeIdenticalTo`, the
ordinary structural-identity comparator, not a pointer/id check), so this
family of false positive does not exist. `Array<any>` is correctly
rejected (`r4-any.ts`), matching the plan's stated +27/+4 true positives.

**The real hole: a tuple assigned into a `T[]`-typed (mutable array)
parameter never goes through either invariance mechanism at all —
verified in both MIXED and full R1-R4.**

```ts
function drain(a: string[]) { while (a.length) a.pop(); }
const t: [string, string] = ["a", "b"];
drain(t);
const [first, second]: [string, string] = t;
second.toUpperCase();
```

- MIXED: accepts. R1-R4 (`varord,arrid` + `structfallback,recheckfailures`):
  **still accepts.**
- Runtime: `TypeError: Cannot read properties of undefined (reading
  'toUpperCase')`. Verified.

Mechanism: `arrid`'s own guard is `source.Target() == r.c.globalArrayType`
(`relater.go:4066`) — a tuple's `Target()` is a `TupleType`, never
`globalArrayType`, so the array-identity arm never fires for a tuple
source at all. This is **not** ledger 03 G22 (tuple-to-tuple dispatch,
`!isTupleType(source)` at the type-reference fast path, Section F.2) — G22
is about a tuple target; this is a tuple **source** flowing into a plain
`Array<T>` **target**, an entirely different comparison arm that the plan
never names and R4 does not reach. Every real-world "pass a fixed tuple
where an array is expected" call (destructuring return values, fixed-size
records passed to a generic array-processing helper) is exposed.

**Severity: blocker.** Verified runtime crash, not excluded by any named
out-of-scope item (it isn't a generic-parameter case at all, so R3's own
disclaimer doesn't cover it either).

**Cheapest fix.** Section F.2 already has the mechanism
(`getSoundInvariantArrayVariances`, "the machinery exists and is
correct... unreachable"). Extend the *same* fast-path dispatch check that
Section F.2 patches (remove `!isTupleType(source)`) to also handle
`isTupleType(source) && target is Array<T>` by degrading the tuple to its
element-union and applying the identical identity check against `T`. One
more exclusion removed at the same dispatch site F.2 already touches, not
new design.

---

## 3. Freshness per level (§B.3) — unbuilt; argued from text

The mechanism is explicitly unbuilt ("not runnable"), so this is a design
review of the stated rule, as the brief allows.

**A fresh literal whose property is a call result is not fresh by the
rule as written, even when it demonstrably is at runtime.** B.3's own
whitelist for "fresh at the widening site" is: object/array literals,
spread, and `.map()/.filter()/.slice()`-*shaped* calls; anything else
needs a *verified* `fresh`-return marker. An ordinary, unmarked helper
that happens to always return a freshly-constructed value —

```ts
function makeDogBox(): { pet: Dog } { return { pet: new Dog() }; }
interface Wrapper { box: { pet: Dog } }
interface WideWrapper { box: { pet: Animal } }
const w: Wrapper = { box: makeDogBox() };
const ww: WideWrapper = w;   // per B.3's own recursive test, box is not "itself independently fresh"
```

— is **rejected** under B.3's literal rule (`box`'s value is an opaque
call result, not a whitelisted shape, not a verified `fresh` return), even
though `makeDogBox()` genuinely returns a unique object every call with no
other alias anywhere. **Should-fix: false positive by design.** This is
exactly the shape of helper functions that make freshness useful in the
first place, and the rule as stated cannot see through one indirection.

**The reused-from-C.2 escape analysis is not specified for the
"argument, then read back once" idiom the plan itself uses as its running
example.** B.3 explicitly borrows C.2's machinery ("the same category of
whole-declaration analysis Section C.2 already builds"). C.2's own
invalidating-event list treats "a call... where `o`... is an argument" as
presumptively unsafe by default. The task brief's cited shape —
`hono/src/utils/html.ts:81`, `const buf = [str]; escapeToBuffer(r, buf);
str = buf[0]` — is precisely "construct fresh, pass as an argument,
mutate through the reference inside the callee, read back once, never
touch again": safe in fact, but the *text* never states whether passing a
value as an argument (as opposed to storing it or capturing it in a
closure) defeats freshness or not. If B.3 imports C.2's predicate
unmodified, this idiom — which is not rare, it is the standard JS
"out-parameter" pattern for accumulator-style helpers — is rejected.
**Should-fix: vague rule**, not yet a proven break, but the plan cites
this exact hono line as the shape its rule must get right and never says
how.

**Ternary/conditional expressions are absent from B.3 entirely.** Neither
accept nor reject language mentions `cond ? freshLiteral : sharedValue`.
A naive "does the literal-shape whitelist match the top AST node"
reading would treat this as *not* fresh (safe but over-rejects the
common default-value idiom); a naive "distribute freshness across
branches independently" reading would treat it as fresh whenever *either*
arm looks literal, which is unsound whenever the *other* arm is a bound
alias. **Should-fix: vague rule** — the text needs to say which, because
both readings are plausible from what's written and only one is safe.

`as const` and `satisfies` were not separately probed in depth given
time; both look low-risk from the text (`satisfies` doesn't introduce a
new binding, `as const` only narrows literal widening, neither touches
alias count), flagged as unknowns rather than verified.

---

## 4. The sixth relation's value-flow census — decorators are a real missing site, verified from source

I grepped `checker.go` for every call site of the relation-hardcoding
helper `checkTypeAssignableTo` (no `Ex`, no threaded `relation` parameter
— it always uses `c.assignableRelation`, `relater.go:348`). Of ~20 call
sites, most are already correctly excluded by the plan (heritage checks,
`in`/`out` variance-annotation checks, generic constraint defaults —
all classification, matching Sections B.4/C.1/F.4). **One is a genuine,
unlisted value-flow write: `checkDecorator`, `checker.go:6273`.**

```go
c.checkTypeAssignableTo(returnType, expectedReturnType, node.Expression(), headMessage)
```

A class/method/property decorator's return value *replaces* the
original declaration's value at runtime — the same category of write
Section B.1's whole table is about (a class decorator returning a
subclass with a widened mutable field is exactly the `Store<T>`/array
shape from findings 1-2, reached through decorator machinery instead of
a direct assignment). B.2's census table never names `checker.go:6273`
or any decorator-related line. I confirmed empirically that **today**,
because the shipped array gate is keyed on a global `c.sound` flag
inside `getVariances` rather than on which relation object the caller
passed (exactly the bug §A.3 Invariant 1 exists to fix), a
decorator-return array-widening witness happens to get rejected anyway,
by accident (`decorator.ts`, `TS1270`). **Once Section B.2/A.3's own fix
lands — making invariance a property of which relation the caller
explicitly threads, not a global flag — this accidental protection goes
away, and `checkDecorator` will silently fall back to the plain,
non-invariant relation, because nothing routes it through
`soundValueFlowRelation`.** This is a real regression the plan's own fix
would introduce unless the census is extended.

Secondary candidates from the same grep, lower confidence: the `using`/
`await using` disposable-resource check (`checker.go:6087/6094`) and the
manual iterator `next(arg)` sent-type check (`6313`, `30241`) use the
same hardcoded relation; I did not construct full witnesses for these
given time, flagged as unknowns worth the same grep-driven audit.
JSX children turned out **not** to be a separate hole on inspection —
`jsx.go`'s children-elaboration code lives inside the same
attribute-elaboration function and threads the same `relation`
parameter attributes get, so B.2's single JSX citation likely covers
both; reported here so the council doesn't waste time re-checking it.
Tagged templates and `super(...)` args resolve through ordinary
call/argument checking (`isSignatureApplicable`), which the census
explicitly covers as a category ("no new plumbing"); not separate holes.

**Severity: should-fix, blocker-adjacent** (it is a real gap in the
census, but its damage is contingent on the census-based fix landing
first — it's a regression the plan's own remedy introduces, not a
present-day crash).

**Cheapest fix.** Add `checker.go:6273` to B.2's table (`checkDecorator`,
category: "return/replacement, decorator"), the same one-line-at-an-
existing-seam pattern already used everywhere else in that table. Grep
`c.checkTypeAssignableTo(` and `c.checkTypeAssignableToEx(` (both hardcode
`assignableRelation`) as a standing CI check — the same "no
checker-instance-scoped state" CI check Section A.3/K.6 already proposes
for a different purpose extends naturally to "no hardcoded relation at a
site that writes a value," catching exactly this class of miss.

---

## 5. Narrowing invalidation (§C.2) — the "captured variable" clause is syntactically scoped, and misses indirect closures

C.2's invalidating-event list is broad by design ("a call... where `o`...
is... a captured variable" already covers `.then(cb)`, `.forEach(cb)`,
`addEventListener(handler)` — any call whose own syntactic argument or
receiver is a closure capturing `o`). That breadth is real and closes
most of the task brief's list (Promise.then, forEach, event handlers) by
construction, as literally written.

**But a closure created earlier and driven through an intermediary object
is not "an argument" of the call that actually triggers it, and the rule
as stated has no clause that reaches this.**

```ts
function mutate(o) { o.x = undefined; }
function f(o) {
  if (o.x !== undefined) {
    function* gen() { mutate(o); yield; }
    const it = gen();
    it.next();          // no argument here mentions o; the capture happened at gen's definition
    o.x.toUpperCase();
  }
}
f({ x: "hi" });
```

- MIXED (today's narrowing rule): accepts.
- Runtime: `TypeError: Cannot read properties of undefined (reading
  'toUpperCase')`. Verified — the underlying hazard is real, independent
  of `--sound`.

`it.next()` has zero arguments and its receiver is `it`, not `o`; the
capture of `o` happened three statements earlier, at `gen`'s definition,
and is carried inside the generator object's internal closure, invisible
to a syntactic scan of *this* call's argument list. C.2's own wording
("a call... where `o`... is... a captured variable") most naturally
reads as a property of *this call's* syntactic operands, not a
whole-program trace of "does invoking this object eventually reach a
closure over `o`." **Should-fix: vague rule, blocker-adjacent once C.2
ships** — verified today's TypeScript narrowing doesn't catch this
either, so it's a pre-existing hazard, but the plan's fix, if implemented
as literally scoped, would not close it.

Also flagged, lower confidence, argued from text only: the sibling-read
exemption's own escape clause — "unless that property is provably a
plain data property (no accessor declared anywhere in `o`'s possible
declared types, **and `o`'s type cannot be Proxy-wrapped**)" — already
handles Proxy by making the exemption nearly unusable for any
non-fresh object type (since "cannot be Proxy-wrapped" is essentially
never provable for a reference type crossing any boundary). That's
maximally safe, not a hole, but it means the plan's own claim that this
is a *useful* exemption ("in practice, provable only for a fresh,
unaliased literal") is close to vacuous outside that one case — a
should-fix on precision/expectations, not soundness. `Object.defineProperty`
turning a *declared plain field* into a runtime accessor is the same
root cause B.9 already names for write-invariance; C.2's exemption text
doesn't cross-reference it, so an implementer reading only C.2 could
miss that the same lie defeats the sibling-read exemption too. `finally`
and generator `next(arg)`/`Symbol.iterator` were not independently
probed beyond the generator witness above given time.

---

## 6. Trust tiers and lib overlay — three unaddressed classification gaps

Argued from text; the five-tier system, `checked` marker, and manifest
are all unbuilt design, not present in either binary.

**a. The `checked` marker has no version/ruleset field.** A `.d.ts`
marked `checked` says only "compiled under some version of `--sound`."
This document's own history (mixed rule → R3's G3/G5 relaxation, R4's
identity change) shows the ruleset itself moves. A library `checked` by
an older, buggier compiler (e.g. one that still has Invariant 1's
`c.currentNode`-keyed gate, or predates the F.2 tuple-dispatch fix) can
emit a shape a corrected compiler would never have produced, and a
consumer on a newer compiler has no way to detect the skew — the marker
is a boolean, not a capability/version stamp. A.2 states one honest
limit (source vs. shipped-JS provenance) but not this one. **Should-fix:
vague rule** — needs a version or ruleset hash in the marker, or an
explicit statement that skew is out of scope, stated as plainly as the
existing limit is.

**b. JSON modules are absent from the five-tier taxonomy entirely.** A
`resolveJsonModule` import derives an exact literal type directly from
the artifact itself — arguably more trustworthy than any `.d.ts` tier,
since there is no separate "does the shipped JS match" gap at all (the
JSON *is* the artifact). A.2/D.9 never mention it. Depending on how an
implementer maps "not a `.d.ts`, not sound-compiled TS source" onto the
five tiers, JSON-derived object/array types could be wrongly subjected to
mutable-array/property invariance (spurious rejections on inert config
data) or wrongly trusted as `declared` (harmless here, but undefined by
the spec either way). **Should-fix: vague rule**, real-world-common
(nearly every project has a JSON import somewhere), currently unscoped.

**c. `paths` remapping straight to a monorepo package's `.ts` source
(bypassing its own `.d.ts`/`exports` entirely) doesn't fit the tier
taxonomy, and the plan's own D.9 only covers the adjacent case (`paths`
to a `.d.ts` shim with no implementation, M51).** This is a very common
real pattern (editors resolve `paths` to source for speed; a `references`/
`composite` build resolves the same import through the package's
declared output). Whether sound gates apply depends on whether the
*current* compilation happens to include those source files directly
(then it's just ordinary same-project sound-checking, fine) or whether
project references make it a genuine cross-project boundary (then it's
the M51 case D.9 already names) — and nothing in A.2/A.3/D.9 says which
determination is authoritative when the two build modes (editor vs.
composite build) disagree, which they routinely do in practice.
**Should-fix: vague rule**, high real-world relevance for exactly the
kind of large monorepo this plan is aimed at.

---

## 7. Escape hatches — D.7's grammar check is syntactic, not semantic

D.6/D.7 are not implemented in the shipped binary (no `SOUND_OFF` switch
names them), so all three of my direct probes (`guard-wrong.ts`,
`unsafecast-generic.ts`, `asserts-throw.ts`) compile clean today for the
uninteresting reason that nothing enforces the rule yet. The finding is
in the rule text itself, which the brief invites when unbuilt.

**D.7 says a guard body is accepted unverified when it is "a
checker-verifiable conjunction (`typeof`, `instanceof`, `in`..., nested
to any depth)" — a description of the body's *syntactic shape*, with no
stated requirement that the conjunction's atoms actually be *about* the
parameter being narrowed, or actually entail the claimed target type.**

```ts
function isNumberArrayLike(x: { length: unknown }): x is unknown[] {
  return typeof x.length === "number";
}
```

The body is a bare `typeof` check — matches the grammar exactly — but it
tests `x.length`, not `x`, and `typeof x.length === "number"` does not
entail `x is unknown[]` (any object with a numeric `length` satisfies it:
`{length: 3}` is not an array). A verifier that only pattern-matches the
*shape* of the conjunction (recognizes `typeof`/`instanceof`/`in`/
discriminant-equality nested arbitrarily) and never checks that the
conjunction, taken as a proposition over `x`, actually excludes every
member of the guard's declared parameter type except `T`, accepts this.
The identical gap applies to `asserts x is T`'s "provably throws on the
complement" clause: a helper that throws on some unrelated condition
(`asserts-throw.ts`: throws when `x` **is** a `number`, which is not the
complement of `string`) matches "provably throws" as a syntactic
shape-check but proves nothing about the asserted type specifically.
**Severity: should-fix, blocker-adjacent once D.7 ships** — this is
exactly the case the task brief names, and the rule text as written does
not obviously rule it out; it needs an explicit semantic side-condition
(the conjunction, read as a predicate over the guard's own parameter,
must be checkable as excluding the target type's complement), not just a
grammar whitelist.

**`@sound-unsafe` provenance is a per-file count, not a per-use-site
trace.** D.6: "counted per file in the build report." A value produced by
`unsafeCast` inside an `@sound-unsafe`-marked adapter file, then exported
and consumed by many ordinary sound files, shows up in the manifest only
as "this one adapter file has N unsafe casts" — nothing in D.6 describes
surfacing that provenance at any of the *consuming* files, so a reviewer
auditing a random sound-compiled file has no way to see, from that file
alone, that a value it treats as fully sound actually originated from an
unverified cast three imports away. **Should-fix**, moderate severity —
not a soundness hole in the type itself, but it undermines the stated
purpose of the mechanism (auditability via grep) at exactly the point a
reviewer would need it.

---

## 8. Classes — G.2's own exemption contradicts its own witness

**G.1 (detached `this`).** The rule's precise wording — "the containing
class/object type, **if** the method has no explicit `this` parameter
**and its body reads `this`**" — already answers the task's literal
question: a method that never reads `this` is *not* forced into the
class type, so `array.map(obj.method)` for a genuinely `this`-free method
should be accepted as written, which is a point in the plan's favor, not
a hole; reporting this honestly rather than manufacturing a break. The
real ambiguity is *how* "its body reads `this`" is decided: a naive
syntactic scan for the token `this` anywhere in the method, without
correctly stopping at a nested non-arrow function's own `this` boundary,
would produce a false positive:

```ts
class Counter {
  count = 0;
  increment() {
    function unrelatedHelper() { return this; }  // this refers to unrelatedHelper's OWN this
    return unrelatedHelper();
  }
}
```

`increment` never reads *its own* `this`, but a naive token scan finds
`this` nested inside and would wrongly reject `new Counter().increment`
as a bare callback. **Should-fix: vague rule** — TypeScript's checker
already has correct `this`-scoping logic elsewhere (contextual `this`
typing), so this is fixable, but G.1's text doesn't say the check must
respect function-boundary scoping. Separately: G.1 is rated the
highest real-code-frequency new rule in the document, yet unlike B.7
(which mandates a specific, better diagnostic for array invariance),
G.1 states no diagnostic-wording requirement at all — no instruction
that the rejection message should mention `this: void` as the escape.
**Nit**, but a real, specific, easily-fixed gap in an otherwise
message-quality-conscious document.

**G.2 (base constructor calling an overridden method) — internal
contradiction, verified by re-reading the rule against its own witness.**
The rule: "flag the call site... if... the override reads a subclass
field **that is not itself a compile-time constant**." The witness the
same section uses to justify the rule:

```ts
class Derived extends Base {
  label = "ready";                                    // a string literal — a compile-time constant
  init() { console.log(this.label.toUpperCase()); }   // this.label is undefined here
}
```

`"ready"` is unambiguously a compile-time-constant field initializer —
and the rule's own exemption clause, read literally, says fields
initialized with a compile-time constant are *not* flagged. JS semantics
guarantee the field is `undefined` during the base constructor's call
regardless of whether its initializer is a literal or a computed
expression (field initializers always run after `super()` returns, no
matter what they evaluate to), so there is no safety basis for the
exemption at all — and if implemented as literally written, G.2 would
**exempt its own headline must-reject witness** (program 50, Section L),
along with the single most common real-world field-initializer shape
(a literal default value), while only catching the rarer
computed-initializer case. **Severity: blocker** — not a hypothetical
program but a demonstrable self-contradiction in the spec text, worth
flagging before anyone implements this literally.

**Cheapest fix.** Delete "that is not itself a compile-time constant"
from the rule. Nothing in the surrounding text supplies a coherent
reading that both keeps that clause and accepts the witness; the
qualifier appears to be a drafting error, not a deliberate carve-out
(no rationale is given for why a literal-initialized field would be
safer than a computed one — because it isn't). Re-verify program 50
still triggers a `MUST-REJECT` once this is corrected.

Abstract methods: the rule's phrase "a method any subclass... overrides"
should subsume abstract base methods (every concrete subclass overrides
them by definition), and I found no separate gap there worth a dedicated
witness given time — flagged as checked-but-not-exhaustively-probed.

---

## 9. Exceptions (§H) — unbuilt; findings are precision gaps, not soundness breaks, plus one sharpened risk

All of Section H is Phase 3, no machinery exists anywhere I could run.
Argued from text only.

**Rethrow of a narrowed error and `finally`-block masking both
under-approximate precision, never soundness, and should be reported at
that (lower) severity rather than inflated.** If a rethrow after
`instanceof`-narrowing, or a `throw` inside a `finally` that JS semantics
say *replaces* the original exception, is not specially modeled, the
inferred `throws` type is wider than necessary — annoying for
exhaustiveness, but a superset of the true throws set is exactly what a
sound absorbing-default design (rule 4) is supposed to tolerate. **Nit**,
not should-fix — over-approximation here is the system working as
intended, not a hole.

**The `unknown`-absorbing default (rule 4) plus undelivered `Array`/
`Promise` throws-polymorphism annotations is a real problem, but the plan
already names it (§H.1) — I am sharpening it, not discovering it.**
Concretely: `Promise<T, E=unknown>` defaults `E` for every third-party
`.d.ts` in the ecosystem that has not been individually re-annotated,
which today is effectively all of them, so on realistic dependency
graphs, the very first `await` on any external library call collapses
the caller's inferred `throws` type to `unknown`, transitively, for
every caller up the chain — meaning throws-inference is close to
inert on real code until a large, currently-unscoped annotation effort
(`Array`, `Promise`, and every hot higher-order signature) lands.
Correctly attributed: this is the plan's own "riskiest item," restated
with the concrete mechanism by which it bites on day one, not a new
independent finding.

Typed-catch exhaustiveness is explicitly advisory-only (rule 5); since it
gates nothing, there is no soundness claim to attack there.

---

## Verdict

**v3.2 is not sound as written, for its own stated scope.** Two verified,
in-scope, runtime-crashing soundness breaks survive the plan's own
Phase 1'/R1-R4 design as measured and described:

1. R3's method-contravariance exemption reaches far past "the same
   generic" into ordinary no-override subclassing of a generic
   container/store/repository — one of the commonest OOP idioms in real
   TypeScript, not a synthetic corner (Finding 1, `store.ts`).
2. Array/tuple invariance (R4, and the pre-R4 mixed rule alike) never
   fires when a tuple flows into a plain mutable-array-typed parameter,
   because the fast-path dispatch is keyed on `globalArrayType` and a
   tuple is never that `Target()` (Finding 2, `r4-tuple-crash.ts`).

Additionally, one rule as drafted contradicts its own justifying witness
outright (G.2's compile-time-constant exemption, Finding 8) — a defect
in the specification itself, not merely an unmeasured cost or an
honestly-scoped exclusion.

The remaining findings (decorator return values missing from the B.2
census; the narrowing-invalidation "captured variable" clause missing
indirect closures driven through iterators; D.7's syntactic-vs-semantic
guard verification gap; three unaddressed trust-tier classification
cases; freshness's unspecified interaction with opaque helper calls and
ternaries) are real, precisely locatable gaps in mechanisms that are
mostly unbuilt, and in every case the fix is cheap and stated: extend a
census table, delete a clause, add a scoping rule, add a version field.
None of them require new architecture. Two findings are explicitly
positive results for the plan (R4's core identity semantics hold up
against every structural-identity attack I tried; G.1's stated rule, if
implemented as literally as written, already handles the plain
`array.map(obj.method)` case correctly) and are reported as such rather
than manufactured into problems.

**Ranked change list (cheapest, highest-leverage first):**

1. Delete G.2's "not itself a compile-time constant" clause — one-line
   spec fix, restores the rule's own headline witness.
2. Extend R4's/F.2's tuple dispatch fix to cover tuple-source-into-array-
   target, not only tuple-into-tuple — same dispatch site F.2 already
   patches.
3. Add `checker.go:6273` (`checkDecorator`) to the B.2 census, and add
   "no hardcoded `assignableRelation`/`checkTypeAssignableTo` at a
   value-writing site" to the same static CI check A.3/K.6 already
   proposes for checker-instance-scoped state — turns one miss into a
   standing guard against the rest.
4. Re-scope R3's exclusion boundary in the appendix (G3/G5 rows) from
   "the same generic" to what it actually is (same generic, or any
   subclass that doesn't re-declare the contravariant member), and
   build/measure the syntactic declaration-level invariance pre-check
   named in Finding 1 before ruling it out on cost grounds it was never
   tested against.
5. Add a semantic side-condition to D.7's guard/asserts verification
   (the conjunction must be checkable as a predicate over the guard's own
   parameter, not merely shape-matched).
6. Add a version/ruleset field to the `checked` marker; give JSON modules
   an explicit tier; state which of editor-`paths` vs. composite-build
   resolution is authoritative for trust-boundary determination in a
   monorepo.
7. Specify B.3's interaction with opaque (unmarked) function calls and
   with conditional expressions; specify whether "passed as an argument"
   alone defeats freshness.
8. Specify C.2's "captured variable" clause as reaching indirect closures
   driven through an intermediary object (iterators, promises created
   and resolved separately from where they're awaited), not only closures
   syntactically present in the invalidating call's own arguments.
9. State a message-quality requirement for G.1 matching B.7's (name the
   `this: void` escape in the diagnostic).

**Confidence and unknowns.** Findings 1, 2, 5 (runtime crash) are
directly verified against real binaries and Node's own runtime — high
confidence. Finding 4 (decorator) is verified from source line-by-line
but its future-tense claim (regression once item 8 ships) is necessarily
argued, not run, since item 8 doesn't exist yet — high confidence in the
mechanism, unverifiable until built. Findings 3, 6, 7, 9, and most of 8
are text-argued against unbuilt mechanisms, exactly as the brief
anticipates for anything past Phase 1' — moderate-to-high confidence in
the textual reading, but genuinely unknown until an implementer commits
to one resolution of each ambiguity; I flagged each as "should-fix:
vague rule" rather than "blocker" where the outcome depends on an
implementation choice not yet made. I did not exhaustively probe every
sub-item the brief listed (tagged templates beyond a structural read,
`Reflect.set`/`structuredClone`/`WeakMap` side tables beyond noting they
share Object.defineProperty's root cause, generator `next(arg)` beyond
one witness, `as const`/`satisfies` freshness beyond a text read) —
named explicitly here rather than silently skipped, and each is a
plausible place for a fourth council pass to look next.
