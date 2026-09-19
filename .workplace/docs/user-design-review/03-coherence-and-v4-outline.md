# Coherence review: the user's design against plan v3.10, and a v4 outline

Scope: map the user's 15-rule design (`user-design-gist.md`) onto plan
v3.10 (`sound-plan-v3.md`) both ways. Find what each side lacks. Propose
the outline for a v4 plan. The user's document is the spine. Plan v3.10's
measured mechanisms fill in under it.

Read for this review: the user's gist in full; v3.10 sections 0, A-M and
the appendix; all ten council decision memos (v2 through v10); the setup
and recommendation sections of all seven spike reports (`perf-zod.md`,
`perf-design.md`, `perf-variance.md`, `perf-arrid.md`, `spike-sixth.md`,
`spike-reach.md`, `spike-fresh.md`).

"Built and measured" below means: run in a scratch compiler against real
code, with numbers in this review's source documents. "Designed only"
means the rule is written down, with worked examples, but no scratch
build tested it. This distinction matters. Section 0 of v3.10 shows that
a "designed, not built" number in this project is not reliable — zod's
constraint-check count moved from a hand-classified 21 to a measured 44
once it was actually built.

---

## 1. Mapping A: the user's 15 rules onto v3.10

Each row: the user's rule, the v3.10 section(s) that implement it, its
build status, and any conflict.

| # | User's rule (short) | v3.10 section(s) | Status | Conflict or note |
|---|---|---|---|---|
| S1 | Unchecked ops need a named, checked boundary. `.d.ts` targets must not weaken the rules. | D.1 (any→unknown), D.2 text (as-restriction, catch carve-out), D.3, D.4, D.6 (`unsafeCast`), D.7. Trust architecture: A.2, B.2. | D.1/D.3/D.4 bans: built, shipped in Phase 1. `as`-restriction: designed, Phase 2. `unsafeCast` provenance fix: designed this round. | **Direct conflict.** The user says a `.d.ts` target must not weaken the rules. v3.10's whole trust-tier architecture (A.2, B.2) exists specifically to exempt `.d.ts`-declared targets from sound gates. This is the single largest structural disagreement in the whole comparison. |
| S2 | Type predicates: both-sided claim checked; one-sided predicates undecided; checks on mutable properties must survive S6 mutation. | D.7 (type-guard body verification, tightened this round to check narrowed-type assignability, not just grammar shape). | Designed only. Not dogfooded; no spike touched type guards. | No conflict. But v3.10 has no one-sided-predicate mechanism at all, and no predicate-subtyping check (see S4, and gap 4 below). |
| S3 | Writable types are invariant, through inheritance too. A derived type cannot remove a base type's write permission and still stand in for it. | B.1, B.2, B.2.1 (synvar), B.2.2 (R4), B.4 (Kotlin val-override), B.5, B.6. | **The best-built part of the whole plan.** Array/method/tuple invariance shipped in Phase 1, corrected and re-measured this round (R1/R2/R4/synvar all built and measured). Property invariance (Increment 2) built and measured via the freshness carrier. | **Conflict, needs a decision.** B.4 lets a subtype narrow a mutable property to `readonly` (the Kotlin rule). The user's sentence, read literally, forbids exactly this: removing write permission in a derived type while it still stands in for the base. v3.10 never states whether the later upcast-then-write (`let b: Base = derivedInstance; b.field = x`) is independently blocked once the source field is read-only. It likely is, through ordinary write-type invariance, but no section says so and no acceptance program tests it. |
| S4 | Methods checked like functions (contravariant params, covariant return). Predicate widening rejected. Mutation guarantees preserved by function subtyping. Methods-readonly undecided. | B.1 (method row), B.2.1 (synvar), G.1 (detached `this`). | Built and measured (synvar, method contravariance both shipped and re-verified this round). G.1 designed, gated behind a measurement pass. | **Two gaps, no conflict.** (1) The predicate-widening example (`isOne` into `isNumber`) has no mechanism anywhere in v3.10 — no predicate-subtyping check exists. (2) "A function that changes shared state cannot replace one promised not to change it" needs a purity/effect concept in the type system; v3.10 has none (it sidesteps this by being conservative in C.2 instead — see S6). Also: v3.10's appendix (C7) actually **decides** methods-readonly ("contravariance alone is sufficient"), where the user leaves it open — worth flagging to the user rather than silently overriding. |
| S5 | Readonly stops writes through *that* reference only, not through others. Deep readonly doesn't prove immutability either. | E.7 (viewpoint adaptation), B.9, A.1's own out-of-scope list. | Designed only (Phase 2 item, 150-250 line estimate, no spike). | No conflict. v3.10's A.1 uses almost the user's own words for this rule — one of the strongest points of agreement in the whole comparison. |
| S6 | Narrowings die after possible mutation: calls, closures, globals, callbacks, `await`, getters, proxy traps. Effects should gate this, not a bare `pure` tag. | C.2 (stability-based invalidation, not reachability). | Designed only, but extensively witness-tested with runtime-verified crashes. Not dogfooded; not in any spike. | No conflict, deep match. But v3.10 sidesteps the "effect" concept entirely — it invalidates *any* mutable-property narrowing on *any* call, with no effect inference at all. That is stricter than what the user's "verified effect information can keep valid narrowings" leaves room for. Not wrong, just narrower than the user's ceiling. |
| S7 | Optional/rest parameters can't be hidden by a shorter function type. | *(none found)* | Absent. | **Real gap in v3.10**, not a conflict — see gap 1 below. |
| S8 | Missing array elements (holes) must be visible through iteration, destructuring, spread, generics — not just indexing. | F.7 (`noUncheckedIndexedAccess`), C.5 + D.5 (`new Array(n)` retyped `(T\|undefined)[]`, fresh at construction). | `new Array(n)` fix: built and measured this round (dogfood round 2, FP-2). `noUncheckedIndexedAccess`: shipped, unchanged from v2. | No conflict. The `new Array(n)` fix is an exact, built match for the user's own example. Destructuring/spread/generic-helper coverage for a sparse array is implied by ordinary lib typing but never separately tested as an acceptance program. |
| S9 | A structural type may hide extra properties. Spread can expose them. Need exact types or real extra-property tracking, not just excess-property warnings. | E.4 (excess-property checks), E.1/E.2 (`Spread<L,R>`). | Shipped (Phase 1 item 7) and designed (E.4, Phase 2). | **Real gap in v3.10** — see gap 2 below. The user's own spread example is *not* caught by `Spread<L,R>`, because that algorithm works from each side's declared key set, not its actual runtime keys. |
| S10 | Spread is a shallow, left-to-right overwrite, not an intersection. Optional properties need both possibilities. `Object.assign` writes to its target. | E (whole section): E.1, E.2, E.3, E.8. | E.1/E.2 shipped (Phase 1 item 7); E.3 designed, Phase 2. | No conflict, near-exact match, including the `withDefaults`/`withUndefined` distinction and the "Object.assign writes to its target, so S3 must protect existing references" sentence, which E.3 states almost verbatim. |
| S11 | Every overload's return promise must be checked, not just the combined union. | F.8 (three separate holes). | Designed, with a stated permanent limit (Microsoft's own closed issue #47939). | **Direct conflict**, and the cleanest one in this review. The user's own worked example (`convert`) is the exact counter-example to v3.10's own "cheap partial mitigation" (checking the implementation's unified return type against the union of overload returns). v3.10 states outright that full per-branch checking is "judged too expensive to build" and ships the weaker check anyway. The user's rule rejects that compromise by name. |
| S12 | Recursive comparisons must be order-independent. On resource limits, report failure, never guess or default to `any`/`never`. | A.3 (Invariants 1 and 2), B.2.1 (synvar's least-fixed-point, file-order permutation test), the harness's capacity-diagnostic and crash-detection rules. | **Heavily built and measured** — this is the most measurement-dense part of v3.10. | No real conflict. One nuance worth stating explicitly in v4: TypeScript's relater terminates recursive comparisons with an optimistic "assume related" cycle guard (`maybeKeysSet`), which is pre-existing, load-bearing infrastructure every recursive type system needs, not new guessing. v3.10 relies on it throughout without ever reconciling it against S12's principle in words. Worth one sentence in v4, not a redesign. |
| S13 | Discriminated-union writes must keep tag and payload matched. | The union-write gate (cited throughout B.2, B.7; shipped Phase 1 item). | **Shipped**, one of the original seven gates, with confirmed true positives in dogfood. | No conflict. Both documents stop at the same limit: neither claims to prevent an observable invalid intermediate state between two separate field writes, and both say so. |
| S14 | Generic reads/writes must use the caller's actual `T[K]`, not the constraint. Index-signature writes must not weaken a more specific property. | B.5 (all four write vectors), F.1. | Designed and partially measured (Increment 2's generic-receiver checks were exercised in the spikes). | **Real gap in v3.14's second half** — see gap 3 below. The `T[K]` half is well covered; the index-signature-weakening half (the `answers[key] = "no"` example) has no mechanism anywhere in v3.10. |
| S15 | Distinguish a copy from a shared array. A `copy(): T[]` method must promise freshness. | B.3 (the whole freshness section, alias-count test, per-level). | **The second-most measured mechanism in v3.10** (spike-fresh, the freshness carrier). | No conflict, deep match. v3.10's own "fresh" return-marker mechanism (Section M question 1) directly answers the user's "that choice is open" sentence, and recommends the same lib-first, no-public-syntax-yet answer. |

### The "how the compiler should apply this" and "what would verify it" statements

| User statement | v3.10 section(s) | Note |
|---|---|---|
| One `sound` option in the existing Go checker; keep structural typing, local inference | Whole architecture; A.3.1 | Exact match. |
| Force strict, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`; report conflicting settings | D.8 | **Gap in the user's text** — see gap 5 below. v3.10 found blind forcing of `exactOptionalPropertyTypes` produces 61% of all diagnostics as noise; the fix is trust-boundary scoping, which the user's sentence does not mention. |
| `.d.ts` must not weaken the rules | A.2, B.2 | Same conflict as S1, restated at the architecture level. |
| Keep mode-dependent facts out of shared binder results; cache keys must include the mode and its dependencies | A.3 Invariant 1; the fresh-`tsBuildInfoFile` harness rule | v3.10 gives this a concrete, built mechanism (the buildinfo-hazard fix) for what the user states as a principle. |
| Errors should name the invalid operation and the type promise it breaks | B.7 (dedicated invariance messages); K.1's "one page per diagnostic code" | Match; v3.10 is further along (built message text, not just a principle). |
| Five build steps, with step 2 bundling unchecked-ops + writable variance + methods + readonly together | — | **Sequencing conflict.** v3.10's Phase 1'/Increment 2/Phase 2/3/4 breakdown ships variance and method checks in Phase 1', but defers the `as`-restriction (unchecked ops, S1) and readonly-in-assignments (S5) to Phase 2, specifically because inference improvements must land first (K.3 item 4) or the `as`-restriction converts a fixable gap into permanent debt. The user's coarser four-item bundle and v3.10's finer, evidence-driven phase order do not match. v4 needs to state this explicitly rather than silently pick one. |
| Paired sound-on/off tests; runtime-verified rejects; resource limits produce errors | K.6, L, the crash-detection and capacity-diagnostic rules | Very strong match, in places nearly literal (the `// @sound: true,false` mechanism is exactly the "paired sound-on/sound-off compiler tests" the user names). |
| Measure time, memory, diagnostics on real projects before setting budgets | All of Section J; eleven dogfooded projects, one 45-package monorepo | v3.10 executes this instruction to an extreme degree — the strongest single point of alignment in the whole comparison. |
| Repeat tests with reordered files, warm caches, watch mode, incremental builds | L's file-order permutation test; the buildinfo-hazard fix; K.1 item 12 (`tsc -b` per-package reporting) | Reordering, warm-cache, and incremental-build cases are all built and tested. **Watch mode specifically is never tested anywhere in v3.10** — a small, real gap in verification coverage. |

---

## 2. Mapping B: v3.10 mechanisms not named in the user's design

For each, where it attaches under the user's spine.

| Mechanism | v3.10 section | Disposition |
|---|---|---|
| Trust tiers (`declared`/`wrapped`/`attested`/`checked`/`inferred`/`unsafe`) and the `checked` marker | A.2 | **Conflicts, needs a decision.** This is the mechanism that produces the S1 conflict above. It cannot simply be dropped — without it, no real dependency ever passes — but it needs to be reconciled with the user's "`.d.ts` must not weaken the rules" sentence, in words, in v4. |
| Syntactic declaration-site variance (synvar) and its performance story | B.2.1, A.3 | Keep as mechanism under S3/S4. This is *why* S3/S4 are affordable at all; without it method contravariance alone costs 400+ seconds on a real library. |
| The value-flow relation, selected per call site, with the argument second pass | B.2 | Keep as mechanism under S1/S3 — this is the actual machinery behind "the compiler must resolve the actual declaration" that S1 demands. |
| Crash-safe array/tuple identity (R4) | B.2.2 | Keep as mechanism under S3. |
| The freshness carrier and per-level freshness | B.3 | Keep as mechanism under S15 — already the user's own spine point; this is its built form. |
| `inferred` trust tier for JavaScript/JSDoc files | A.2, D.8 | Keep as mechanism under S1's trust architecture, with the S1 conflict noted above carried into it. |
| Monorepo composition facts (`references` always resolves to a sibling's built `.d.ts`, never source) | D.9 | Keep as evidence under "how the compiler applies this" — a real ecosystem fact the user's document does not anticipate. |
| The `checked` marker's version/ruleset hash | A.2, K.1 item 10 | Keep as mechanism under S1. |
| Harness rules: fresh buildinfo, stderr crash detection, per-package reporting | A.3, J.9, K.6 | Keep as mechanism under "what would verify it" — direct, built evidence for the user's "resource limits must produce errors" sentence. |
| Performance invariants (2x wall/RSS, no new capacity diagnostics) and the named exception (`zod-openapi`) | A.3, J.9 | Keep as evidence under "what would verify it." The named, permanent exception is honest and should be carried forward as-is; nothing in the user's text objects to naming a permanent cost. |
| The eleven-project dogfood numbers | J.1-J.10 | Keep as evidence under "measure... on fixed real projects." |
| `exactOptionalPropertyTypes` origin-following scoping | F.6 | Keep as mechanism under "force strict... report conflicting settings" — this *replaces* the naive reading of that sentence (see gap 5). |
| `UnsafeVariance<T>` | D.12, B.2.1 | Keep as mechanism under S1/S3 — it is already treated with the same discipline as `unsafeCast` (counted, listed in the trust report). No real conflict; needs the user's blessing as an S1-family escape, not a separate category. |
| `flags enum` | I.2 | Keep as mechanism, but attach it under the user's own "enums... also need coverage" sentence (S12's closing paragraph), not under any of S1-S15. Enums are entirely absent from the 15 rules. |
| `Array.isArray`/`new Array(n)` lib fixes | C.3, C.5, D.5 | Keep as mechanism under S8 — already matched above; this is the built evidence. |
| The `x?: T \| undefined` codemod | K.1 item 3 | Keep as evidence (adoption cost), not as a mechanism — it is a migration tool, not a soundness rule. |
| The per-file sound level's two mechanisms (declaration tier, report-site filter) | D.11 | Keep as mechanism, but it answers a question the user's document never asks: how does an existing, large codebase adopt this incrementally? Attach as a new subsection under "how the compiler should apply this," not under any S-point. |
| The 171-row ledger appendix | Appendix | Keep as evidence, by reference only — v4 should be far shorter than v3.10, and this is exactly the material the outline (Section 5) keeps out of the body. |

---

## 3. Gaps in the user's design that v3.10 (or the ledgers) cover

The user's own text names seven areas needing coverage: "Initialization,
declaration merging, enums, receiver binding, prototype tests,
reflection, and host APIs." Mapped:

- **Initialization** → G.2 (a base constructor calling an overridden
  method reads an uninitialized derived field), and the binding-pattern
  default-value site in B.2.
- **Declaration merging** → G.7 (interface+class merging), D.10
  (augmentation rules), the per-member merged-symbol trust-tier rule
  (A.3).
- **Enums** → all of Section I: the numeric-range gate, the `flags enum`
  carve-out, the reverse-map `| undefined` fix, string/`const enum`
  handling.
- **Receiver binding** → G.1, detached `this`, word for word what the
  user's S4 sentence ("Detached methods must still require the `this`
  value they use") already asks for.
- **Prototype tests** → C.4 (`instanceof` with a lying
  `Symbol.hasInstance`), B.9 (`Object.create`/`defineProperty`/
  `setPrototypeOf`).
- **Reflection** → B.9 again, plus the reflective-redefinition fix to
  narrowing invalidation in C.2, and the `Reflect.get` lib fix (D.5).
- **Host APIs** → D.5 Tier B (DOM lib fixes: `Event.target`,
  `addEventListener`, `setTimeout`), H.3 rule 6 (`DOMException`), the
  host-semantics note in A.1.

Gaps the user's text does **not** name at all, beyond that list:

- **Accessor divergence** (a setter narrower than its getter, widened
  through a mutable interface) — B.9, ledger 01 C5/C6.
- **`!:` field assertions** — D.4, distinct from `!` and unmeasured by
  the user's own cost sense of the problem.
- **Array.isArray narrowing to `any[]`, not `unknown[]`** — a precision
  hole, not a soundness one, but real — C.3, D.5.
- **`using`/`await using` disposal** — H.4. Tangled with Section H,
  which the user's design rejects (see conflict 2); the `SuppressedError`
  retyping specifically could survive as a lib-overlay fix even if the
  rest of Section H does not.
- **Decorators** — measured harmless in dogfood round 2 (G.7, G.8, M74,
  M75); the user's design never mentions decorators at all.
- **Types-only packages** — a complete no-op under sound mode (A.2); not
  mentioned, and arguably does not need to be, since there is nothing to
  say.
- **Generator `next(arg)`/`AsyncGenerator TReturn`** — the single open
  research question in all of v3.10 (F.10, G27), not falsified either
  way after nine rounds. Not mentioned by the user at all.
- **Template-literal patterns** (`${number}` accepting non-canonical
  spellings) — out of scope in **both** documents; v3.10 names it a
  precision issue, not a soundness one (G14). Not a gap, just worth
  confirming the two documents already agree here.

---

## 4. Gaps in v3.10 that the user's design adds

1. **Hidden optional/rest parameters (S7).** No section anywhere in
   v3.10 — not B, not F.8, not the appendix — addresses TypeScript's
   own long-standing arity-hiding hole (issue #13043, cited by the user
   directly). The appendix's G19 ("extra-argument arity permissiveness")
   is a *different* problem (a callback accepting fewer arguments than
   it is called with, which is sound) and must not be confused with
   S7's problem (a wrapper hiding a *required* parameter, which is
   not). Evidence needed: a soundness reviewer should confirm the
   runtime-crash witness the user gives; a cost reviewer should measure
   how often real code assigns a function with a default parameter to
   a narrower function type.

2. **Exact/hidden properties (S9).** v3.10's excess-property checks
   (E.4) and `Spread<L,R>` (E.1/E.2) both work from a type's *declared*
   key set. Neither detects the user's own spread example, where a
   hidden, wider-typed property overwrites a visible one at runtime.
   Evidence needed: how often real code narrows an object's visible
   type without narrowing its actual shape, then spreads it — this is
   exactly the shape ledger 05's own dogfood pass would have to
   re-measure for, since no existing false-positive/true-positive class
   covers it.

3. **Per-overload checked promises (S11).** v3.10's F.8 explicitly
   settles for the weaker union-of-returns check and calls full
   per-branch checking permanently out of scope, citing Microsoft's own
   closed issue. The user's rule rejects that compromise with a working
   counter-example. Evidence needed: the soundness reviewer must decide
   whether v3.10's stated floor is acceptable under the user's rule, or
   whether v4 must design the flow-sensitive per-branch check v3.10
   declined to build; the cost reviewer must then measure it, since
   nothing in this project's nine rounds ever tried.

4. **Predicate subtyping and both-sided predicate guarantees (S2, S4).**
   No mechanism anywhere checks whether a narrower type predicate can
   be safely widened to a broader one (the `isOne`/`isNumber` example).
   D.7 checks a predicate's *own* body against its *own* declared type,
   which is a different question. Evidence needed: how often real code
   assigns one predicate-typed value to a differently-typed predicate
   variable — likely rare, but unmeasured.

5. **Mutation guarantees on function types (S4).** No effect or purity
   concept exists in v3.10's type system at all; C.2 sidesteps the
   question by invalidating narrowings conservatively on *any* call,
   which is a different, stricter answer to a related but distinct
   problem (narrowing survival, not function-type substitutability).
   Evidence needed: a soundness reviewer should confirm whether S4's
   function-purity-substitution hole is reachable through v3.10's
   existing method-contravariance and function-typed-property rules, or
   whether it needs new machinery.

6. **Index-signature writes weakening a specific property (S14,
   second example).** `noUncheckedIndexedAccess` (F.7) only makes index
   *reads* honest; nothing makes an index *write* respect a
   co-existing, more specific literal-typed property. Evidence needed:
   how often real code declares both an index signature and a specific
   literal key on the same type (the `Answers` shape) and writes through
   the index — likely rare in application code, more common in
   dictionary-shaped library types; unmeasured.

7. **Absolute inheritance write-permission rule (S3).** Already
   flagged as conflict 3 above. Needs the soundness reviewer to state,
   in one place, whether B.4's readonly-narrowing allowance is actually
   safe once combined with the rest of v3.10's write-type invariance
   rules, and needs a new acceptance program (an upcast-then-write
   witness) either way.

---

## 5. The v4 outline

v4 keeps the user's document structure and voice. It is far shorter
than v3.10. v3.10 stays as the evidence appendix, referenced by section
number, not copied. Every fold-in below names the exact v3.10
section(s); every open decision is phrased as a question, with the
evidence that would answer it.

### Front matter: what sound means here

Keep the user's text as-is. Add one paragraph resolving conflict 1 (the
`.d.ts` trust boundary), because it changes what "sound" can honestly
claim. **Decision:** does the parent accept a trust-tier architecture
(A.2) where a `.d.ts` target keeps standard rules, or does the parent
want the stronger claim the user's sentence currently makes, accepting
that no real dependency will pass under it? Evidence: A.2's own
measured fact that a typical application loads 21-37 dependency
packages, and none of them are sound-checked from the outside without
this architecture.

Add one sentence resolving the checked-exceptions question (conflict
2): does Section H (typed exceptions) belong in the sound-mode spine at
all, given the user's own scope statement rejects checked exceptions?
**Recommendation, stated for the parent to confirm:** drop Section H
from the core spine; keep it, if at all, as a clearly separate, later,
opt-in track — v3.10 itself already says Section H has "no dogfood
measurement anywhere in this project's nine-round history" and is
outside its own realism claim.

### Reading the examples

Keep as-is, unchanged.

### S1. Make unchecked operations explicit

- Fold in: D.1, D.3, D.4 (built, shipped); D.6 and its provenance fix
  (designed this round); D.2's text (assignable-only `as`, catch
  carve-out — designed, Phase 2).
- **Decision 1:** resolve the `.d.ts`-weakening conflict (see front
  matter). This is the same decision, stated once, referenced here.
- **Decision 2:** is `unsafeCast`'s mechanism (a real declared function,
  tracked through the trust report, with the provenance-laundering fix)
  an acceptable answer to "the compiler must resolve the actual
  declaration, not recognize a special function name that someone can
  shadow"? Evidence: D.6's own provenance-crossing fix, built this
  round, already does this.
- **Decision 3:** does `UnsafeVariance<T>` (D.12) count as an S1-family
  escape, subject to the same counting and trust-report discipline as
  `unsafeCast`? Evidence: D.12 already gives it that treatment; this is
  a confirmation, not new design.

### S2. Check type predicates

- Fold in: D.7 (tightened this round from grammar-matching to
  assignability checking).
- **Decision:** one-sided predicate syntax is undecided in *both*
  documents. Does v4 keep it as an open question, or commit to a
  specific form now? No evidence exists either way — this is a genuine
  open design item, not a measurement gap.
- **Open gap, not yet a decision:** predicate subtyping (gap 4 above)
  has no mechanism at all. Flag for the soundness reviewer.

### S3. Make writable types invariant

- Fold in: B.1, B.2, B.2.1 (synvar), B.2.2 (R4), B.4, B.5, B.6 — the
  best-measured part of v3.10; cite the specific numbers (R1-R4+synvar
  measured within noise of baseline on all five original projects, per
  A.3's own table).
- **Decision:** resolve conflict 3 (inheritance write-permission vs.
  B.4's readonly-narrowing allowance). Evidence needed: a new
  acceptance program testing the upcast-then-write case; the soundness
  reviewer should build and run it before v4 states a rule either way.

### S4. Check methods like functions

- Fold in: B.1, B.2.1, G.1 (gated behind its own measurement pass, per
  Section B.8's precedent).
- **Decision:** does v4 adopt v3.10's appendix C7 answer to
  "methods-readonly," or keep it open as the user's document currently
  has it? Evidence: C7's own stated reasoning (a method is only ever
  observed by being called, so reassignment cannot introduce a value
  the next call wouldn't already reject).
- **Open gaps, not yet decisions:** predicate widening and mutation-
  guarantee preservation (gaps 4 and 5 above) need soundness review
  before any mechanism can be proposed.

### S5. Enforce readonly in assignments

- Fold in: E.7, B.9, A.1's aliasing-boundary language (near-verbatim
  match to the user's own text — no changes needed here beyond citing
  the section).
- No open decision; this is Phase 2, designed, unmeasured, and both
  documents already agree on the exact limit.

### S6. Forget narrowings after possible mutation

- Fold in: C.2 in full (the stability-based rule, the closure-through-
  intermediary fix, the `Object.defineProperty`/reflection exclusion).
- **Decision:** does v4 want the effect-based refinement the user's
  text leaves room for ("verified effect information can keep valid
  narrowings"), or accept C.2's stricter, effect-free rule as final?
  Evidence: none exists either way; this needs a cost measurement on a
  project where the stricter rule's false-positive rate matters, which
  no dogfood round has run.

### S7. Keep optional parameter information

- Fold in: **nothing** — this is gap 1. State plainly in v4 that no
  mechanism exists yet.
- **Decision, as a question for the soundness reviewer:** what is the
  smallest correct fix (an arity check at function-type assignment
  sites), and does it collide with anything in B.2's call-site relation
  selection? No evidence exists; this is new design work, not a fold-in.

### S8. Include missing array elements

- Fold in: F.7 (shipped, unchanged), C.5 + D.5 (`new Array(n)` retyped
  and marked fresh — built and measured this round, dogfood round 2's
  own FP-2 finding).
- No open decision on the built half. **Small verification gap:**
  destructuring, spread, and generic-helper coverage over a sparse
  array were never separately run as acceptance programs; add them.

### S9. Account for properties hidden by a type

- Fold in: E.4, E.1/E.2 as the *closest existing* mechanisms, stated
  plainly as insufficient for this rule (gap 2 above).
- **Decision, for the soundness reviewer:** does v4 need a real exact-
  types mechanism, or is a narrower fix (tracking known-vs-possible
  extra keys through a spread specifically) enough? No evidence exists;
  this needs new design and then a dogfood-style measurement, the same
  discipline every other rule in v3.10 already got.

### S10. Type spread as an overwrite

- Fold in: E.1, E.2 (shipped), E.3 (designed, Phase 2), E.8. Near-exact
  match; no open decision.

### S11. Check each overload's promise

- Fold in: F.8, stated as v3.10's *current, insufficient* answer (gap 3
  and conflict 4 above), not as a settled mechanism.
- **Decision, for both reviewers:** does the parent accept v3.10's
  floor (the union-of-returns check, with full per-branch checking
  named a permanent gap), or does v4 commit to building the flow-
  sensitive check v3.10 declined? Evidence: none exists on cost, since
  no round of this project ever attempted it; Microsoft's own upstream
  issue (#47939) is the only existing signal, and it is a "will not fix"
  for the general case, not a cost measurement.

### S12. Don't guess when recursive checking gets stuck

- Fold in: A.3 (both invariants), B.2.1's least-fixed-point and
  permutation test, the harness's crash-detection and capacity-
  diagnostic rules — the most measurement-dense fold-in in this
  outline.
- **One sentence to add, not a decision:** state explicitly that the
  relater's pre-existing "assume related" cycle guard is load-bearing,
  pre-existing infrastructure, not new guessing, so a reader does not
  mistake it for a violation of this rule.

### S13. Preserve discriminated unions when writing

- Fold in: the union-write gate (shipped Phase 1 item, true positives
  confirmed in dogfood). No open decision; both documents already stop
  at the same acknowledged limit (no protection against an observable
  invalid intermediate state between two separate writes).

### S14. Check generic reads and writes against the actual type

- Fold in: B.5 (all four write vectors — well covered), F.1.
- **Decision, for the soundness reviewer:** the index-signature-
  weakening half (gap 6 above) has no mechanism. Is it in scope for
  v4's first release, or deferred alongside S9's exact-types question,
  since both need a similar kind of "does this key actually collide
  with a known specific key" tracking? Evidence: none exists; would
  need new design plus measurement.

### S15. Distinguish a copy from a shared array

- Fold in: B.3 in full, including the freshness carrier (spike-fresh)
  and the "fresh" return-marker recommendation (Section M question 1),
  which directly answers the user's own "that choice is open" sentence.
- No open decision on the mechanism; **one open decision remains, from
  v3.10's own Section M:** ship the fresh-marker as a closed,
  lib-declared list only for v1 (v3.10's recommendation), or add
  user-facing syntax now? Evidence: v3.10 recommends waiting for a
  measured Phase 2 need before adding syntax; no counter-evidence
  exists.

### How the compiler should apply this

- Keep the user's five points, but correct or extend each against
  v3.10:
  - One `sound` option, structural typing kept: fold in A.3.1, no
    change needed.
  - Forcing strict/`noUncheckedIndexedAccess`/`exactOptionalPropertyTypes`:
    **replace the unscoped version with F.6's trust-boundary-scoped
    version.** This is gap 5 in Mapping A — the user's current wording
    would reproduce the exact mistake (61% diagnostic noise) v3.10 had
    to correct after shipping it once already.
  - `.d.ts` must not weaken the rules: resolved in the front matter
    (conflict 1).
  - Existing libraries need compatible types: fold in A.2 (trust tiers)
    and D.5 (Tier A/B lib overlay), which already has a concrete first
    slice, not just a principle.
  - Cache keys must include the mode: fold in A.3 Invariant 1 and the
    fresh-buildinfo harness rule — a concrete, built mechanism for what
    the user states as a principle.
- **New subsection to add, not in the user's current text:** incremental
  adoption for an existing codebase. Fold in D.11 (the two per-file
  mechanisms) and D.9 (monorepo composition facts). The user's document
  has no answer at all for "how does a large, partially-typed codebase
  adopt this," and v3.10 found this is not a minor omission — it is,
  per council v4, "the single largest missing adoption lever."
- **Decision on phasing:** reconcile the user's five build steps against
  v3.10's five-phase breakdown (Phase 1'/Increment 2/Phase 2/3/4). They
  do not match on sequencing (see Mapping A). **Recommendation:** keep
  v3.10's finer, evidence-driven order; restate the user's five steps as
  a coarser summary of it, with an explicit note that unchecked-
  operations (S1) and readonly-in-assignments (S5) ship later than the
  user's step 2 implies, and why (K.3 item 4's inference-improvements-
  first sequencing).

### What would verify it

- Keep the user's text; it already matches v3.10's actual discipline
  closely. Fold in: K.6 (paired tests), L (acceptance programs), J
  (eleven-project dogfood evidence), A.3/J.9 (performance invariants and
  the named exception).
- **Small addition:** watch-mode testing. Never done anywhere in
  v3.10's nine rounds. Add as a stated gap, not yet closed.

### Prototype status and open decisions

- Update against v3.10's actual measured state, not the user's original
  September 17 snapshot: several items the user lists as "still to
  decide" are already answered by v3.10's build —
  - stdlib/DOM first slice: **answered**, D.5's Tier A/B tables.
  - time/memory budgets: **answered**, A.3 Invariant 2's exact numbers
    (2x wall/RSS, 1s/256MB floor).
  - methods-readonly: **v3.10 has a decision (C7); the user's document
    does not yet reflect it** — flag for the parent to confirm or
    override.
  - ownership types for S15's copy problem: **v3.10 leans against
    public ownership-type syntax**, preferring the fresh-marker
    mechanism instead — flag as a lean, not yet a firm decision.
  - unchecked-code/one-sided-predicate syntax, and which effects can be
    inferred: **still genuinely open in both documents.**

### References

- Keep the user's GitHub issue links as-is.
- Add one line: "v3.10 (`sound-plan-v3.md`) is the evidence appendix for
  every measured claim in this document, section-referenced throughout,
  not copied here."

---

## Report to the parent

**File written:** `.workplace/docs/user-design-review/03-coherence-and-v4-outline.md`
(this file).

**Conflicts needing a decision, one line each:**

1. The user says a `.d.ts` target must not weaken the rules; v3.10's
   entire trust-tier architecture exempts `.d.ts`-declared targets by
   design.
2. The user's scope statement excludes checked exceptions; v3.10
   Section H is a full typed-exceptions design (`throws T`,
   `Promise<T,E>`, throws-polymorphism).
3. The user says inheritance cannot remove a base type's write
   permission; v3.10's B.4 Kotlin-readonly-override rule permits
   exactly that, with no stated check on the resulting upcast-then-write.
4. The user requires checking every overload's individual return
   promise; v3.10's F.8 settles for a union-of-returns check and calls
   full per-branch checking permanently out of scope.
5. The user leaves methods-readonly-by-default undecided; v3.10's
   appendix (C7) already states a decision, with reasoning, that the
   user's current text does not reflect.
6. The user's compiler-application text forces `exactOptionalPropertyTypes`
   with no scoping caveat; v3.10 found blind forcing produces 61% of
   all diagnostics as noise and requires trust-boundary scoping instead.

**Top five things the user's design lacks, against v3.10:**

1. Any trust-tier / `.d.ts`-boundary architecture — the basis of how
   v3.10 makes the mode adoptable against a real ecosystem.
2. A performance discipline (the purity and failure-cost invariants,
   and the whole R1-R4/synvar program) — the user's document never
   discusses implementation cost or performance risk at all.
3. Any real-project adoption evidence — no dogfooding, no measured
   diagnostic counts, no named permanent exceptions.
4. An incremental-adoption mechanism for an existing, large codebase —
   v3.10 calls this the single largest missing adoption lever, and the
   user's document has no equivalent.
5. A concrete first slice of the standard library and DOM definitions —
   the user leaves this "still to decide"; v3.10 has already built and
   measured one.

**Top five things the user's design adds, against v3.10:**

1. A hidden-parameter/arity soundness rule (S7) — a real, well-known
   TypeScript hole (issue #13043) with no coverage anywhere in v3.10.
2. Exact/hidden-property tracking (S9) as a first-class rule, not just
   excess-property warnings — and a worked example v3.10's own spread
   mechanism does not catch.
3. A per-overload checked-promise requirement (S11) that explicitly
   rejects the compromise v3.10 settled for, with a working
   counter-example.
4. Predicate subtyping and preserved mutation guarantees on function
   types (S2, S4) — no mechanism for either exists anywhere in v3.10.
5. Index-signature-write protection against weakening a co-existing
   specific property (S14's second example), and a hard, unconditional
   version of the inheritance write-permission rule (S3) that forces a
   real decision on v3.10's B.4 ambiguity.

**Blockers:** none for this deliverable. The file above is complete.
The conflicts listed are decisions for the parent and the user, not
blockers to writing v4's first draft — v4 can be drafted with each
conflict stated as an open question, exactly as the outline in Section 5
does throughout.
