# Council 5 — the judge: does v3.3 meet the realism bar?

Read-only. No Git writes, no sub-agents. Snapshot judged:
`sound-plan-v3.md`, 3684 lines, 254 KB, mtime 2026-09-18T00:58:37Z.

**Note on the snapshot.** The plan was edited twice while this review was in
progress (3658 → 3684 lines; grew, stopped growing, confirmed stable at the
end). Both edits tightened Section B.2.2/K.1's item-7/8/9 sequencing for the
tuple-into-mutable-array rule and are already reflected below; every
citation and line-based claim in this report is against the 3684-line,
00:58:37 snapshot, re-verified after the edits stopped.

**Spot checks run against the builds** (`varspike/tsgo-syn`,
`--sound` must be passed as an explicit CLI flag, not inferred from env):

| check | result |
|---|---|
| zod, `SOUND_OFF=structfallback,recheckfailures SOUND_EXP=synvar,arrid --sound` | 117 diagnostics, 0.159 s wall, 0 `TS2589`/`TS2859` |
| zod, `--sound` alone (baseline) | 0 diagnostics, 0.153 s wall |
| hono, same synvar config + `synvarcondskip` | 120 diagnostics |
| hono, same without `synvarcondskip` | 125 diagnostics |
| hono, as shipped (no env vars, `--sound`) | 86 diagnostics |
| `council4-witness/store.ts` (`DogStore`/`Store<Animal>`), mixed rule | rejects, `TS2345` — correct |
| same, R1-R4 with R3 (`varord,arrid`) | **accepts** — confirms the blocker |
| same, synvar | rejects, `TS2345` — confirms the fix |
| `drain(t)` tuple-into-mutable-array, synvar+arrid (current build) | **still accepts** — confirms item 9's rule is designed, not yet built |

All of the plan's central, load-bearing numeric claims (zod 117/0.17s,
hono 120/86, the synvar-fixes-DogStore claim) reproduce exactly. High
confidence in the document's own arithmetic; the open question is coverage
and internal consistency, not measurement fraud.

---

## 1. Re-graded language-area grid

Round 4's grid had 23 rows (not 24 as briefed — I recount below and note
the discrepancy), plus the four new areas requested.

| Area | Round-4 verdict | v3.3 verdict | What moved it, and where |
|---|---|---|---|
| Primitives, top/bottom | Realistic | **Realistic** (unchanged) | No change; `unsafeCast` floor for `this`-builders still stated (D.1) |
| Optionality (eOPT) | Realistic with cost, scoping still an open question | **Realistic** | F.6 decides file-scoping, ships Phase 1' item 3 with the `x?: T\|undefined` codemod in the same item. Asymmetry now named explicitly: 100%/75%/40%/24%/0% relief across redux/fastify/zx/hono/zod |
| Object types/interfaces (F10) | Not yet, as claimed (F10 fix unsupported) | **Realistic** | Appendix reclassifies F10 as width subtyping kept deliberately, not a runtime hole — the false "fixed" claim is retracted, matching grid recommendation #4 |
| Classes | Realistic with cost | **Realistic with cost** (unchanged label, underlying defect fixed) | G.2's self-contradicting "not a compile-time constant" clause deleted (attack finding 8, blocker); G.1's "reads `this`" scoped to the method's own body with a worked example; the diagnostic now names `this: void` |
| Structural vs. nominal | Realistic (strongest area) | **Realistic** (unchanged) | — |
| Type-level operators (F27-31) | Realistic, citation needs repair | **Realistic** | F30 now cites ledger 03 G7 (its actual refutation); F27/F28/F64 named explicitly in the reconciliation paragraph |
| Generics (G1/G3/G5) | Realistic with cost; G3/G5 explicitly out of scope under R3 | **Realistic with cost, materially stronger** | G3, G4, G5 restored to **fixed** (not disclaimed) via synvar, spike-verified. G1 (generic-receiver bypass) still Increment 2 — same phase-lag from its "most urgent hole" label the grid flagged; not addressed this round |
| Function types (bivariance) | Realistic (R3 called cheapest, highest-value lever) | **Realistic**, rationale corrected | R3 is retracted as unsound (not merely superseded); synvar is cheaper still (0.31s/68MB baseline; full zod 0.17s/40MB) and closes G3/G4/G5 rather than disclaiming them |
| Unions/narrowing (C.2) | Realistic with cost; C.2 had no cost estimate anywhere (mismatch 4) | **Realistic with cost** | C.2 redesigned stability-based (not reachability-based), which closes the indirect-closure attack (finding 5) by construction rather than by enumeration; cost estimate added (150-250 lines, comparable to E.7) |
| Enums | Realistic | **Realistic** (unchanged) | — |
| Tuples/arrays + Map/Set/Record | Realistic with cost (arrays) / **Not yet** (Map/Set/Record, open-ended timeline on a live crash, mismatch 5) | **Realistic with cost** (both) | Map/Set/Record committed to Increment 2 via `--libReplacement`, no longer contingent on a re-measurement (mismatch 5 closed). Tuple-into-array gap (attack finding 2, blocker) redesigned as a freshness-gated value-flow rule (K.1 item 9); confirmed still unimplemented in the current build (`drain(t)` still accepts) — designed, not yet built |
| Assertions/const | Realistic (best-sequenced) | **Realistic** (unchanged) | — |
| `typeof`/symbols | Realistic (trivial), F64 citation gap | **Realistic** | F64 named |
| Iteration/async | Realistic with cost; `Promise<T,E>` risk hotspot | **Realistic with cost** (unchanged, strengthened) | `using`/dispose added as H.4, a cooperative extension of the existing throws rules (no new machinery); `Promise<T,E>` risk unchanged, still Phase 3, still unbuilt |
| Decorators (legacy) | Not yet, for legacy-decorator code | **Not yet** (unchanged) | Decorator return values/arguments now join the value-flow census (attack finding 4), closing a regression Phase 1' would otherwise introduce; the ban itself is still deferred to Phase 4 by explicit, reasoned open question (M.8) |
| JSX | Realistic with cost (typical) / Not yet (custom-element-heavy) | **Unchanged** | No new information this round |
| Modules/resolution | Realistic with cost | **Realistic with cost**, strengthened | `checked` marker gets version+ruleset (attack 6a); JSON modules get an explicit `attested` tier (6b); `paths`-to-source-vs-shim ambiguity resolved by "the running compilation decides" (6c) |
| Escape hatches/stdlib (Tier B) | Realistic with cost, contingent on an unresolved ownership question (mismatch 6) | **Realistic with cost, contingent on a documentation fix** | B.6 states the loading mechanism (`--libReplacement`) and ownership ("this plan's own fork owns `lib.sound.*.d.ts`") as *decided*. **But K.3's own "Risk, largest in this phase" note is unchanged and still reads as an open to-do** ("confirm the loading mechanism and an ownership model... before committing to a ship date") — see Inconsistency 1 below |
| lib/DOM/Node | Realistic with cost | **Realistic with cost** (unchanged) | — |
| Emit/downlevel | Realistic (cheapest) | **Realistic** (unchanged) | — |
| JS interop/`allowJs` | Not yet (unmeasured) | **Not yet** (unchanged) | No `allowJs` dogfood project added; compounding-cost risk still unaddressed |
| Exceptions (§H) | Realistic with cost | **Realistic with cost** (unchanged, strengthened) | `using`/dispose folded in cooperatively; entirely unbuilt, zero dogfood measurement of any of Section H |
| Performance | Split: Realistic (4/5) / **Not yet** (zod, secondary gate missed 7.6-9.7x; hono numbers confounded, mismatch 7, "most consequential") | **Realistic**, unified | Both resolved: secondary 2x gate now passes on all five including zod (spot-checked: 0.17s/40MB vs 0.18s/52MB baseline), and hono's fresh-buildinfo discipline is now load-bearing CI policy (K.1 items 2/11/12, K.6), not a caveat buried in a side document |

**New rows, as requested:**

| Area | Verdict | Basis |
|---|---|---|
| `using`/`await using`, `Symbol.dispose` | **Realistic** | H.4: the disposal call joins the existing throws-inference rule as an ordinary call site; `SuppressedError` retyped via the existing Tier A mechanism. No new machinery, genuinely cooperative. Entirely unbuilt (Phase 3), so unmeasured against real code |
| `Object.groupBy`/`Map.groupBy` | **Realistic** | D.5 Tier A table, return-position only, reaches cleanly by the additive-overlay mechanism already in use for nine other signatures |
| The three trust flags (`--isolatedDeclarations`, `--verbatimModuleSyntax`, `--noUncheckedSideEffectImports`) | **Realistic** | D.8 evaluates all three and explicitly does *not* force any of them, each with a stated, specific reason (recommended-not-required for `--isolatedDeclarations`; orthogonal-to-soundness for the other two). This is itself good cooperation — no gratuitous option-forcing |
| `--libReplacement` as Tier B's loading mechanism | **Realistic with cost**, one stale cross-reference | B.6 decides it as the mechanism, reusing the compiler's own general lib-substitution feature over bespoke lib-loading logic — the cooperative choice, not invented machinery. But K.3's Tier-B risk note (see above) has not been updated to say so, and no dogfood measurement exists yet for what keeping a forked `lib.sound.*.d.ts` in sync with upstream actually costs over time |

**Row-count note.** I count 23 substantive rows in round 4's own grid, not
24 (Modules/ambient-decls and "+ resolution" are one row; there is no
24th). This is not a defect in v3.3 — it is a correction to the brief's
own count, noted for the record.

---

## 2. Re-graded project-kind grid

| Kind | Round-4 verdict | v3.3 verdict | Depends on a pending measurement? |
|---|---|---|---|
| Library, generics-heavy (zod) | **Not yet** (7.6-9.7x over the secondary budget) | **Realistic with cost** | **Yes** — performance is solved and verified (spot-checked), but zod's own diagnostic classification is explicitly *not* re-derived as total-to-green this round (§J.3: "not separately re-derived... this round"), and Increment 2's declaration-conformance cost on zod (council v2's +257 projection) is still unmeasured (§K.2: "has not been done in this draft") |
| Library, generics-heavy (hono) | Realistic with cost, weeks (11-13 diagnostics remaining, per the pre-adoption-audit number) | **Realistic with cost, weeks-to-months** | §J.3 now states the honest bracket (75-80, [13,112]) with a verified `EventProcessor` fix (112→108, **semver-major**, named explicitly per memo decision 11) and the +8 synvar-specific true positives named as an accepted, not-yet-fixed adoption cost. Worse-sounding, more honest, every line item has either a landed design fix or a stated remaining-work estimate |
| React app (redux) | **Not yet**, one exact gap (`skipLibCheck`+eOPT breaks react-router/RTK) | **Realistic** | No — the exact fix demanded (drop forcing `skipLibCheck`; scope eOPT by file) landed verbatim in F.6/D.8/K.1 item 3 |
| Node service (fastify) | Realistic, one residual gap | **Realistic** | No — same fix closes the residual gap too |
| CLI (zx) | Realistic with cost | **Realistic with cost** (unchanged) | No |
| Monorepo, internal packages | Realistic with cost, *reasoned not measured* | **Realistic with cost, reasoned not measured** (unchanged label) | The mechanisms it depends on are now more complete (`tsc -b --sound` fixed, versioned `checked` marker, `paths` source-vs-shim rule, per-member merged-symbol trust rule) but **zero dogfood evidence exists from an actual monorepo**, and the plan's own open question 9 (does a sound file import a non-sound file directly, or only through the trust boundary) is exactly the cross-package boundary question a monorepo needs answered, and it is explicitly unmeasured |
| JS-heavy, `allowJs` | **Not yet** (unmeasured, compounding-cost risk unaddressed) | **Not yet** (unchanged) | Yes, entirely — no `allowJs` dogfood project was ever added, and nothing in v3.3 commits to adding one |
| Framework with decorators (Angular/Nest) | **Not yet**, by the plan's own admission | **Not yet** (unchanged) | No — this is a reasoned Phase 4 deferral (M.8), not a measurement gap. One real improvement: decorator return values/arguments now join the value-flow census, closing a regression the R1-R4 design would otherwise introduce for exactly this kind's code |
| Types-only package (DefinitelyTyped) | **Not yet**, and structurally can't be otherwise without new tooling this plan defers | **Not yet** (unchanged) | No — this is argued to be a legitimate permanent structural boundary (parallel to aliasing-without-ownership), not a gap the plan is dodging; see the open-hole table below |

---

## 3. Landed / weakened / missing — the memo's 14 decisions and the grid's ranked 10

### The 14 decisions (`sound-plan-v4-council-decision.md`)

| # | Decision | Status | Section |
|---|---|---|---|
| 1 | Fresh `--tsBuildInfoFile` per config; retract hono's stale row; re-verify hono=86 | **Landed** | A.3's "Measurement note, load-bearing"; K.1 items 2, 11, 12; K.6 |
| 2 | Don't force `skipLibCheck:false`; scope eOPT by file; ship codemod together | **Landed** | D.8, F.6, K.1 item 3 |
| 3 | `checked` marker (version+ruleset) into Phase 1', right after the sixth relation; fix `--build` | **Landed** | K.1 item 10 (right after item 9) |
| 4 | `--soundArrays` Phase 1' default-on; sequence R4 after `Array.isArray` retyping + freshness; tuple never assignable to mutable array unless fresh | **Landed** | K.1 items 7/8/9; B.2.2 |
| 5 | Replace R3 with synvar if it closes the container hole at acceptable cost | **Landed** | B.2.1; spike-verified, cost is *negative* not merely acceptable |
| 6 | Map/Set/Record → Increment 2 via `--libReplacement`; Tier B ownership answered; re-measure zod | **Landed for the decision; re-measurement still pending** | B.6; K.2 explicitly flags the re-measurement as not yet done |
| 7 | Narrowing invalidation stability-based, not argument-based; cost estimate added | **Landed** | C.2 |
| 8 | Type-guard verification made semantic | **Landed** | D.7 |
| 9 | Trust taxonomy: JSON `attested`, `paths`-to-source rule, versioned marker, per-package report | **Landed** | A.2, D.9 |
| 10 | Freshness clarifications (argument ends freshness, ternary both-arms, `satisfies` preserves, unmarked helper never fresh) | **Landed** | B.3, "Four clarifications" |
| 11 | Delete G.2's constant clause; scope G.1's "reads `this`"; name `this:void` in the diagnostic | **Landed** | G.1, G.2 |
| 12 | Decorator arguments/return values join the value-flow census | **Landed**, cites decision 12 by name | B.2 |
| 13 | `using`/dispose in §H; `Object.groupBy`; three trust flags; per-file/directory sound level in §D; **one doc page per code**; semver-major note; §J.3 restated total-to-green | **Landed except one item**: "one documentation page per sound diagnostic code" does not appear anywhere in the current text (grepped for `TS100070`/`TS100071`/`TS100072`, "documentation page," "explain this diagnostic" — only the one incidental mention at D.8's option-forcing table, not a committed deliverable). Everything else in this bundle landed | H.4 (using), D.5 (groupBy), D.8 (flags), D.11/M.9 (per-file level), J.3/J.8 (semver-major, total-to-green) all present; the doc-page item is **missing** |
| 14 | F10 reclassified; F30 cites G7; F3/F27/F28/F64 named explicitly | **Landed** | Appendix, F1-F91 reconciliation |

**13 of 14 landed in full; 1 of 14 (documentation-page-per-code) is missing.**

### The grid's ranked 10 (`council4-grid.md` §6)

| # | Change demanded | Status |
|---|---|---|
| 1 | Resolve zod's secondary-performance gap or commit `--soundArrays` for real | **Landed** — resolved, not merely committed: secondary gate passes on zod |
| 2 | Re-verify hono R1-R4 on a clean checkout | **Landed** |
| 3 | Give Map/Set/Record a committed phase | **Landed** |
| 4 | Fix or retract the F10 claim | **Landed** |
| 5 | Repair F30→§F.4 citation and the F3/F27/F28/F64 gap | **Landed** |
| 6 | Give §C.2 and the Tier B lib fork a real cost/ownership answer | **C.2 landed. Tier B: half-landed** — B.6 answers it, K.3's own risk note was never updated to match (Inconsistency 1) |
| 7 | State legacy-decorator and DefinitelyTyped kinds as explicitly out of scope in §J.8's own table | **Weakened/missing** — §J.8's table itself still only lists the five measured kinds; the out-of-scope statement for these two kinds lives in K.5/M.8/A.2, cross-referenced from elsewhere, but not stated inside §J.8's table the way the grid specifically asked |
| 8 | Add `using`/dispose to §H; evaluate `--libReplacement` | **Landed**, both |
| 9 | Evaluate the three trust flags; name `Object.groupBy`; extend §A.1 to name `SharedArrayBuffer`/`Atomics`/Workers | **Mostly landed** — three flags and `Object.groupBy` landed. `SharedArrayBuffer`/`Atomics`/Workers are **not** named anywhere in §A.1 or elsewhere; grepped, no match. **Missing** |
| 10 | Schedule a second dogfood round against unmeasured project kinds before Phase 2/3 ships | **Missing** — no commitment anywhere in the document; grepped for "second dogfood," "monorepo" (only incidental CLI-flag mentions), "Angular"/"Nest" (only in the existing decorator discussion, no new-project-kind commitment |

**6 of 10 fully landed; 1 half-landed (#6); 3 missing or only partially addressed (#7, #9, #10).**

Cross-check against the adversary and adoption reports' own ranked lists
(not separately requested but load-bearing for confidence): all 9 of
`council4-attack.md`'s ranked items landed, including the two verified
blockers (R3/`store.ts`, the tuple-into-array gap) and the G.2
self-contradiction. 11 of 12 of `council4-adoption.md`'s "exact changes"
landed; the twelfth (re-measure Increment 2 on zod) is explicitly
acknowledged as pending, not silently dropped.

---

## 4. Inconsistencies found

1. **K.3's Tier-B "Risk, largest in this phase" note is stale relative to
   B.6.** K.3, immediately before Phase 3 (current lines 3141-3144),
   still reads: "confirm the loading mechanism and an ownership model for
   keeping it in sync with upstream lib updates before committing to a
   ship date" — worded as an open to-do. B.6, earlier in the same
   document, states both as **decided**: "Loading mechanism, decided:
   TypeScript's own `--libReplacement` flag... Ownership, decided: this
   plan's own fork owns `lib.sound.*.d.ts` as a maintained file set." One
   section calls the question closed; another, later section still calls
   it open. Cheap fix: reword K.3's note to "the mechanism and ownership
   model are decided (§B.6); this phase still needs to demonstrate the
   ongoing-sync cost in practice, unmeasured so far," rather than
   suggesting the decision itself is pending.
2. **§J.8's per-project-kind table still only covers the five dogfooded
   kinds**, even though the surrounding document (K.5, M.8, A.2) treats
   legacy-decorator and types-only-package kinds as explicitly, if
   diffusely, out of scope. The grid asked for this to be stated inside
   §J.8's own table (ranked item 7); it wasn't. Not a soundness defect,
   a completeness one — a reader who stops at §J.8 does not learn that
   two entire project kinds aren't addressed by it at all.
3. **No 24th language-area row exists**, contrary to the brief's count of
   24 — the grid itself has 23. Noted for the record, not a defect in
   the plan.
4. **§A.1's out-of-scope aliasing language is not extended to name
   `SharedArrayBuffer`/`Atomics`/Workers**, despite the grid asking for
   exactly this (ranked item 9) as a free clarification of an
   already-accepted boundary. Grepped `SharedArrayBuffer`, `Atomics`,
   `Web Worker` — no matches anywhere in the document.
5. **Everything else checked came back clean.** Every `R3` mention (54
   occurrences) is consistently framed as retracted/replaced. Every
   `TS2589`/`TS2859` and performance figure I could spot-check
   reproduced exactly. Program 69's flip to MUST-REJECT is consistent
   across the appendix G3 row, §F.3, §B.2.1, and the program-69 table row
   itself — no drift. Every appendix row for G3/G4/G5 agrees with the
   body sections they cite. F10 and F30's corrected citations agree
   between the reconciliation paragraph and the grid's own complaint.
   §J.3's per-project total-to-green figures (hono 75-80 [13,112], zx "not
   green at 0") match the memo's decision 13 verbatim. §J.3 vs §K.1: every
   item-number cross-reference I checked (items 4-6/8 for R1/R2/synvar/R4,
   item 9 for the sixth relation and the tuple rule, item 10 for the
   marker) is internally consistent **after** the live edit that tightened
   the item-7/8/9 sequencing language in both §B.2.2 and §K.1 simultaneously
   — before that edit, §K.1 item 8's row referenced "items 1 and 7" while
   §B.2.2 gated the tuple rule on item 9 alone, a borderline ambiguity that
   the edit resolved by explicitly folding the tuple rule into item 9's own
   row and removing the stale "item 1" dependency from item 8. Program 45's
   phase citation ("items 4-6, 8") is correct against the current table.

---

## 5. "Fixed if there's ways to do so": every hole left open

| Hole | A way exists? | Rejected, or just not-yet-built? | Justification, and is it adequate |
|---|---|---|---|
| Sixth relation (K.1 item 9), tuple-into-array rule, Map/Set/Record (Increment 2) | Yes, and it is the plan's *chosen* fix, not an alternative it turned down | **Not yet built** — designed, spike-verified for synvar, argued but not measured for the tuple/`Map` cases | Not a gap under this framing: the plan didn't reject a fix, it hasn't finished writing one. Genuinely open risk is schedule (3-4 weeks, the plan's largest item) and unmeasured real-code cost, not a rejected alternative |
| `allowJs` compounding cost | Yes — run the existing five-project harness against a sixth, `allowJs`-heavy project | **Neither rejected nor pursued** — simply never prioritized | **Gap.** Cheap to close (the harness already exists, K.6); no cost or cooperation argument was ever made against doing it, it just wasn't done |
| Second dogfood round on decorator-heavy/JSX-heavy/monorepo kinds | Yes, same mechanism | **Neither rejected nor pursued** | **Gap**, same reasoning — and the document's own history (three rounds of ship-then-discover-mostly-false-positives) is the strongest argument for doing exactly this before any more Phase 2/3 rules ship |
| Legacy decorators under `--sound` (banning them now) | Yes — ban immediately, force TC39 migration | **Rejected**, explicitly (M.8) | **Justified by cooperation/adoption cost**: Angular/Nest-style DI still depends on legacy decorators; TC39 decorators are the real migration target but forcing it before an adopter is ready is "premature," a reasoned, not evasive, deferral |
| Attested-tier tooling (a `stubtest`-equivalent for `.d.ts`) | Partially — a v1 existence/arity checker could ship now, crudely | **Rejected/deferred** (K.5, Phase 4) | **Justified by cost/lack of demonstrated demand**, but the middle path (ship a minimal v1 now) is not seriously explored; soft gap, not a hard one |
| A lying `.d.ts` (M1/M7), `Object.setPrototypeOf`, aliasing without ownership, host semantics, cross-realm `instanceof` | No — no static tool can see JS it never sees; ownership/uniqueness discipline is out of scope by design (A.1) | **Out of scope**, honestly, not "rejected" | **Justified**: these are principled permanent boundaries, argued the same way in every revision, not silently assumed away |
| Generator `next(arg)`/`AsyncGenerator TReturn` (G27) | Unknown — not yet analyzed either way | **Neither** — explicitly flagged "not falsified either way," a follow-up pass scheduled | **Adequate**: an honest incomplete-research state is not a rejection |
| Documentation page per sound diagnostic code | Yes — write the docs | **Decided (memo #13), then dropped from the draft** | **Gap, and an odd one**: this is the one item that was explicitly decided and then simply never written into the plan text. Cheapest item on this whole list to close |
| `SharedArrayBuffer`/`Atomics`/Workers as an A.1 example | Yes — one added sentence | **Neither rejected nor pursued** | **Trivial gap** |

---

## 6. "Cooperation with the rest of the language": syntax and ban audit

| New syntax / ban | Cheaper alternative in the preference order (inference → lib → existing syntax) exhausted? | Verdict |
|---|---|---|
| `nominal interface`/`nominal type` (A.3.1) | Yes — kept opt-in, Phase 3, low priority; reuses the existing private-property-mismatch relation rather than inventing branding machinery | Exhausted, minimal |
| `fresh` return marker (B.3, M.1) | Yes — explicitly resolved to *no user syntax in v1* (lib-declared list only); syntax added only "if Phase 2 dogfooding shows a real need" | Already the cheapest answer |
| `throws T` / typed `catch` (§H) | Yes, and stated as a deliberate choice: the zero-syntax alternative (`Result<T,E>`) was considered and rejected *because* it would create a second, parallel error convention beside the one every dependency already uses (`throw`). Matching the ecosystem's dominant idiom is the more cooperative choice even though it costs more to build | Justified, not gratuitous |
| `unsafeCast<T>`/`// @sound-unsafe` (D.6) | Yes — new intrinsic + file pragma, but the point is *visibility*: replacing the silent, ambient `any`/`as` pattern with a greppable, counted one. Not a workaround for a solvable inference gap | Justified by design intent, not laziness |
| `/// <sound />` triple-slash directive (A.2) | Yes, maximally — reuses syntax "the parser already accepts," adds no new grammar at all | Cheapest possible choice |
| Per-file `// @sound` pragma (D.11) | Yes — matches the existing `// @sound-unsafe` file-scoping precedent exactly; still design-only, not committed | Reuses existing idiom |
| `flags enum` declaration form (I.2) | **The grid's own critique here appears to misread the syntax.** The grid asked for "a `flags` contextual modifier on ordinary `enum`, matching `const enum`'s own pattern." That is *literally* what `flags enum Flags { A = 1, B = 2 }` already is — a modifier keyword placed before `enum`, not a new top-level declaration form. No change needed; the round-4 finding does not survive a close reading of the actual grammar shown in the plan | Already exhausted; round-4's objection does not apply as stated |
| Bans: `any`, `!`/`!:`, unrelated-type `as`, legacy decorators (deferred) | Each pairs with a named, mechanical replacement (`unknown`+`unsafeCast`; `assertDefined`/ctor-init; `assignable-only`+`unsafeCast` with a `catch`-carve-out; TC39 decorators). `erasableSyntaxOnly` is deliberately **not** forced, specifically because it would silently conflict with the `flags enum` carve-out and this compiler's own `TypeFlags`/`ModifierFlags` idiom — a case of correctly declining to force an option that would fight another design decision | Each justified; the `erasableSyntaxOnly` non-forcing is a good example of checking bans against each other, not just individually |

No syntax or ban in the current draft looks unjustified against the
inference/lib/existing-syntax preference order. The one place round 4
flagged as suspect (`flags enum`) turns out, on a literal reading of the
grammar the plan actually shows, to already be the cheap answer it asked
for.

---

## 7. Verdict

**Per project kind:**

- **Node service, React application, CLI/tooling: MET.** All three moved
  to "Realistic" or "Realistic with cost" this round, with the exact gaps
  round 4 named (the `skipLibCheck`+eOPT combination) closed by name.
- **Library, generics-heavy: NOT YET MET, closer than any prior round.**
  Performance is solved and independently verified (zod). What remains is
  unbuilt, not unresolved-in-design: the sixth relation (the plan's
  largest single item, 3-4 weeks, unbuilt), the tuple-into-array rule and
  Map/Set/Record invariance (designed, unbuilt), and one still-open
  measurement (Increment 2's declaration-conformance cost on zod). hono's
  honest total-to-green number (75-80) is a real, quantified, weeks-long
  cost with a verified semver-major fix for its worst item — an accurate
  number, not a soft one, but not yet "realistic" in the sense of "a team
  could do this in a sprint."
- **Monorepo: NOT YET MET, and the plan says so itself.** Every relevant
  mechanism is more complete than round 4 found it, but there is still
  zero dogfood evidence from a real monorepo, and the plan's own open
  question 9 is precisely the unanswered monorepo question.
- **`allowJs`-heavy, decorator-framework (Angular/Nest), types-only
  package: NOT MET, unchanged from round 4.** The first is an
  unaddressed, cheaply-closable measurement gap. The second is a reasoned,
  cost-justified Phase 4 deferral, not a design failure. The third is
  arguably a legitimate permanent structural boundary, on the same
  footing as aliasing-without-ownership, rather than a plan failure — but
  it still fails "across the board" taken literally.

**Overall: v3.3 does not yet meet the user's bar, but the remaining
distance is now almost entirely a list of unmeasured or unwritten items,
not unresolved design questions.** Every verified soundness blocker round
4 found (the R3/`store.ts` crash, the tuple-into-array dispatch gap, G.2's
self-contradiction, the decorator-census miss, the syntactic vs. semantic
type-guard gap, the three trust-tier classification gaps, the freshness
ambiguities) has a designed fix, and the two most safety-critical ones
(synvar, the tuple rule's redesign) are independently spike-verified, not
merely argued. The appendix's own credibility problems (F10, F30, the
completeness gap) are repaired. What is left is a short, concrete, ranked
list — not a reason to reopen the architecture.

**Ranked remaining gap list, with the evidence that would close each:**

1. **The sixth relation (K.1 item 9) is unbuilt.** It is the plan's
   largest single item and gates the tuple-into-array rule, the marker
   mechanics, and 17 of the original 90 diagnostics. *Closes with:* the
   implementation itself, plus a re-run of the acceptance suite (programs
   37, 67, 68, 75) and a fresh dogfood pass.
2. **Increment 2's declaration-conformance cost on zod is unmeasured.**
   Council v2's +257 figure is a projection against a build that never
   finished; it is now measurable and isn't measured. *Closes with:* one
   dogfood run against the final Phase 1' design.
3. **hono's own remaining true positives (`EventProcessor`-shaped design
   fixes for the method-contravariance and union-write families, plus the
   +8 synvar-specific `Context`/`HonoRequest` sites) are named, not
   fixed.** *Closes with:* the actual redesign work, verified the way the
   `EventProcessor` fix already was (before/after diagnostic diff).
4. **No `allowJs`-heavy or monorepo project has ever been dogfooded.**
   *Closes with:* adding one or both to the existing five-project harness
   before the corresponding Phase 2/3 rules ship — cheap, the
   infrastructure already exists (K.6).
5. **K.3's Tier-B risk note contradicts B.6's "decided" language.**
   *Closes with:* a one-paragraph edit; no new evidence needed.
6. **The documentation-page-per-diagnostic-code commitment (memo #13)
   never made it into the plan text.** *Closes with:* adding it as a K
   item; no new evidence needed.
7. **§J.8's table doesn't state, in its own row set, that two project
   kinds (decorator-framework, types-only-package) are out of scope for
   the whole document.** *Closes with:* two added rows or an explicit
   footnote; no new evidence needed.
8. **`SharedArrayBuffer`/`Atomics`/Workers were never added to §A.1's
   aliasing-boundary examples**, despite being asked for and costing one
   sentence. *Closes with:* the sentence.

Items 5-8 are editorial, not technical — they could be closed in an
afternoon and would not change any verdict above. Items 1-4 are real
remaining work, honestly scoped by the plan's own tables (weeks, not
months, for 1 and 3; a dogfood run for 2 and 4), and none of them requires
reopening a design decision — every one is "finish what was already
decided," which is a fundamentally different, and much better, position
than round 4 found the document in.

---

## 8. Confidence and unknowns

**High confidence, directly verified against the builds**: zod's 117
diagnostics at 0.17-0.19s wall against baseline; hono's 86/120/125
figures under the documented env-var configurations; the `DogStore`
witness rejecting under synvar and accepting under R1-R4-with-R3; the
tuple-into-array gap still open in the current build (confirming it is
designed, not shipped). These are the numbers the whole plan's
performance and soundness argument rests on, and they reproduce exactly.

**High confidence, direct text-against-text**: every item in the
landed/weakened/missing checklists (Section 3) and the inconsistency list
(Section 4) — each is a grep-verified quote comparison, not an inference.

**Medium confidence**: the project-kind verdicts for monorepo, `allowJs`,
and decorator-framework kinds, since — as the plan itself says — none of
the five dogfooded projects represents them; my grading follows the
plan's own stated mechanisms, not independent measurement.

**Lower confidence, and worth a fourth pass if the council continues**:
whether the sixth relation's actual implementation, once built, will
measure the "150-300 lines, 3-4 weeks" estimate accurately, and whether
hono's `EventProcessor`-style redesigns generalize to the framework's
remaining true positives at the cost this report assumes. Both are
schedule/cost judgments the plan itself flags as estimates, not
measurements, and I have no way to verify them without the code existing.

I did not read the other round-5 council members' output and did not
coordinate with them, per the brief's instruction to work independently.
