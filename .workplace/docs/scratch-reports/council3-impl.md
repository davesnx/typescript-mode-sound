# Council v3, seat 3: implementability and performance

Read-only in the repository. All builds and runs are in
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/c3/`.

---

## 1. What I inspected, and what I ran

### Files and lines read

| Path | What I took from it |
|---|---|
| `.workplace/docs/sound-plan-v3.md` | §A.3 invariants 1-2 (lines 124-219), §B.3 freshness (293-361), §K.1 Phase 1' table (1744-1770), §K.2-K.6 (1771-1871), §L (1872+) |
| `.workplace/docs/ledger/05-dogfood-real-projects.md` | §2 headline table (85-121), §3.1 zod (124-170), §5.4 capacity collapse (480-494), §9 reproduce (885-899) |
| `.workplace/docs/ledger/03-type-operators-generics.md` | G22 tuple dispatch, G3/G4/G5 (method bivariance closes four holes), G23 (array positive control) |
| `tsc/internal/checker/relater.go` | `Relation` (98-116), the five relation fields, `isTypeRelatedTo` (169-204), `checkTypeRelatedToEx` (358-397), `recursiveTypeRelatedTo` cache (3143-3160), `relateVariances` closure (3341-3381), `typeArgumentsRelatedTo`, `getVariances` + shipped gate (1317-1361), `compareSignaturesRelated` `methodBivariant` (1567-1575), the type-reference fast path and tuple exclusion (3896), `structuredTypeRelatedToWorker` array-literal exemption (3903-3912), `getRelater`/`putRelater` (2642-2661) |
| `tsc/internal/checker/checker.go` | relation cache fields (824-828), `getRelationKey` (18049-18065), `soundGateApplies`/`soundGateAppliesToSymbol` (14162-14183), `createUnionOrIntersectionProperty` sound union-write (22053-22135), `chooseOverload` relation choice (9114-9119), `isSignatureApplicable` (9447-9500), all 41 `checkTypeAssignableTo*` sites |
| `tsc/internal/checker/flow.go` | `getEvolvingArrayType` (1509-1518), `finalizeEvolvingArrayType` (1566-1571), `getFinalArrayType` (1573-1578), `createFinalArrayType` |
| `tsc/internal/compiler/checkerpool.go` | parallel checkers, demand-driven file assignment |
| `git diff tsc/internal/checker` | the as-built seven gates, 201 insertions across three files |

`perf-zod.md` does not exist. `scratchpad/perf/` holds a half-built
bisection: `soundoff.go` defines `soundGateOff` but no call site references
it, and `perf/res/` contains one 0.17 s / 0-error run, which is a baseline
run, not a `--sound` run. Nothing there to reconcile.

### Experiments

Built four binaries from a private copy of `tsc/` with a per-gate
bisection switch (`SOUND_OFF=arrays,methods,unionwrite,spread,genericspread,eopt`)
and an experiment switch (`SOUND_EXP`). Target: zod at the dogfood
`tsconfig.lib.json`, 100 files. `GOMEMLIMIT=6GiB`, `timeout -s KILL`.
Numbers below are uncontended; I re-ran everything after discovering that a
concurrent background run inflated a first pass by ~20 percent.

**Per-gate bisection, zod.** `--sound` on, one gate at a time.

| Configuration | wall | peak RSS | diagnostics |
|---|---|---|---|
| no `--sound` (baseline) | 0.17 s | 53 MB | 0 |
| `--sound`, all six switchable gates off | 0.22 s | 45 MB | 1 |
| only array/tuple invariance | **74.44 s** | 6.16 GB (cap) | 12 |
| only method-bivariance removal | **>400 s, killed** | (cap) | — |
| only union-write intersection | 0.30 s | 41 MB | 1 |
| only spread-conflict check | 0.21 s | 45 MB | 1 |
| only generic-spread `Omit` | 0.28 s | 41 MB | 2 |
| only forced `exactOptionalPropertyTypes` | 0.41 s | 66 MB | 77 |
| everything except method bivariance | 71.79 s | 6.12 GB (cap) | 89 |

The 6 GB figures are the `GOMEMLIMIT` soft cap, not the natural peak. The
ledger's uncapped 209 GB stands.

**Array-invariance fix candidates, zod, array gate only.**

| Variant | wall | peak RSS | diagnostics |
|---|---|---|---|
| as built | 74.44 s | 6.16 GB (cap) | 12 |
| v3 fix 6 exactly as written: cached per-arity invariant table **plus** mutual-assignability pre-check | **>180 s, killed** | (cap) | — |
| cached table plus suppressed `reportErrors` structural fallback | 74.09 s | 6.14 GB (cap) | 12 |
| trust a cached failure on the error-reporting pass (`relater.go:3145`) | **8.91 s** | 2.15 GB | 13 |
| invariance by identity compare (`Unmeasurable`), which silently disables the gate | 0.32 s | 74 MB | 1 |

**Method-bivariance fix candidate.** Trusting cached failures on the
reporting pass: still >400 s, killed. No measured lever helps this gate.

**Fix 5, tuple dispatch (G22).** One-line change to the `!isTupleType(source)`
exclusion at `relater.go:3896`, restricted to mutable tuple pairs under
`c.sound`.

| | wall on zod | zod diagnostics | G22 witnesses caught | must-accept cases |
|---|---|---|---|---|
| off | 0.18 s | 1 | 0 of 2 | pass |
| on | 0.21 s | 1 | **2 of 2** | pass |

Message quality is good without further work, because the tuple fast path
compares elements rather than descending into `Array`'s interface:
`Type 'string | number' is not assignable to type 'string'`.

**Freshness probes.** `--sound`, `strict`, `lib es2018`.

| Program | Result | Plan says |
|---|---|---|
| `const a: Animal[] = [new Dog()]` | accept | accept (B.3 case 1) |
| `const dogs = [new Dog()]; const b: Animal[] = dogs` | reject | reject |
| `const w = {v:"hello"}; const g: {v:string\|number} = w` | accept | reject (headline hole, Increment 2, not yet shipped) |
| `const c: {xs: Animal[]} = {xs:[new Dog()]}` | **accept** | fix 3 claims this is a false positive |
| `const b: {xs:(string\|number)[]} = {xs:[]}` | **accept** | fix 3 claims this is a false positive |
| zx `store: TSpawnStore = {stdout:[stdout], ...}` shape | **accept** | fix 3 claims this is a false positive |
| `const xs = []; xs.push("a"); return xs` as `(string\|number)[]` | **reject** | fix 3, correct: real false positive |
| `const d: Animal[] = mk()` (call result) | reject | reject (B.3, not fresh) |
| `const t:(string\|number)[] = [...src]` | accept | accept (spread copies) |

**Prototype dogfood CI harness.** Four projects, base and sound, 8 compiler
runs: **4.2 s total wall**. Counts match ledger 05 exactly for hono (86),
fastify-demo (7) and redux-app (13); zx reports 9 against the ledger's 8.

| project | base | base n | sound | sound n | ratio |
|---|---|---|---|---|---|
| hono | 0.59 s | 0 | 0.50 s | 86 | 0.85x |
| fastify-demo | 0.34 s | 0 | 0.38 s | 7 | 1.12x |
| redux-app | 0.35 s | 0 | 0.55 s | 13 | 1.57x |
| zx | 0.62 s | 0 | 0.72 s | 9 | 1.16x |

**Run-to-run variance, redux-app.** Five baseline runs: 0.36, 0.34, 0.36,
0.31, 0.36. Five `--sound` runs: 0.35, 0.37, **0.99, 1.01, 1.78**. Eight
`--sound` diagnostic counts: 13 every time. Four hono counts: 86 every time.

---

## 2. Plan in five lines

1. Bisect the seven shipped gates on zod to test v3's Invariant 2 diagnosis.
2. Build and measure v3 fix 6 exactly as written, against three alternatives.
3. Read the `Relater` to decide whether a sixth relation and a per-property
   fallback are implementable without breaking the cache.
4. Probe the freshness rules in B.3 against `ObjectFlagsArrayLiteral` and the
   evolving-array machinery.
5. Prototype the §K.6 CI harness and measure its runtime and its variance.

---

## 3. Findings

### BLOCKER 1. v3's Invariant 2 diagnosis names the wrong gate, and fix 6 as written makes zod worse

§A.3 Invariant 2 and §K.1 fix 6 attribute zod's 1386 s to the array
invariance table: an uncached `getSoundInvariantArrayVariances` and a
missing mutual-assignability pre-check. Both halves are wrong.

**The pre-check already exists.** Invariant variance in
`typeArgumentsRelatedTo` (`relater.go`, the `else` arm of the variance
switch) *is* the mutual-assignability check: covariant first, then
contravariant. The structural walk over `concat`/`pop`/`slice`/`reduce` runs
only after that check has already failed. Adding the same test again in front
of it cannot save work on the path that costs anything.

**Adding it measurably costs.** v3 fix 6 as written takes zod from 74.44 s to
over 180 s. Mechanism: the pre-check calls `c.isTypeAssignableTo`, which
takes a *fresh* `Relater` from the pool (`relater.go:2642`), so it sees
neither the in-flight `maybeKeysSet` assumptions nor the `relationCount`
budget of the walk it interrupts. On zod's mutually recursive schema types
that is a second, unmemoised deep exploration per array pair.

**Caching the table is measurably irrelevant.** A per-arity package-level
table gives 74.09 s against 74.44 s, inside run-to-run noise. The allocation
is one 1-element slice per comparison; it was never asymptotic.

**The gate that actually dominates is method-bivariance removal**
(`relater.go:1567-1575`), which alone exceeds 400 s while array invariance
alone is 74 s. §A.3, §B and §K.1 never mention it. This is the plan's most
valuable gate: ledger 03 records that it closes G3, G4 and G5 on its own.
So the plan's highest-value gate is its worst perf problem and the plan has
no fix for it, while the plan's stated perf fix targets a cheaper gate and
regresses it.

*Change:* rewrite §A.3 Invariant 2's worked example and §K.1 fix 6. Split
fix 6 into two items, one per gate, and state the real mechanism (below).

### BLOCKER 2. The real mechanism is failure cost, which no cache addresses

Three code facts explain every number above.

1. `relater.go:3145`: a cached *failure* is deliberately ignored when
   `reportErrors` is set, so the comparison reruns from scratch to build a
   message. Trusting that cache takes array invariance from 74.44 s to
   8.91 s, an 8.4x lever.
2. `relater.go:3372`: when variance is invariant and `reportErrors` is set,
   the checker deliberately falls through to a full structural comparison to
   explain *why* the type is invariant. For a lib-declared `Array` that
   explanation is the `concat`/`slice(...).pop()` chain ledger 05 §5.11
   complains about. Suppressing it buys nothing measurable (74.09 s), so the
   bad message and the cost are separable problems, not one problem.
3. A gate's cost tracks how many comparisons it turns from success into
   failure. The identity-compare variant runs in 0.32 s precisely because
   the comparison then *succeeds* through the structural fallback; success
   prunes and caches, failure explores.

So Invariant 2's recipe ("ship a cache, ship a pre-check") does not follow
from the mechanism. The honest statement is that making a relation stricter
makes previously-successful comparisons fail, and failure in this relater is
two to three orders of magnitude more expensive than success on recursive
generic types.

No configuration I measured meets the 2x criterion while still producing the
gate's diagnostics. The best is 8.91 s against 0.17 s: 52x wall, 40x memory.

*Change:* replace §A.3 Invariant 2's rule with one stated over failure cost,
and make the reporting-pass failure cache the named first lever.

### BLOCKER 3. A mid-recursion relation switch is unsafe with the current Relater

§B and §A.3 require the sixth relation to fall back per-property to the
ordinary relation when a nested property is declared in a `.d.ts`. That
fallback is pure, as the plan says, and a `(source, target, relation)` cache
key is fine, because the relation *is* the map (`r.relation.get`/`.set`) and
`getRelationKey` at `checker.go:18049` never encodes it. Two other pieces of
Relater state are not relation-keyed and break:

- **`r.maybeKeysSet`** holds the in-flight "assume related" set that makes
  recursive comparison terminate (`relater.go:3166-3175`). It is keyed by the
  relation-agnostic id. If a sound value-flow comparison of `(A,B)` is in
  flight and a nested ordinary comparison of `(A,B)` is requested, the nested
  call returns `TernaryMaybe` on the *other* relation's assumption. That is
  a correctness bug, not a slowdown.
- **`r.relationCount`** is seeded as `(16_000_000 - relation.size()) / 8` at
  `relater.go:369`. A sixth relation starts empty, so it gets a larger
  complexity budget than the ordinary relation once that cache is warm, and
  "Excessive complexity comparing types" then fires at different places than
  today. zod already reports 34 capacity diagnostics.

The two ways out are both bad. Save and restore `r.relation` in place and the
`maybeKeysSet` bug is live. Take a fresh `Relater` per fallback and you get
exactly the construction I measured in fix 6's pre-check: over 180 s, because
each fallback loses the recursion assumptions that make recursive types
terminate.

*Change:* §B must either drop the per-property fallback and make the sixth
relation self-contained, or specify a `maybeKeys` key that includes the
relation and a shared `relationCount`. State which.

### SHOULD-FIX 4. Fix 1 as worded contradicts itself, and the sixth relation is the only coherent reading

§K.1 fix 1 says to "key on the target declaration via the existing
`soundGateAppliesToSymbol` pattern, resolved once by the caller". For arrays
those are different things with different outcomes. `globalArrayType`'s
declaration is in `lib.es5.d.ts`, so `soundGateApplies` on it
(`checker.go:14162`, which returns false for any declaration file) is always
false and the gate becomes permanently inert. Only the "resolved once by the
caller" half works, and that is the sixth relation.

The call-site census says it is implementable. Of 41 `checkTypeAssignableTo*`
sites, about 20 are value-flow (initializers at 6047/6076/6110, returns at
4146/4183, assignment at 13015, destructuring at 12923, `satisfies` at
10945, `yield` at 11192, for-of at 4100, enum member at 24548, JSX
attributes at `jsx.go:552`, and 5836/13996/14013), about 8 are declaration
conformance (4369/4373/4417/4565/4574/5109), and about 13 are classification
(constraints at 2670/3078/9432, variance annotations at 2692, type
predicates at 3129, mapped-type names at 3427/3430, `in` operands at
13332/13335, `Symbol.hasInstance` at 13310). Argument checking needs no new
plumbing at all: `isSignatureApplicable` already takes a `relation`
(`checker.go:9447`) and `chooseOverload` already picks it
(`checker.go:9114-9119`).

That last point carries a trap the plan does not name. Overload selection
runs `chooseOverload(&s, c.subtypeRelation)` first and only then
`c.assignableRelation`. If the sixth relation replaces the second call but
not the first, selection stays classification, which is what the plan wants,
but a call can then select an overload that the sound relation rejects, and
the diagnostic will name a signature the user did not expect. Decide and
write it down.

There are also 79 `isTypeAssignableTo` query sites. Several are preconditions
for a value-flow check and must agree with it or the two disagree. The
shipped union-write gate is already an instance: `checker.go:12994` guards on
`!c.isTypeAssignableTo(rightType, leftType)` under the ordinary relation and
then reports a sound-mode diagnostic.

*Change:* §K.1 fix 1 should say "select the relation at the call site", drop
the `soundGateAppliesToSymbol` wording, and add the overload-selection
decision. §B should list which query sites move.

### SHOULD-FIX 5. B.3's freshness rules cannot be built on the flags the plan implies, and three of its four accept cases already pass

`ObjectFlagsFreshLiteral` is a real freshness marker and is stripped:
`getRegularTypeOfObjectLiteral` clears it and is called on assignment and on
arguments. `ObjectFlagsArrayLiteral` (`types.go:623`, set at
`checker.go:8291`) is an *origin* marker and is never stripped anywhere in
the tree. It survives on the type for that literal node's lifetime.

That happens to be safe today only because a variable's declared type is a
different, widened type that does not carry the flag, which my probe
confirms: `const dogs = [new Dog()]; const b: Animal[] = dogs` is correctly
rejected. It is not safe as a foundation for fix 3.

Specifically, the evolving-array half of fix 3 cannot be done by setting the
flag where it looks natural. `createFinalArrayType` (`flow.go`) routes
through `createArrayType`, whose results are interned per element type. Set
`ObjectFlagsArrayLiteral` there and every `string[]` in the program becomes
exempt, not just the evolving one. The plan's own wording, "alias-count-based
fresh exemption", is a flow analysis, not a flag, and is not a 1-3 day
scoping correction.

The good news is that fix 3 is mostly unnecessary. Of the four shapes §B.3
lists as false positives, three already accept: the nested array literal in
an object literal, `{xs: []}`, and the zx `core.ts:889`
`store: TSpawnStore = {stdout:[stdout]}` shape. The array-literal exemption
at `relater.go:3903` is already recursive in effect, because each literal
node gets its own flagged type. Only the evolving-array widening case
genuinely fails, and note that zx `core.ts:743` as the plan describes it
(`const refs = []`, pushes, `return refs` where the declared return is
`string[]`) does *not* fail either, because no widening happens. The failing
shape is the widening one.

*Change:* §B.3 should cut the recursive-literal claim, keep the
evolving-array case, re-cost it as flow work rather than a scoping fix, and
re-verify the zx line numbers it cites.

### SHOULD-FIX 6. The 2x criterion is not measurable as written

Two obstacles, both measured.

The `--sound` path has 5x run-to-run wall variance on redux-app (0.35 to
1.78 s) while the baseline holds 0.31-0.36 s. The cause follows from
Invariant 1's own violation: `c.currentNode` gates the array table, files are
handed to a pool of checkers demand-driven (`compiler/checkerpool.go`), and
each checker carries its own `currentNode` and its own relation caches
(`checker.go:824-828`). Which checker first compares a given type pair, and
therefore whether the expensive path is taken, varies per run. A 2x ratio
gate cannot sit on a 5x measurement. Note that redux-app's 1.57x in my
harness table is already near the budget on a 1,491-line project.

Diagnostic counts, by contrast, are stable: 13 on redux-app across eight runs
and 86 on hono across four. A count-based gate is viable today; a
wall-time-ratio gate is not.

*Change:* §A.3's acceptance criterion and §L need a median of at least five
runs, a minimum-duration floor below which the ratio is not asserted, and an
absolute memory ceiling rather than a ratio. Fixing Invariant 1 should
remove most of the variance, so re-measure after fix 1 before setting the
number.

### NIT 7. The union-write gate is not scoped to value-flow sites at all

`createUnionOrIntersectionProperty` (`checker.go:22053-22135`) writes
`links.soundIntersectWrite` and an intersection `writeType` onto the
*symbol*. Every consumer of that write type sees it, in every relation, not
only at value-flow sites. It is pure and cacheable, since it is a function of
the member declarations, so Invariant 1 is satisfied. But it is a different
mechanism from the sixth relation the plan describes for the same rule, and
§B should say which one Increment 2 actually uses. Measured cost on zod is
nil (0.30 s), so this is a consistency point, not a risk.

### NIT 8. Fix 8's premise is worth re-checking

My harness counts 9 sound diagnostics for zx against ledger 05's 8. Whatever
the cause, the superset test in fix 8 is cheap and worth having. Confirm the
count before writing the expected number into CI.

---

## 4. Per-fix table, Phase 1'

"Site" is where the change lands. "Size" is my estimate after reading the
code, in lines of checker change, excluding tests.

| # | Fix | Site | Kind | Size | Test | Acceptance follows? |
|---|---|---|---|---|---|---|
| 1 | Remove `c.currentNode` gating | `relater.go:1320-1326` gate removed; relation selected at ~20 value-flow and 8 conformance sites; `chooseOverload` at `checker.go:9118` | machinery, the plan's largest Phase 1' item | 150-300, plus the Relater decision in blocker 3 | `liba.d.ts`/`a1.ts`; empty-file baseline; a repeated-run determinism check | Partly. The probe follows. "Resolved once by the caller" is the workable half; the `soundGateAppliesToSymbol` half makes the gate inert. Not 1-3 days. |
| 2 | Narrowing and conditional `extends` keep the ordinary relation | falls out of fix 1: neither path selects the new relation | gate, free once fix 1 lands | 0-20 | `n1.ts`, `c1.ts`, `u2.ts`/`u3.ts` | Yes, and it is fix 1's corollary, not separate work |
| 3 | Recursive and evolving-array fresh exemption | recursive half: already works, cut it. Evolving half: `flow.go` `createFinalArrayType` cannot carry it; needs per-site freshness | machinery (flow), not a scoping fix | 3 lines for the wrong version; unbounded for the right one | the widening evolving-array probe; three of the four cited shapes already pass | No. Three of four accept cases are already green and the fourth is not a scoping correction. Re-scope. |
| 4 | Scope `exactOptionalPropertyTypes` to the target property's declaration | `checker.go:940` forcing, plus the per-property decision | gate plus machinery | 50-150 | knex/mswjs probe | Yes, and it is the best-value item: 142 of 231 diagnostics, 0.41 s on zod, no perf risk |
| 5 | Tuple invariance dispatch | `relater.go:3896`, narrow `!isTupleType(source)` for mutable tuple pairs under `c.sound` | gate, one line | 1-5 | G22's two witnesses; identical-tuple and readonly-tuple must-accepts | **Yes, verified.** Both witnesses caught, must-accepts pass, zod 0.18 to 0.21 s, message quality already good |
| 6 | Cache the invariant table, add the pre-check | `relater.go:1350-1361` and `relater.go:3920` | as written: harmful | as written: 30 | zod 2x budget | **No. Refuted.** Pre-check takes zod from 74 to >180 s; the cache is inside noise. Replace with the reporting-pass failure cache (74 to 8.91 s), which still misses 2x by 52x |
| 6b | *(new)* Method-bivariance perf | `relater.go:1567-1575` | unsolved | unknown | zod 2x budget | **Missing from the plan.** Alone >400 s on zod; the cached-failure lever does not help. This, not fix 6, gates Phase 1' |
| 7 | `Map`/`Set` declared-site invariance | lib overlay plus a variance override path | machinery plus lib | 100-200 | `Map<string,Dog>` probe; zod re-measure | No. It inherits fix 6b's unsolved problem on a heavier type, and zod is a heavy `Map`/`Set` user. Do not schedule before 6b |
| 8 | Forced-option superset test | new CI check, no checker change | test | 30-60 of script | `--sound` versus each forced option | Yes, cheap, and independent of everything else |

---

## 5. Recommendation

**Revise §A.3 Invariant 2, §B.3 and §K.1. Keep everything else.** The plan's
structure is sound and its two invariants are the right two. Invariant 2's
worked example, its recipe and the fix table built on them are refuted by
measurement and must be rewritten. This is not a rework: nine of the plan's
eleven sections are untouched by these findings.

**Exact changes.**

1. §A.3 Invariant 2: replace the array-table diagnosis with the failure-cost
   mechanism, and name method-bivariance removal as the measured dominant
   cost. Keep the 2x criterion as an aspiration; add the measurement
   protocol from finding 6.
2. §K.1 fix 6: delete the mutual-assignability pre-check. Keep the cache as
   hygiene, marked as not the fix. Add the reporting-pass failure cache as
   the first lever, with its measured 8.4x and its cost, which is worse
   messages for every relation, not only sound ones.
3. §K.1: add fix 6b, method-bivariance perf, and make it the gate on Phase 1'
   completion in place of fix 6.
4. §K.1 fix 1: drop the `soundGateAppliesToSymbol` wording, state the
   call-site selection, resolve blocker 3's Relater question in the text, and
   decide the overload-selection question.
5. §B.3: cut the recursive-literal claim, keep the evolving-array case, and
   re-cost it as flow work.
6. §B: state whether the per-property fallback exists, and if so how
   `maybeKeys` and `relationCount` are keyed.
7. §L and §K.6: median of five, a duration floor, an absolute memory ceiling,
   counts as the primary gate.

**Order.** Land value before machinery, and put the two unsolved perf items
behind a flag rather than blocking everything on them.

1. Fix 5, tuple dispatch. One line, verified, free, closes a live crash
   witness. Ship first.
2. Fix 8, superset test. No checker change, catches regressions in
   everything after it.
3. Fix 4, `exactOptionalPropertyTypes` scoping. Largest measured
   false-positive reduction, 142 of 231, no perf risk.
4. Fix 1 plus fix 2, the sixth relation. The real Phase 1' item. Resolve
   blocker 3 in design before writing code.
5. The dogfood harness as a required check, over the four measurable
   projects, counts only.
6. Fix 6 revised and fix 6b, as a research spike with a decision point, not a
   scheduled fix. If neither gate can be brought inside budget, the decision
   is whether array invariance and method-bivariance removal ship behind a
   separate opt-in flag while the rest of `--sound` ships without them. That
   decision belongs in §M.
7. Fix 3 re-scoped, and fix 7 only after 6b.

**Cut.** Fix 6 as written. Fix 3's recursive-literal half. Fix 7 until 6b
resolves.

**Effort.** Fixes 5, 8 and 4 are roughly one week together. Fix 1 plus 2 is
three to four weeks including the Relater question, not the 1-3 days per item
§K.1 estimates. Fixes 6/6b are open-ended; do not put a date on them.

---

## 6. Confidence and unknowns

**High confidence.** The per-gate bisection, the refutation of fix 6, the
8.4x reporting-pass lever, fix 5's correctness and cost, the harness runtime,
and the freshness probe results. All are direct measurements on the dogfood
zod configuration with the shipped gates, re-run uncontended, and the harness
reproduces ledger 05's counts on three of four projects exactly.

**Medium confidence.** The claim that failure cost rather than comparison
count is the general mechanism. It explains all seven data points and the
identity-compare control, but I did not profile, so I am reasoning from
measured contrasts and code structure rather than from a flame graph.

**Unknowns.**

1. **Method bivariance has no measured floor.** I know it exceeds 400 s and
   that the cached-failure lever does not help. I do not know its actual
   runtime or whether any fix exists. This is the single largest open item
   and it is the one the plan does not currently have.
2. **Why the gates are super-additive.** Array invariance alone is 74 s, six
   gates minus methods is 72 s, methods alone is >400 s, and all seven
   together is the ledger's 1386 s. I did not investigate the interaction.
3. **The 6 GB figures are capped**, so I cannot confirm or refute the ledger's
   209 GB, only that memory is the binding constraint.
4. **zx's count is 9 for me and 8 in the ledger.** Unresolved, and it is
   exactly the diagnostic fix 8 is about.
5. **I did not test the sixth relation.** Blocker 3 is a code-reading
   argument about `maybeKeysSet` and `relationCount`, supported by the fix 6
   pre-check measurement as an analogous construction. It is not a direct
   experiment on a real sixth relation.
6. **Machine load.** This box showed 2056 GB of 2211 GB in use from
   concurrent work. I re-ran every load-bearing measurement after finding a
   contaminated first pass, but I cannot rule out residual effects on the
   sub-second numbers.
