# Council decision: sound plan v3.3 review, round 5 (2026-09-18)

Reviewers: judge (both grids re-graded, landed/missing checklist, open-hole
justification), adversary pass two (round-4 witnesses replayed, new attacks),
adoption re-measured on the syntactic-variance build with the unbuilt
Phase 1' items emulated step by step. Reports: scratchpad
`council5-judge.md`, `council5-attack.md`, `council5-adoption.md`.

## Verdict

Closer than any round. Realistic today for a Node service, a React
application and a CLI. A generics-heavy library is realistic with the
per-file level (hono) or with the value-flow relation built (zod at 21
total diagnostics, 42 of 46 in one file). Monorepo, allowJs-heavy,
decorator-framework and types-only kinds are unmeasured or deferred. Two
normative rules in the text are unsound and both are one-paragraph fixes,
because the reference build already ships the safe behavior. No round-4
regression.

## Verified facts that change the plan

- Total-to-green on the final design, every step measured on private
  copies with fresh build info: zod 117 to 46 (codemod) to 21 (value-flow
  relation removes 19 TS2344 constraint checks); hono 120 to 97 (codemod) to
  80 (Array.isArray) to 70 (eOPT scoping) to 50 (value-flow relation);
  fastify 4 to 1; redux 13 to 1; zx 13 to 3. Total 76 over 38,229 lines:
  2.0 per 1000 total-to-green, 1.4 per 1000 sound gate. §J.2's 0.4 per 1000
  is off by 3.5x; hono's bracket top is 120, not 112.
- hono's +8 variance diagnostics are not caused by the mutable `#req` field
  (making it readonly with eager assignment changes nothing). The mechanism
  is a type parameter occurring in both a method-parameter and a covariant
  position. An `out` annotation is rejected (TS2636) in plain TypeScript and
  under the syntactic rule; only a cast works, which §D.2 later turns into
  a permanent `unsafeCast`. The named local fix is wrong.
- Increment 2's declaration-conformance cost is 0 on zod and 7 on hono (not
  +257); no heritage edge in any of the five projects narrows a mutable
  property. hono's 7 are method-parameter occurrences, not fixable by
  `readonly`. §B.4 contradicts itself on whether the rule applies.
- The conditional-type occurrence rule in §B.2.1/§F.4 ("check/extends
  clauses are not occurrences") is unsound: `class Gate<T> { flag: T extends
  string ? true : false }` widened from `Gate<string>` to `Gate<number>`
  throws. The spike's code already treats it as invariant behind a flag
  that was never enabled in any measured number.
- §L program 76's `acc-producer` (`Producer<T> { get(): T; all(): T[] }`)
  is wrongly must-accept: `all()` returning the backing array makes widening
  exploitable; the build correctly rejects it.
- §C.2 treats every `readonly` property as stable; Kotlin's `val` excludes
  custom getters. §G.1 computes detached-`this` safety from the method's
  own body only, ignoring subclass overrides reached through a base-typed
  receiver.
- Step (e) drops 16 hono TS2352 comparability diagnostics because §B.2
  never says whether type assertions are gated; if they are, hono is 66.
- Item 7's Array.isArray retyping removes 24 on hono and adds 7 (4 of them
  plain TypeScript errors); item 11 removes the same 24 without them.
- The per-file level is asymmetric: hono's 50 sit in 40 of 188 files (an
  include list is green on day one); zod's are 42 in one 5,301-line file
  (a per-file level would exempt the library).
- 13 of 14 round-4 decisions landed; the documentation page per diagnostic
  code did not. §K.3's Tier B risk note still reads as open although §B.6
  decides it. §J.8 omits decorator-framework and types-only kinds. Round 4's
  `flags enum` objection does not survive the grammar shown.

## Decisions

1. §B.2.1/§F.4: an occurrence in a conditional type's check or extends
   clause is invariant (conservative); the experimental skip is removed
   from the plan. §L: strike `acc-producer` from must-accept, add the
   backing-array crash as must-reject, and state the rule: a method
   returning `T[]` by reference is an invariant occurrence.
2. §C.2: only readonly data properties without an accessor declaration in
   any declaration of the type are stable; accessor-backed and
   `Object.defineProperty`-redefined properties are not, and reflective
   redefinition is named in §A.1's out-of-scope list beside Proxy.
3. §G.1: reuse §G.2's subclass-override scan; a method reference is
   this-free only if the method and every override in the compilation are.
4. §B.2: type assertions and the comparability relation are classification
   until §D.2's assignable-only rule lands, then they use the value-flow
   relation. Label the three unlabeled census sites and name `super()`
   arguments, tagged templates, `using` declarations and `accessor`
   initializers by role.
5. hono's +8 and the same-generic method-parameter case: replace the wrong
   `#req` explanation. Adopt Kotlin's answer as the cooperative fix: an
   explicit, counted, per-parameter variance escape (the plan names the
   form, for example an `UnsafeVariance<T>` parameter type or a parameter
   modifier) that keeps the type parameter covariant at that occurrence,
   is listed in the trust report, and is the only place a cast is not
   needed. Name it in §B.2.1, §D and §J with hono's seven sites as the
   witness.
6. §K.2/§B.4: Increment 2's conformance cost is measured at 0 and 7; fix
   the self-contradiction; the Kotlin readonly-override rule stays as the
   rule, with the measured cost.
7. §J: replace every projected number with the measured pipeline table;
   state 2.0 and 1.4 per 1000; hono bracket [50, 120]; the per-file
   asymmetry; that eOPT scoping relief rises to 53% on hono when the codemod
   runs first; that the codemod adds 2 on hono.
8. §K.1: the `checked` marker moves to right after the value-flow relation
   (item 9 then 10, adjacent); `--soundArrays` keeps its off position as an
   adoption lever and the plan says when to use it; item 7 is re-scoped to
   the freshness half plus the Array.isArray soundness fix stated as a
   soundness item (narrowing `unknown` to `any[]`), not a diagnostic
   reducer; add "one documentation page per sound diagnostic code" as a
   Phase 1' deliverable.
9. §K.3: replace the stale Tier B risk note with §B.6's decision. §J.8: add
   decorator-framework and types-only rows as out of scope with reasons.
   §A.1: add the Workers/SharedArrayBuffer example. Retract round 4's
   `flags enum` objection in the appendix.
10. Commit a second dogfood round for the unmeasured kinds (a monorepo with
    project references, an allowJs-heavy project, a Nest or Angular app) as
    the entry criterion for calling the mode realistic across the board.
11. `unsafeCast` provenance: a wrapper exported from a pragma file launders
    it; the manifest therefore lists exported symbols of pragma files as
    unsafe-tainted, and consumers see that at the import. §A.3's merged-
    symbol rule is stated across the five tiers. §D.11's import boundary is
    decided as the trust-boundary reading.

## Final call

v3.4 with the above, then round 6 is the second dogfood round plus a final
judge pass. The remaining distance to "realistic across the board" is: the
unbuilt value-flow relation and tuple rule (designed, spike-verified), the
per-file level, and evidence on three project kinds. No commits.
