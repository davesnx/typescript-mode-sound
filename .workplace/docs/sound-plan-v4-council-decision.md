# Council decision: sound plan v3.2 review, round 4 (2026-09-17)

Reviewers: realism grid (24 language areas, 8 project kinds, 100+ appendix
rows checked), adversary (witness programs against every new rule),
adoption (R1-R4 build run on all five projects with the concrete code a
maintainer or team writes). Reports: scratchpad `council4-grid.md`,
`council4-attack.md`, `council4-adoption.md`. A follow-up spike
(`perf-variance.md`, pending) decides the variance rule.

## Verdict

Not yet realistic across the board. Realistic today for a Node service and
a CLI. Not yet for a React application (the forced option set breaks
dependencies inside `node_modules`) or for a library (array invariance
lands before its own fixes; the library's reward arrives two phases after
its cost). Two runtime-crashing holes survive the R1-R4 design. All of this
is fixable within the current architecture; no rework.

## Verified facts that change the plan

- Measurement hazard: the scratch build's gate switches are not in the
  incremental build fingerprint, so composite projects replayed stale
  diagnostics. Corrected hono numbers: as shipped 86 (matches the dogfood
  ledger), R1-R4 112, method gate 4 true positives, array gate plus R4 50.
  The claim that the method gate finds nothing on applications is retracted.
- `skipLibCheck: false` plus unscoped `exactOptionalPropertyTypes` produce
  13 diagnostics inside react-router and Redux Toolkit that no local edit
  can fix. Trust-boundary scoping of `exactOptionalPropertyTypes` helps
  applications (6 of 6 on redux) and not libraries (0 of 83 on zod), because
  a library owns its declarations.
- One codemod, widening `x?: T` to `x?: T | undefined`, takes zod from 117
  to 46 diagnostics and to 19 with array identity off, at baseline speed.
- A `--sound --declaration` build emits no marker, and the shipped gate
  treats any non-`.d.ts` file as sound; the cross-package array true
  positive caught today by accident is lost by the sixth relation and only
  restored in Phase 3 as planned.
- R3's exclusion is not well defined: `class DogStore extends Store<Dog> {}`
  widened to `Store<Animal>` and written through crashes under R3 and under
  full R1-R4. The syntactic declaration-site variance spike decides the
  replacement.
- A tuple flowing into a mutable `Array<T>` parameter bypasses array
  invariance in both the shipped gate and R4 (`pop` empties the tuple).
- G.2's "not a compile-time constant" clause exempts its own witness.
- The `sound` exports condition already works through `customConditions`;
  `--sound` is rejected with `--build` on the CLI while `"sound": true` in
  tsconfig works; a per-package trust report is 21 to 37 rows for a typical
  application, not 400.
- Missing from every document: `using`/`Symbol.dispose` and its interaction
  with throws sets; `--libReplacement` as the loading mechanism for a
  substituting lib; `--isolatedDeclarations`, `--verbatimModuleSyntax`,
  `--noUncheckedSideEffectImports` as trust flags; `Object.groupBy`.

## Decisions

1. Measurement: every harness, superset check and spike uses a fresh
   `--tsBuildInfoFile` per configuration and re-verifies hono as shipped = 86
   before reporting. Retract the hono row of the performance design report.
2. Forced options: do not force `skipLibCheck: false`; `.d.ts` diagnostics
   go to the trust report. `exactOptionalPropertyTypes` is scoped by file
   (sound-compiled declarations only) in Phase 1' item 3. Ship the
   `x?: T | undefined` codemod with it.
3. Move into Phase 1', right after the sixth relation: emit `/// <sound />`
   from `--sound --declaration` (with compiler version and ruleset hash),
   consumers apply sound gates to `checked` declarations, `--sound` adds the
   `sound` resolution condition. Fix `--sound` with `--build`.
4. Arrays: `--soundArrays` is a Phase 1' deliverable, default on. R4 ships
   only after the Tier A `Array.isArray` retyping and the evolving/nested
   freshness half land. A tuple source is never assignable to a mutable
   `Array<T>` target under sound; `readonly T[]` targets accept it.
5. Variance: replace R3 by the syntactic declaration-site rule if the spike
   shows it closes the container hole at acceptable cost; otherwise keep R3
   and name the container hole as in scope for Increment 2 with a dated
   fix. Never leave it as "out of scope".
6. Map/Set/Record invariance ships in Increment 2 with property invariance,
   through declared variance in the sound lib overlay loaded with
   `--libReplacement`; the fork owns `lib.sound.*.d.ts` (Tier B ownership
   answered). Re-measure Increment 2's declaration-conformance cost on zod
   now that zod finishes.
7. Narrowing invalidation is stability-based, not argument-based: after any
   call, `await`, `yield` or accessor read, only stable paths survive (const
   locals, readonly own properties of non-overridden declarations,
   parameters not captured); closures driven through intermediaries are
   covered by construction. §C.2 gets a cost estimate.
8. Type-guard verification is semantic: the parameter's narrowed type at
   each `return true` must be assignable to the predicate type; the grammar
   only bounds what the checker will attempt. `asserts` likewise at fall
   through.
9. Trust taxonomy additions: JSON modules are `attested` by the compiler
   with literal types widened; a `paths` target compiled in the program is
   sound-compiled source; the `checked` marker carries version and ruleset;
   the trust report is per package with the adoption report's format.
10. Freshness: passing a fresh value as an argument ends its freshness; a
    ternary is fresh only if both arms are; `satisfies` preserves freshness;
    an unmarked helper call is not fresh.
11. Classes: delete G.2's constant clause; G.1 "reads `this`" is scoped to
    the method's own function body, and the message names `this: void`.
12. Decorator arguments and return values join the value-flow census.
13. New: `using`/`Symbol.dispose` in §H (dispose errors join the throws set,
    `SuppressedError` aggregation typed); `Object.groupBy` in Tier A; the
    three trust flags evaluated in §D; a per-file or per-directory sound
    level in §D for Phase 2; one documentation page per sound code; the
    semver-major note for library fixes; §J.3 restated as total-to-green per
    project with hono at 75 to 80 for Phase 1' (bracket 13 to 112) and zx
    not green at 0.
14. Appendix corrections: F10 is width subtyping kept, not a runtime hole
    (reclassify); F30 cites ledger G7; the reconciliation paragraph lists
    F3/F27/F28/F64 explicitly.

## Final call

v3.3 after the variance spike reports. Then round 5 judges realism per
project kind against the corrected numbers. No commits.
