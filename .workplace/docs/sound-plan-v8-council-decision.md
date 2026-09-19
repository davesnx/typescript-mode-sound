# Decision memo: value-flow relation built and measured (2026-09-18)

Source: scratchpad `spike-sixth.md` (scratch compiler only; repository
untouched). The sixth relation exists: one new file (278 lines) plus small
edits, 17 value-flow call sites converted, every classification site left on
the ordinary relation, diagnostic-identical to the base build when switched
off on all five projects and 45 packages, 0 crashes, 0 capacity diagnostics
outside one named configuration.

## Measured numbers that replace §J.3 (all real re-runs, hono 86/125 checks)

| project | step 0 | codemod | Array.isArray | eOPT scope | sixth relation | + tuple rule | plan said |
|---|---|---|---|---|---|---|---|
| zod | 117 | 46 | 46 | 46 | 43 | 44 | 21 |
| hono | 125 | 102 | 85 | 76 | 56 | 57 | 55 |
| fastify | 3 | 4 | 4 | 1 | 2 | 2 | 1 |
| redux | 19 | 19 | 19 | 19 | 14 | 14 | 1 |
| zx | 13 | 10 | 9 | 9 | 8 | 8 | 3 |

Monorepo: build configs 70 to 60 (0 crash, 0 capacity, wall unchanged);
spec configs 153 to 66 (zod-validator 60 to 0, arktype-validator 11 to 0).
Performance on the five projects: the relation is free or cheaper than
step 0, inside both gates; Increment 2 on top stays inside both.

## Findings that change the design

1. zod's 21 TS2344 constraint diagnostics do not move: they are produced by
   the per-symbol syntactic variance summary, which every relation reads.
   The two-table repair that would move them stops zod compiling (300 s).
   zod's real job is 21 signature changes plus 23 others: three to six
   weeks, the same order as hono, not a week.
2. redux's eOPT relief is 0%, not 100%: scoping keyed on the property
   declaration does not reach a mapped type over an unresolved type
   parameter (mswjs's shape).
3. Argument sites need a second reporting pass over the chosen signature;
   selecting the relation is unreachable there because argument diagnostics
   exist only on the all-candidates-failed path. The pass costs nothing.
4. Increment 2's write-site half: +20 on five projects, 9 true positives, 11
   false positives with one cause: a fresh object literal loses freshness
   inside a function return type or a Promise; the call-site layer cannot
   see a nested property comparison. Freshness must be carried into the
   walk as a per-level flag, which needs the relation-keyed
   maybeKeys/relationCount work the plan deferred.
5. The per-file level as a declaration-tier rule takes hono 57 to 27, not to
   green; a maintainer's `// @sound-off` also means a report-site filter.
   Both are needed.
6. zod-openapi's test configuration regresses from 17.9 s to a timeout
   under the sixth relation: R4's O(1) rejection at classification sites was
   hiding the structural walk on hono's route-type accumulation; four
   variants isolate it. Untried levers: narrow array invariance to element
   types reachable from sound-compiled source; bound the instantiation cap.
7. The tuple-into-array rule found a genuine bug in hono
   (`helper/css/index.ts:155`). hono's Context family is 12 sites under the
   built relation (15 with Increment 2), not 7. The EventProcessor fix
   reproduces (57 to 53).

## Decisions

1. §J.3 carries the measured table above; every (E) mark becomes (M) where
   re-run; zod's row reads 44 and its adoption effort three to six weeks;
   redux reads 14 pending decision 3; hono 57, Context family 12.
2. §B.2 states which gates are relation-gated (array/tuple identity, the
   tuple rule, property invariance) and which are not (syntactic variance,
   union write); adds the argument second-pass mechanism; adds the
   `getVariances` array/tuple branch as a gate; the identity nesting bound
   applies to Increment 2's check too.
3. eOPT scoping follows the property to its origin through mapped-type
   instantiation (the mapped type's source property declaration); spike
   feasibility and measure on redux.
4. Increment 2 prerequisite, un-deferred: relation-keyed maybeKeys and
   relationCount plus a per-level freshness flag carried into the walk;
   spike feasibility; until then Increment 2's write-site half ships only
   with the fresh-return idiom exempted.
5. §D.11 specifies two mechanisms: declaration tier for consumers and a
   report-site filter for the file's own diagnostics.
6. zod-openapi: spike lever one (array invariance only for element types
   reachable from sound-compiled source) on the built relation; if it fails,
   the configuration stays the single named exception.
7. §J.8: library kind is "met within a quarter with the listed tooling",
   not within a week, for both zod and hono; hono additionally "met on day
   one with the per-file level's report-site filter" only after decision 5
   is measured.

## Final call

v3.8 with the measurements; two spikes (decisions 3, 4, 6); round 9 judge.
No commits.
