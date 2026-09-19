# Decision memo: the user's design revision 2 (S1-S23, 69 sources) versus plan v4.1 (2026-09-18)

Reviews: `.workplace/docs/user-design-review-v2/01-soundness-s16-s23.md`
(every plain-TypeScript premise re-run on tsc 7.0.2 and Node), `02-cost-s16-s23.md`
(census on eleven projects; S1-S15 part measured), `03-coherence-and-v5-outline.md`.
Snapshot of the user's documents: `.workplace/docs/user-design-v2/`. The
source worktree belongs to another session and is untouched. Nothing pushed;
nothing committed.

## Verified facts

- All S16-S23 example premises hold (TDZ crash, `this` under construction,
  interface/class merge, transparent proxy and private fields, `return p`
  versus `return await p`, `finally` abandoning a Promise).
- Sound and feasible as written: S19, S20, S22, S23. S23 is new ground.
- Cost as written versus v4.1, total-to-green: 7,437 versus 880; with the
  reducers below, 1,167. Per rule as written / with reducers: S1-S15 1,878 /
  880 (measured; the unqualified `.d.ts` sentence again), S16 4,136 / 35,
  S17 1,171 / 237, S18 73 / 3, S19 72 / 12, S20 86 / 0, S21 17 / 0, S22 0 / 0,
  S23 4 / 0.
- S16: "require explicit contracts on exports and exported callback types"
  is 2,971 exported functions plus 1,165 callback types; 64.9% of call sites
  resolve into `.d.ts`, so 1,688 of 3,006 exported functions can only be
  written `throws unknown`. The demand-driven library slice is 246 bundled
  plus 884 dependency signatures, not 4,262. Value: 70 casts on catch
  variables and 173 silently throwing exports.
- S17: 153 floating Promises (0.8 per 1000), 28 of them structural
  thenables; "reject unresolved transfers" adds 773 argument and 108
  array-literal transfers; locals-only scope (the user's own initial rule)
  gives 237.
- S18: 24 of 28 findings are `.bind(this)` in one zod constructor; 98 closures
  capture a later binding, 1 calls it early; zero static fields without
  initializer, zero nested `super()`, zero decorated derived constructors;
  12 import-cycle groups over 50 files (one 17-file group in hono's jsx).
- S21: 18 enums, zero computed members, zero reverse lookups, zero bitwise
  operations on members: `Flags<E>` answers no measured demand.
- Revision 2 applied none of v4.1's seven proposed changes; six stay live;
  the S14 example change is withdrawn (the user's example is a real hole at
  a literal call site). The "Still to decide" list was deleted, removing the
  only performance slot. Coverage: 26 of 27 sampled responses adequate;
  #42080 no longer reproduces; ledger 04 M40 is imprecise in the opposite
  direction; two loose tags (#41016, #17253); about 17 of 69 sources are new
  to the team; more than 100 of 171 ledger rows have no source in the
  collection.
- One undefined primitive carries four rules: the "ownership or handling
  contract" in S15, S17, S18, S19. `using`/`await using`, `Array.isArray`
  erasing readonly (M16) and a lying `Symbol.hasInstance` (N3) are absent
  from revision 2.

## Decisions

1. Typed errors are in (the user's revision 2 decision). S16 adopted with
   inference everywhere and `throws unknown` as the default at unannotated
   boundaries; explicit contracts are optional on exports, not required
   (4,136 to 35). The library contract slice (246 + 884 signatures) precedes
   the analyses. Add `using`/`await using` (dispose errors join the throws
   set). State the runtime-profile default inside S16: resource exhaustion
   is excluded unless the profile includes it.
2. S17 adopted with locals-only obligation tracking first (237); unresolved
   transfers are a later phase, not rejected now; cross-reference S3/S15
   for Promise collections; name the `Promise` declaration-merging risk;
   `void p` still counts as unhandled.
3. S18: adopt `this` under construction across all overrides (stricter than
   ledger 01, measured cheap) and static ordering; the closure/TDZ rule is
   scoped to direct calls before declaration in the same module scope, the
   general case (upstream #13320) is a listed assumption; module cycles are
   measure-first (12 groups); decorated nested `super()` stays rejected.
4. S19, S20, S22, S23 adopted as written; S20 validates at publish for
   owned packages (0 consumer diagnostics) and records an assumption for
   external packages, matching the double-resolution check.
5. S21: enum membership validation adopted; the `Flags<E>` domain is the one
   bitflag mechanism (v3.10's `flags enum` syntax dropped), designed and
   unbuilt, zero measured demand.
6. The `.d.ts` sentence keeps v4.1's two reducers (memo v11); measured 1,878
   versus 880 without them.
7. Build steps: split step 5 (library slice, then S16, then S17); split step
   6 into independent items, S20 shipping alone; step 2 sequencing per
   v4.1's evidence.
8. Restore a "Still to decide" list with performance budgets and the
   ownership/handling-contract primitive named once, with its minimal first
   form (locals-only obligations, the fresh-return marker, `checked`
   contracts).
9. The coverage table and the 171-row ledger become one inventory keyed by
   source and ledger ID in v5's appendix; fix #42080 and M40; retag #41016
   and #17253; list the 17 new sources and the ledger rows the collection
   lacks.
10. v4.1's six remaining changes stay in "Changes proposed" with the S14
    withdrawal noted; add: `using`, M16, N3 under S16/S3/S2.

## Final call

Plan v5 on the 23-point spine (`.workplace/docs/sound-plan-v5.md`), S1-S23
text byte-identical to revision 2, v4.1's blocks carried forward, new blocks
for S16-S23 and for the rules that gained text. No push, no commit.
