# Council decision: sound plan v2 review (2026-09-17)

Three read-only reviewers examined `.workplace/docs/sound-plan-v2.md`:
soundness, implementation (built the plumbing and four gates in a scratch
copy and measured), adoption. Reports: scratchpad `council2-soundness.md`,
`council2-impl.md`, `council2-adoption.md`.

## Recommendation

Keep the architecture: gates in the existing checker behind `c.sound`,
structural typing by default, opt-in `nominal`, local inference kept,
throws typing in Phase 3. Revise the plan on the points below, then start
Phase 1. No reviewer asked for a rework.

## Verified facts that change the plan

- Method contravariance alone produces 110 errors inside the bundled
  `lib.dom.d.ts` on an empty file. The "lib is unaffected" claim is false.
- Naive mutable-property invariance rejects `const a: {v: string|number} =
  {v: "hello"}` and every `extends`/`implements` that narrows a mutable
  property. On zod's schema file it adds 257 errors, 96% of them declaration
  conformance. On four application files it adds 0 to 11 with a fresh-literal
  exemption.
- Writes through a generic receiver (`function corrupt<T extends Box>(b: T)
  { b.value = 42 }`) bypass property invariance and crash at runtime.
- Union writes need 8 lines at `getWriteTypeOfSymbol`, not 20-30 at
  `checkAssignmentOperator`, and then cover compound assignment and
  destructuring too.
- Literal enums already reject out-of-range numbers; the hole is `99 as
  Status` (assertion rule) and computed-member enums.
- No witness program exists for the "non-principal generic pick" rule.
- Four of the Phase 1 gates fire through existing TS codes; new codes are
  needed only for new messages.
- `// @sound: true,false` in a compiler test case yields paired baselines
  with no test-runner change. `parsetestutil` cannot test checker gates.
- Full `go test ./...` with `sound` off changes exactly one baseline
  (`help-all.js`). Suite time: 39 s on this host.
- The binder takes no options and its results are cached per file, so
  nothing bind-time may depend on `Sound`.
- Throws inference cannot reuse a fixed-point solver; none exists.
- Real libraries carry almost no `readonly` (React 0.2%, Redux Toolkit 0%),
  so invariance applied across `.d.ts` declarations breaks every consumer.
- Invariance, not nominality, closes the `{value: string}` widening hole:
  confirmed by two independent probe sets.

## Decisions

1. Trust boundary rule: a sound gate applies only when the target
   declaration lives in a sound-compiled source file. Types declared in
   `.d.ts` files keep the standard rules on both sides. This makes lib check
   clean, keeps consumer-to-library flows compiling, and matches §A.
2. Mutable properties: invariant for value flow and for declaration
   conformance. Exemptions: fresh object literals (not aliased); targets
   declared in `.d.ts`. Method-syntax members are non-writable under sound
   (params contravariant, return covariant). Function-typed properties
   follow the mutable/readonly rule. A subtype may narrow a mutable
   property only by redeclaring it `readonly` (Kotlin's `val` override
   rule). Writes through a receiver typed by a type parameter are checked
   against the indexed access type `T[K]`, not the constraint.
3. Phase 1 is re-cut to what the implementation member built or costed:
   plumbing with `--sound` forcing the strict family on; the trust boundary
   rule; method contravariance; array and tuple invariance; union-write
   intersection with its own message; `as never` and `catch (e: any)` bans;
   `Spread<L, R>` for generic spread with a conflict diagnostic (pulled
   forward, two of the user's cited issues). Property invariance is its own
   increment right after, with the seven-idiom regression file.
4. Cut from Phase 1: `strictBindCallApply` row (absorbed), numeric enum row
   (moves to Phase 2 with the `as` rule plus a computed-enum check),
   non-principal pick (no witness), declaration merging (checker-side,
   Phase 2). Nominal brand injection is checker-side, Phase 3.
5. New diagnostic codes only for new messages. Every new text is checked
   against both message tables; the generator silently replaces on text
   collision.
6. Throws inference (Phase 3) demands an annotation on recursive cycles,
   as return-type inference does; re-cost without a solver.
7. Deep `readonly` is viewpoint adaptation, specified and costed in Phase 2.
   Narrowing invalidation also treats accessor reads as calls.
8. §A lists detached `this` as out of scope. Bitflag enums get a carve-out
   with the `as` rule in Phase 2.
9. Tests: paired `// @sound: true,false` compiler cases; no parallel baseline
   directory. Codegen offline: run the diagnostics generator directly;
   `dprint` needs `DPRINT_CACHE_DIR`.
10. One `sound` flag; the only sub-option is `Promise<T, E>` in Phase 3.
    Readonly-by-default for parameters becomes a Phase 2 inference rule to
    design, not a codemod.

## Final call

Revise §A, §B, §H, §I, §J, §K accordingly; start Phase 1 step 1 (plumbing)
now; gates follow the revised plan.
