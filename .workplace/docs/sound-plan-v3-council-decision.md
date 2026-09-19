# Council decision: sound plan v3 review (2026-09-17)

Reviewers: completeness/soundness, implementability/performance (bisected
the gates on zod), realism/adoption (reproduced the dogfood counts from raw
output), plus a separate profiled root-cause of the zod blowup. Reports:
scratchpad `council3-soundness.md`, `council3-impl.md`, `council3-realism.md`,
`perf-zod.md`.

## Recommendation

Keep v3's structure, its two invariants, the trust tiers, the mechanism
ordering and the appendix. Revise §A.3 Invariant 2, §B.3 freshness, §B/§K.1
(sixth relation, Phase 1' fixes), §D/§H (sequencing and stated rejections),
and the nits. No architecture change.

## Verified facts that change the plan

- Performance. Two gates carry the cost: method contravariance (dominant,
  more than 400 s alone) and array invariance (about 33 to 74 s alone); the
  other seven together cost under one second. The amplifier is the
  invariance error-elaboration fallback at `relater.go:3363-3374`, written
  when invariance was rare, which forces a full structural re-comparison on
  every failed invariant type argument and renders both type names at every
  level (83% of live heap). Suppressing that branch: 9.2 s and 3.97 GB with
  all gates live; the four other projects are unchanged. Reusing cached
  failures on the reporting pass gives a similar 8.4x. Neither reaches 2x:
  the residual is real failure cost on recursive generics. v3's diagnosis
  (uncached variance table) and its fix 6 (mutual-assignability pre-check
  via a fresh Relater) are refuted: the cache is noise, the pre-check makes
  zod worse. `c.currentNode`, variance probing, conditional instantiation and
  `exactOptionalPropertyTypes` are ruled out as causes.
- Freshness as written is unsound: spread and `.map()`/`.filter()`/`.slice()`
  are shallow copies; nested containers stay aliased. Witnesses crash.
  Three of the four "false positive" shapes §B.3 targets already pass; only
  evolving-array widening fails, and it cannot be fixed by flagging
  `createFinalArrayType` (results are interned per element type).
- The trust tier of a symbol merged across a `.d.ts` and a sound file is
  undefined; the shipped helper picks one declaration, order-dependent.
- A sixth relation with a per-property fallback is unsafe with the current
  Relater: `maybeKeysSet` and `relationCount` are keyed without the relation.
- Fix 1 as worded is self-contradictory: `globalArrayType` is declared in
  `lib.es5.d.ts`, so keying the array gate on that symbol makes it inert.
  Only call-site selection works; argument checking already takes a relation
  parameter (`checker.go:9447`); about 20 of 41 assignability call sites are
  value flow, 8 conformance, 13 classification.
- Default values in binding patterns and parameters are a value-flow site v3
  omits (`checkVariableLikeDeclaration`/`checkDeclarationInitializer`).
- The tuple dispatch fix (`relater.go:3896`) is one line, verified, free.
- Wall time under the shipped gates varies 5x run to run because the
  `c.currentNode` gating interacts with the checker pool; counts are
  deterministic. The 2x criterion is not measurable until fix 1 lands.
- As dependencies, React, Node types, lodash, zod, express and hono all pass
  once the trust boundary keys on the target declaration. As projects, hono
  needs weeks; zod's fluent builder idiom (`... as any`, 68 sites in one
  file) may be a permanent `unsafeCast` floor.
- hono's `html.ts:82` false positive has a sound-declared target, so its
  removal depends on freshness, not the trust boundary.

## Decisions

1. §A.3 Invariant 2: rewrite the diagnosis as failure cost plus the
   elaboration amplifier; name method contravariance as dominant. Criterion:
   no TS2589/TS2859 under `--sound` absent at baseline (primary, cheap); time
   and memory within 2x on the four projects that compile clean under sound,
   median of five with a 0.3 s floor and an absolute memory ceiling; counts
   are the CI gate. zod is a research spike with a decision point, not a
   dated fix.
2. Phase 1' performance item replaces fix 6: bound the elaboration fallback
   (skip it when the failing type-argument comparison is invariant under
   sound, and report the two argument types with a dedicated message), reuse
   cached failures on the reporting pass, memoize the variance table as
   hygiene. §M gains the question: if method contravariance and array
   invariance cannot be brought inside budget on zod-class libraries, do
   they ship behind a sub-flag while the rest of `--sound` ships?
3. §B.3 freshness: state the rule as an alias-count test, per level. A
   container literal is fresh; a property of a fresh literal may be widened
   only if its value is itself a fresh literal or of an immutable type;
   spread results and `.map()`-style results are fresh containers with
   non-fresh contents. Cut the recursive-literal claim; keep evolving arrays
   as flow work, re-costed. Add a verification rule for any `fresh` return
   marker (the returned expression must be a fresh literal or a fresh call).
4. §B sixth relation: call-site selection by the target declaration's file,
   applied at the about 20 value-flow sites including default values; no
   per-property fallback unless `maybeKeysSet` and `relationCount` are keyed
   by relation (state which). Overload resolution selects candidates with the
   ordinary relation and checks the chosen signature under the sound
   relation. Fix 1 rewritten accordingly.
5. Trust tier of a merged symbol: per member, by the member's own
   declaration file; for whole-type gates the call-site selection decides.
   State it and add a file-order permutation test (diagnostics must not
   change when source files are reordered) as the structural check for
   Invariant 1.
6. Sequencing: inference improvements (the 27% inference-gap casts) land and
   are re-measured before the `as` restriction; detached `this` gets a
   measurement gate before Phase 2 entry; `exactOptionalPropertyTypes`
   scoping, the superset test and the tuple fix ship first (about one week).
7. State explicitly: why `Result<T, E>` was rejected as the primary error
   mechanism (§H) and the possibly permanent `any` floor for polymorphic
   `this` builders (§D.1, §J). Unify the freshness and narrowing escape
   analyses as a Phase 2 design item.
8. Nits: fix the §F.8 cross-reference to §A.1; show the C7 reasoning;
   recommend `Array.isArray` over `instanceof Array` for cross-realm; check
   the union-write gate is scoped to value flow; re-check the zx 8-vs-9
   count behind fix 8.

## Final call

One revision pass (v3.1), then the loop continues: the next council judges
"realistic across the board" against the revised realism section and the
performance decision point. No commits.
