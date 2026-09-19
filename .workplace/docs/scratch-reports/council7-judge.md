# Council round 7 — final judge on sound-plan-v3.md (v3.6, 5117 lines)

Read-only in the repository. No Git writes, no sub-agents. Full text of v3.6 read
section by section (A through M plus the appendix); all six council decision memos
(v2-v6, plus the v6 addendum) read in full; council5-judge.md, council5-attack.md,
council5-adoption.md read in full; ledger/06-dogfood-round-2.md and perf-arrid.md read
in full; perf-variance.md read for the relevant sections. Two fresh builds run for
task 2, described in §2 below.

---

## 1. The two grids, re-graded against v3.6

### 1a. Language-area grid (27 rows — council5-judge's own count is 23, not the
briefed 24; I add its 4 new rows, for 27; no 24th row exists in either grid, then
or now)

Basis codes: **M** = rests on a fresh measurement (this session's or an earlier
council's build run); **X** = rests on emulation/arithmetic (hand-classification of
diagnostics, a private-copy re-run of only part of the pipeline, or a projected
composition of two measured numbers); **T** = rests on rule text alone, no build
exists that implements the mechanism.

| Area | v3.6 verdict | § | Basis |
|---|---|---|---|
| Primitives, top/bottom | Met | D.1 | T (unchanged; `unsafeCast` floor stated, not measured) |
| Optionality (eOPT) | Met | F.6 | M (per-project relief percentages re-measured post-codemod) |
| Object types/interfaces (F10) | Met | Appendix F10 | T (reclassification is a correctness-of-claim fix, not a build result) |
| Classes | Met with cost | G.1, G.2, C.2 | M for G.2/C.2 witnesses (all runtime-verified); T for G.1's warning-only measurement pass (not yet run) |
| Structural vs. nominal | Met | A.3.1 | T |
| Type-level operators (F27-31) | Met | Appendix | T (citation repair only) |
| Generics (G1/G3/G5) | Met with cost | B.2.1, B.5 | M (synvar spike-verified on all 5 projects + permutation test); G1 (generic-receiver bypass) still **T**, Increment 2, unbuilt |
| Function types (bivariance) | Met | B.2.1 | M (R3 vs. synvar both measured; synvar strictly cheaper and sound) |
| Unions/narrowing (C.2) | Met with cost | C.2 | M for the accessor/`defineProperty` witnesses (runtime-verified); T for the cost estimate (150-250 lines, by analogy to E.7, not built) |
| Enums | Met with cost | I.1, I.2 | T (designed, not built; sequencing risk named) |
| Tuples/arrays + Map/Set/Record | Met with cost | B.2.2, B.6 | M for R4/arridcap/noarrayvar (spike-verified on 45 packages); **T** for Map/Set/Record (Increment 2, no lib overlay exists) |
| Assertions/`const` | Met | D.2 | T |
| `typeof`/symbols | Met | — | T |
| Iteration/async | Met with cost | F.10, H.4 | T (H is entirely Phase 3, unbuilt; `using`/dispose is a text-only extension of an unbuilt mechanism) |
| Decorators (legacy) | Not met (by design, reasoned deferral) | K.5 | M for "costs nothing today" (Nest starter, class-validator dogfooded); the ban itself is T (deferred, not designed) |
| JSX | Met with cost / Not met (custom-element-heavy) | K.5 | T (unchanged since round 4, no new evidence) |
| Modules/resolution | Met with cost | D.9, A.2 | X for the `references`-resolves-to-declared-output finding (measured on one real monorepo, generalized as a rule); M for the specific 3-way zod-openapi→zod-validator probe |
| Escape hatches/stdlib (Tier B) | Met with cost | B.6, D.5 | T (mechanism/ownership decided; sync-cost still unmeasured, explicitly named as such this round) |
| lib/DOM/Node | Met with cost | D.5 | T |
| Emit/downlevel | Met | — | T |
| JS interop/`allowJs` | Met with the `inferred` tier | A.2, D.8 | M (commander/preact dogfooded, before/after counts measured) |
| Exceptions (§H) | Met with cost | H | T — entirely unbuilt, zero dogfood measurement of any of Section H, unchanged since round 5 |
| Performance | Met | A.3, J.9 | M (5 projects + 45-package monorepo, both build and spec configs) |
| `using`/`await using`, `Symbol.dispose` | Met | H.4 | T |
| `Object.groupBy`/`Map.groupBy` | Met | D.5 | T |
| The three evaluated-not-forced trust flags | Met | D.8 | T |
| `--libReplacement` as Tier B's mechanism | Met with cost | B.6 | T |

**What moved since council5-judge's v3.3 grid, specifically:** Classes (G.1/G.2/C.2
attack findings landed — subclass-override scan, `defineProperty` invalidation);
Escape hatches/stdlib (K.3's stale risk note corrected to match B.6); everything else
in this grid is verdict-stable since round 5 — the round-6 work (dogfood 2,
perf-arrid, perf-variance) was concentrated in the project-kind grid and the
performance/adoption numbers, not in opening new language-area ground.

### 1b. Project-kind grid (11 rows, per §J.10's own count — the monorepo's spec-config
row is supplementary, not a 12th project, exactly as the plan itself states)

| Kind | Verdict | §J.10 figures | Basis |
|---|---|---|---|
| zod (library, type-level) | **Borderline, not met** | 117 → 21, 3.3/1000 | M for step 0 and the codemod (46); **X** for item 9's 21 (see §4 below — post-process reclassification, not a re-run) |
| hono (library, generics-heavy, many-file) | **Met with §D.11** (per-file level) | 120 → 50, 1.9/1000 | M for step 0, codemod, `Array.isArray` overlay; **X** for item 9's contribution to 50; **T** for §D.11 itself (Phase 2, design only, not shipped) |
| fastify demo (Node service) | Met | 4 → 1, 0.6/1000 | M |
| redux app (React application) | Met | 13 → 1, 0.7/1000 | M |
| zx (CLI/tooling) | Met | 13 → 3, 1.0/1000 | M |
| `honojs/middleware`, build configs (monorepo) | Met | 71→70→36, 1.9/1000 | M (45 packages, fresh buildinfo, crash-fixed) |
| `honojs/middleware`, spec configs (monorepo, supplementary) | **Met on 44/45; 1 named exception** | 44/45 at 0.92x/0.73x; `zod-openapi` at 20.9x/12.5x | M |
| `commander.js` (JS/JSDoc) | Met (after `inferred` tier) | 202→10, 2.3/1000 | M |
| `preact` (JS/JSDoc) | Met (after `inferred` tier, large pre-existing debt) | 494→474, 47.4/1000 | M |
| `nestjs/typescript-starter` (decorator app) | Met | 1→1, 19.2/1000 | M |
| `class-validator` (decorator library) | Met | 61 (+20 over baseline), 3.5/1000 | M |
| DT `types/semver` (types-only) | Met, trivially | 0→0 | M |

**Reconciling with council5-judge's project-kind grid (round 5, v3.3):** that grid
graded 10 kinds and found 3 NOT MET (library-generics-heavy as a class, monorepo,
`allowJs`, decorator-framework, types-only — 5 of 10 unmet or unmeasured). Dogfood
round 2 closed `allowJs`, decorator-framework, decorator-library, types-only, and the
monorepo outright (all now Met or Met-with-named-exception). The one survivor is the
library-generics-heavy class, still split: hono conditionally met (needs §D.11, which
is unshipped), zod still not met on its own terms.

---

## 2. The hono 120-vs-125 reconciliation (fresh builds, this session)

**Both configurations run**, hono `tsconfig.build.json`, fresh `--tsBuildInfoFile`
each, `GOMEMLIMIT=16GiB`:

| Config | Binary | `SOUND_OFF` | `SOUND_EXP` | Result |
|---|---|---|---|---|
| Required check | `scratchpad/tsgo-sound` (shipped prototype) | — | — | **86**, rc=2, 0.42s — matches ledger 05/§A.3 exactly |
| "Without `synvarcondskip`" | `scratchpad/varspike/tsgo-syn` | `structfallback,recheckfailures` | `synvar,arrid` | **125**, rc=2 |
| "With `synvarcondskip`" | `scratchpad/varspike/tsgo-syn` | `structfallback,recheckfailures` | `synvar,arrid,synvarcondskip` | **120**, rc=2 |

**The five differing diagnostics** (present in the 125-set, absent from the 120-set;
no diagnostic runs the other way — the 120-set is a strict subset):

| # | File | Line | Col | Code |
|---|---|---|---|---|
| 1 | `src/context.ts` | 795 | 34 | TS2345 |
| 2 | `src/helper/websocket/index.ts` | 122 | 43 | TS2345 |
| 3 | `src/helper/websocket/index.ts` | 123 | 38 | TS2345 |
| 4 | `src/validator/validator.ts` | 158 | 27 | TS2345 |
| 5 | `src/validator/validator.ts` | 73 | 7 | TS2344 |

All five are in the `Context`/`Hono`/`HonoRequest`/`Validator` generic family; `validator.ts:73`
is a mapped type with a `K extends 'json' ? ... : ...` conditional inside it — exactly
the shape `synvarcondskip` mis-measures.

**Root cause, identified.** `synvarcondskip` is the flag council5-attack's own §2.1
found unsound (it treats a conditional type's check/`extends` clause as "not an
occurrence," which accepts a program that throws at runtime — the `Gate<T>` witness).
v3.6's own §B.2.1 table (line 803) already states the *correction*: "the check and
`extends` clauses are occurrences at **invariant** polarity... corrected this round,
council v5's own blocker; **the reference build's own default already does this**."
That sentence is exactly the "without `synvarcondskip`" configuration — 125. The
"120" figure that §A.3, §J.2, §J.3, §J.8, the K.1 table (items 6 and 8), and §M
question 9 all still cite as hono's headline Phase 1' number was measured, per
`perf-variance.md` §2's own stated equivalence ("synvar = `SOUND_EXP=synvar,arrid,
synvarcondskip`"), **under the now-forbidden flag** — before council5-attack found it
unsound and before §B.2.1 was corrected to the safe default.

**Which number the plan should carry: 125, not 120.** The plan's own §B.2.1 already
says the safe, invariant behavior is what "the reference build's own default already
does" — that default is 125, not 120. Every citation of 120 in v3.6 is stale by
exactly the amount `synvarcondskip` was worth before it was banned, and the document's
own §J.10 note ("this spike's own 125 disagrees with the 120... left as an open
reconciliation item... has not re-derived the 5-diagnostic difference's own
composition") is answered directly by this measurement: the composition is these five
sites, and the cause is the retracted flag, not "several rounds of independent
measurement," as the plan speculates.

**What this does not resolve.** The plan's total-to-green pipeline for hono (120 →
97 → 80 → 70 → 50 in §J.3) starts from the stale 120. These five diagnostics
(Context/Hono/HonoRequest/Validator, method-parameter contravariance shapes) are not
eOPT, not `Array.isArray`, and not obviously touched by the codemod — on the balance
of what each fix targets, they most likely survive to the end of the pipeline, which
would put hono's true total-to-green at **55, not 50**. I did not re-run the full
pipeline with `synvarcondskip` off to confirm this — that would need private copies of
each Phase 1' emulation re-run against the corrected 125 baseline, which this session's
scope did not include. Flagged as the next thing to check, not asserted as measured.

---

## 3. Six-memo landed/weakened/missing checklist

v2 and v3's decisions (architecture, trust tiers, freshness-as-alias-count, sixth
relation, purity/no-asymptotic-change invariants) are load-bearing throughout v3.6 and
were re-validated by every later round; I did not find any v2/v3 decision reversed or
dropped. v4, v5, and the v6 addendum are the ones with open items worth tracking
individually.

| Memo | Decision | Status | § |
|---|---|---|---|
| v4 #1-13 | (13 of 14 landed per council5-judge's own audit, reverified) | **Landed** | as council5-judge documented |
| v4 #13 (doc page per code) | was missing at v3.3 | **Landed this round** — K.1 now states it as an explicit Phase 1' deliverable | K.1 |
| v5 #1 | Conditional-type occurrence invariant; `acc-producer` struck | **Landed** | B.2.1, L#76a |
| v5 #2 | C.2 accessor exclusion + `defineProperty` invalidation | **Landed** | C.2 |
| v5 #3 | G.1 reuses G.2's subclass-override scan | **Landed** | G.1 |
| v5 #4 | Type assertions named as classification until D.2 ships | **Landed** | B.2 |
| v5 #5 | `#req` explanation replaced; `UnsafeVariance<T>` introduced | **Landed** | A.3, D.12 |
| v5 #6 | B.4 self-contradiction fixed; +257 replaced by measured 0 | **Landed** | B.4, K.2 |
| v5 #7 | §J restated as measured total-to-green pipeline | **Landed** | J.3 (see §2 above for the one number that did not get re-derived) |
| v5 #8 | K.1 item ordering (checked marker after item 9); array default-on lever restored | **Landed** | K.1 items 8, 10 |
| v5 #9 | K.3 stale note fixed; J.8 gets decorator/types-only rows; A.1 gets `SharedArrayBuffer` example | **Landed, all three** | K.3, J.8, A.1 |
| v5 #10 | Second dogfood round | **Landed** | ledger 06, §J.10 |
| v5 #11 | `unsafeCast` provenance; A.3 merged-symbol over 5 tiers; D.11 import boundary decided | **Landed, all three** | D.6, A.3, D.11 |
| v6 decisions 1-7 | R4 recursion-safe; performance gate extended to 45 packages; `inferred` tier; `any[]` target semantics; `checked` marker priority; superset key fix; realism re-stated per kind | **Landed, all seven** | B.2.2, J.9, A.2, B.2.2, D.9, K.1 item 2, J.10 |
| v6 addendum: `any[]` target acceptance **withdrawn** | Round-5 memo's own decision 4 reversed after measurement (692x regression) | **Landed as a withdrawal** — §B.2.2 states FP-3 as "Open, decision withdrawn," not silently dropped | B.2.2, appendix FP-3 |

**Net: every one of the ~35 individually-trackable decisions across six memos landed
in v3.6.** This is a materially cleaner outcome than round 5 found for round 4 (13/14),
and than council5-adoption found for council4-adoption's own 12 (10/12 full,
2 weaker). No decision from any memo is missing in v3.6.

---

## 4. Consistency sweep

Checked: every `R3` mention (54+ occurrences, all correctly framed as
retracted/historical); `pending` (all legitimate — generator `TReturn`, `zod-openapi`,
none stale); `unmeasurable` (2 occurrences, both correctly describing v3.1's historical
state, not current); `+257` (3 occurrences, all correctly marked superseded by the
measured 0); `0.4 per 1000` (1 occurrence, explicitly flagged as "not met... 3.5x
that"); `75-80` (2 occurrences, both explicitly "retired this round"); `skipLibCheck:
false forced` (consistently retracted everywhere: D.8, K.1 item 3, J.8, appendix M5);
`checkJs forced` (consistently retracted, replaced by the `inferred` tier everywhere);
`any[] accepts` / FP-3 (consistently "open, decision withdrawn" in B.2.2, J.10, and the
appendix); `#req` (2 occurrences, both correctly stating it is *not* the channel); K.1
item cross-references (item 6=synvar, 7=Array.isArray+freshness, 8=R4, 9=sixth
relation, 10=checked marker, 11=narrowing, 12=harness — every cross-reference I
checked resolves consistently, no stray item numbers).

Two findings, both real, one already covered:

1. **Hono 120 vs. 125 (§2 above) — the plan's own headline adoption number is stale.**
   Every citation of "120" (§A.3's table, §J.2, §J.3's total-to-green table, §J.8,
   K.1 items 6/8, §M question 9, and the arridfix five-project table's own footnote
   comparing itself to 120) inherited a number measured under a flag the plan itself
   now calls unsound and forbidden. This is the single largest unresolved arithmetic
   error in the document.
2. **§J.3's "bold means measured by an actual re-run against a private copy" legend
   overstates item 9's own evidentiary basis.** Council5-adoption's own method note —
   the source of these numbers — states plainly that steps (b)/(c)/(d) are private-copy
   re-runs but step (e) (item 9, the sixth relation) is a "post-process drop, each
   diagnostic traced to its target declaration by hand." K.1's own effort estimate for
   item 9 ("three to four weeks... once the Relater questions in Section B.2 are
   resolved in design first") independently confirms item 9 has no working compiler
   implementation anywhere in this project. So the 21 (zod) and 50 (hono) figures that
   §J.3 bolds and calls "measured, not projected" for the item-9 column are hand
   classification against the plan's own rule text, not a compiler re-run — the same
   category of evidence as §J.3's own "plain" (post-process) entries, mislabeled bold.
   This does not mean the numbers are wrong (the classification logic — "a `TS2344`
   generic-constraint check is always routed to the ordinary relation" — is simple and
   directly traceable to §B.2's own table) but the document's claim about how it knows
   this is imprecise, and it is exactly the kind of self-overclaim the plan's own
   Verification discipline (§A.3, §K.6) is built to catch elsewhere.

Appendix rows for G3/G4/G5/F10/F30/N45/M55 all agree with the body sections they cite
(re-verified directly against the source text, not merely against council5-judge's
prior check). The ledger-06 table's own monorepo row (71/36/1.9, "met, after the crash
is fixed") matches §J.10's own monorepo row exactly, including the 71→70 crash-fix
correction stated in both places.

---

## 5. Open-hole audit

| Hole | Justification in v3.6 | Judgment |
|---|---|---|
| Aliasing without ownership (`readonly` doesn't stop a live alias) | §A.1: permanent boundary, needs a Rust/Pony-scale ownership discipline | **Justified by cooperation** — this is not a TypeScript-shaped fix; no incremental phase closes it |
| Lying `.d.ts` beyond attestation | §A.2: `attested` tier checks arity/existence only, return types unverified, matches `mypy stubtest`'s own documented limit | **Justified by cost** — the only stronger tool (real behavioral verification of a `.d.ts` against its JS) doesn't exist in this ecosystem and isn't this project's to build |
| Host semantics (`setTimeout`, DOM-on-Node) | §D.5: named, opaque-typed (`TimerHandle`), not eliminated | **Justified** — a type system cannot know what host it will run on; opaque-typing is the honest answer |
| Cross-realm identity (`instanceof` across iframe/worker) | Ledger 02 N4: a JS runtime fact | **Justified** — not a type-system defect, `Array.isArray` is recommended as the cooperative fix where one exists |
| Reflective redefinition and `Proxy` | §A.1, named beside `Proxy` this round; §C.2's fix closes the narrowing *symptom* only | **Justified, and correctly scoped** — the plan is explicit that it closes one symptom, not the underlying capability, which needs the same ownership discipline as aliasing |
| Generator `next(arg)`/`AsyncGenerator TReturn` | §F.10, §M q.: "not falsified either way," a follow-up pass scheduled | **Adequate** — an honest incomplete-research state, not a rejection or a silent gap |
| Per-branch overload soundness | §A.1, §F.8: Microsoft's own permanent "Design Limitation" #47939; a cheap partial mitigation (unified return-type check) ships instead | **Justified** — full fix needs flow-sensitive, per-branch checking judged too expensive; the partial mitigation is named as partial, not oversold |
| Legacy decorators | §K.5: Phase 4, deferred until a real adopter is ready; measured this round to cost nothing today (Nest starter, class-validator dogfooded clean) | **Justified by cooperation** — TC39 decorators are the real target; forcing migration before an adopter needs it is reasoned, not evasive |
| `zod-openapi`'s test config (one package of 45) | §K.1, §J.9, §M q.10: work-cap failure (`instantiationCount >= 5,000,000`), every relater-level fix tried and refuted, the one fix that works costs 519 diagnostics elsewhere and is rejected | **Justified as a named, scoped, still-researched exception** — two untried options are named for a future attempt; this is not a design gap, it's an unfinished research item honestly bounded |
| Increment 2's value-flow half (mutable property invariant at a write site) | §K.2: "has no implementation in any build measured here and stays genuinely unmeasured" — stated plainly, not hidden | **Gap, honestly named.** This is Increment 2's own headline mechanism (the `{value: string\|number}` hole one phase up) and it has zero measured cost anywhere. Declaration-conformance's 0 measured cost does *not* stand in for this |
| hono's Context family / `UnsafeVariance<T>` | §D.12: new, named, counted, audited escape for exactly the case `out` cannot cover; 7 of hono's 50 remaining diagnostics are this shape | **Justified** — the escape is narrower than `unsafeCast` (per-occurrence, not per-file), checked at the type signature itself (visible, not hidden in a function body), and only introduced after `in`/`out` was shown structurally incapable of the job |
| FP-3, precise array into `any[]` target | §B.2.2, appendix: "Open, decision withdrawn" — an earlier round's acceptance was measured at a 692x regression and reversed | **Justified reversal, honestly tracked** — the withdrawal is stated as a withdrawal, with the old idea kept alive as a candidate for a cheaper future fix, not silently dropped |
| The polymorphic-`this` any floor | §D.1: possibly permanent, named for schema/query/fluent-builder libraries; 5 of zod's 21 remaining diagnostics are this shape | **Justified, stated as possibly permanent rather than oversold as fixable** |
| Types-only packages | §J.8, §J.10: `--sound` is a complete no-op, confirmed by measurement (declarations-only + a 421-line type-test program in both directions) | **Not a hole at all** — correctly classified as trivially met, not a gap dressed up as a success |
| §D.11's own asymmetry (per-file level helps hono, not zod) | §D.11: measured and stated explicitly this round, with the recommendation that zod needs a different, finer (per-declaration) lever | **Honestly scoped**, but the finer lever for zod-shaped libraries is itself unbuilt and undesigned beyond a one-sentence pointer — this is the softest of the "adequate" entries above |

---

## 6. Cooperation audit — every new syntax and every ban

| Item | Cheaper alternative exhausted? | Verdict |
|---|---|---|
| `nominal interface`/`nominal type` | Yes — opt-in, reuses the existing private-property-mismatch relation | Exhausted |
| `fresh` return marker | Yes — explicitly *no user syntax in v1*; lib-declared list only, syntax added only if later dogfooding shows real need | Already the cheapest answer |
| `throws T` / typed `catch` | Yes, and argued explicitly: `Result<T,E>` was considered and rejected because it would create a second, parallel error convention beside the one every dependency (`throw`) already uses — matching the ecosystem is the cooperative choice even though it costs more to build | Justified, not gratuitous |
| `flags enum` | Yes — council5-judge found round 4's own objection ("needs a new declaration form") misread the grammar; it's a modifier keyword on ordinary `enum`, matching `const enum`'s own precedent, already the cheap form asked for | Already exhausted |
| `unsafeCast<T>` / `// @sound-unsafe` | Yes — the intrinsic replaces a silent, ambient `any`/`as` pattern with a greppable, counted one; provenance now propagates transitively through wrapper functions (`crosses-unsafe-boundary`), closing council5-attack's own finding | Justified by design intent (visibility), not laziness |
| `UnsafeVariance<T>` | Yes — introduced only after `in`/`out` was shown structurally incapable (rejected `TS2636` on a genuinely contravariant occurrence); narrower than `unsafeCast` (per-occurrence, visible in the signature itself, no file pragma needed) | Cheaper alternative genuinely exhausted first |
| `/// <sound />` triple-slash directive | Yes, maximally — reuses syntax "the parser already accepts," adds no new grammar | Cheapest possible choice |
| Per-file `// @sound` pragma (§D.11) | Yes — matches the existing `// @sound-unsafe` file-scoping precedent exactly; still design-only | Reuses existing idiom |
| `sound` exports condition | Yes — resolves through the compiler's existing `customConditions` mechanism today, no new resolver logic | Cheapest possible choice |
| Bans: `any`→`unknown`, `!`/`!:`→`assertDefined`/ctor-init, unrelated-type `as`, legacy decorators (deferred) | Each pairs with a named, mechanical replacement; `erasableSyntaxOnly` is deliberately **not** forced because it would silently conflict with the `flags enum` carve-out and this compiler's own `TypeFlags`/`ModifierFlags` idiom | Each justified; the `erasableSyntaxOnly` non-forcing is a good example of checking bans against each other |
| `--libReplacement` for Tier B | Yes — reuses the compiler's own general lib-substitution feature rather than inventing bespoke lib-loading logic | Cooperative choice, not invented machinery |

No syntax addition or ban in v3.6 skips a cheaper alternative. The one item round 4
flagged as suspect (`flags enum`) was a misreading, corrected by round 5. `UnsafeVariance<T>`
is the newest addition and is the best-argued of the set: it exists only because the
plan tried the existing mechanism (`in`/`out`) first, found it structurally could not
express the case, and only then added new surface — narrower and more visible than the
escape it could have reused (`unsafeCast`) instead.

---

## 7. Verdict

**Per project kind:** Node service, React application, CLI/tooling, the monorepo (both
configurations), both JS/JSDoc projects, the decorator app, the decorator library, and
the types-only package are all **met**, on measured evidence, not argument. The
generics-heavy library kind is **met with a named condition** for hono (the per-file
level, itself still unshipped) and **not met** for zod (per-file granularity does not
help a library whose type surface concentrates in one file; the residue is a possibly
permanent `unsafeCast` floor plus three semver-major exported-constraint fixes).

**Is sound mode, as designed in v3.6, realistic across the board in TypeScript?**
Not yet, but for a shorter and more concrete list of reasons than any prior round, and
every item on that list is unfinished work, not an unresolved design question or a
rejected fix:

1. **The sixth relation (K.1 item 9) has no working compiler implementation anywhere
   in this project.** It gates the tuple-into-array rule, the `checked` marker, and the
   single largest diagnostic-count reduction in the whole plan (zod 46→21, hono
   70→50) — and those reduction numbers are hand-classified against rule text, not
   re-run against a build, a fact the plan's own J.3 table mislabels as "measured."
   *Closes with:* the actual implementation, plus a re-run of programs 37, 67, 68, 75,
   and a fresh dogfood pass against the real thing.
2. **Hono's own headline number is off by 5, in the wrong direction, because of a
   flag the plan itself has banned.** 125, not 120, is the number consistent with
   v3.6's own corrected §B.2.1 rule; every downstream citation (§A.3, §J.2, §J.3, §J.8,
   K.1 items 6/8, §M q.9) still carries 120, and the total-to-green pipeline's own
   endpoint (50) has not been re-derived from the corrected start. *Closes with:*
   re-running the Phase 1' pipeline from 125 and re-publishing every downstream figure.
3. **Increment 2's value-flow half — the actual `{value: string|number}` headline
   hole one phase up — has zero measured cost anywhere.** The 0-measured
   declaration-conformance number the plan cites is a different, narrower question
   (heritage-clause narrowing) and does not stand in for it. *Closes with:* a build
   that implements mutable-property invariance at a write site, dogfooded on the same
   five-plus-monorepo corpus.
4. **hono's Context/Hono/HonoRequest family (7 of its remaining 50) has no Phase 1'
   fix that is not a cast or the new, itself-unaudited `UnsafeVariance<T>` escape.**
   The semver-major reshaping that would remove them the way the verified
   `EventProcessor` fix did has not been written or measured. *Closes with:* the actual
   redesign, verified the same before/after way.
5. **`zod-openapi`'s one test configuration remains outside the performance budget**,
   with two untried mitigations named but not attempted. *Closes with:* either
   mitigation's own measurement, or a formal, dated deferral to a later phase.
6. **§D.11 (the per-file level) is design-only and gates the entire verdict for the
   hardest project kind (hono).** Without it, hono is not met at all for Phase 1'; with
   it, hono is met — but the lever itself does not exist yet. *Closes with:* shipping
   it and measuring it against a real partially-migrated codebase, the entry criterion
   the plan itself already states but has not met.

None of these six is a rejected alternative or an unresolved architectural question —
every one of the roughly 35 decisions across six council rounds that could be checked
against the text landed. What remains is implementation and re-measurement: build the
sixth relation, re-run the pipeline from the corrected hono baseline, measure
Increment 2's actual write-site rule, finish the Context-family redesign, close or
formally defer the one remaining performance exception, and ship the per-file level.
That is a materially different, and shorter, list than round 5 left (which still had
two live soundness blockers in the text itself, both now fixed) or round 4 left (which
had an unsound performance fix shipping as the headline mechanism). The architecture
has not needed to change in three rounds; every fix found has been a correction within
it, not a reason to reopen it.

**Confidence and unknowns.** High confidence, directly reproduced this session: the
86/120/125 hono figures under their exact documented configurations, the five
diagnostics that separate 120 from 125, and every text-against-text consistency claim
in §4 (grep-verified quote comparisons, not inferences). High confidence, inherited
from council5-attack/adoption's own direct-verification work and re-checked against
the current text: every landed/weakened/missing item in §3, the open-hole
justifications in §5, and the cooperation audit in §6. Medium confidence: whether the
five hono diagnostics in §2 actually survive to the end of the total-to-green pipeline
(55 vs. 50) — this is inference from what each Phase 1' fix targets, not a re-run.
Lower confidence, and the largest remaining unknown: whether the sixth relation's real
implementation, once built, will reproduce the hand-classified 21/50 figures exactly,
or whether the classification missed a site — this is exactly the failure mode
(a shipped gate passing its own test suite while missing real-code cases) the plan's
own dogfood discipline exists to catch, and it has not yet been applied to item 9
itself.
