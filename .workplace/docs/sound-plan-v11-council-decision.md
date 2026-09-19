# Decision memo: the user's design (gist 8c5801f9c04342bcb51053dab4bd76b1) versus plan v3.10 (2026-09-18)

Reviews: `.workplace/docs/user-design-review/01-soundness.md` (probes on
three compilers), `02-cost.md` (measured on eleven projects and 45
packages), `03-coherence-and-v4-outline.md` (mappings and the v4 outline).
Nothing pushed to the gist; nothing committed.

## Where the user's design is right and v3.10 changes (witnesses verified)

- S5: readonly source to mutable target with the same property type is
  accepted by the built property invariance (§K.2 requires identical types
  only). Add the readonly-ness check; a readonly property is never
  assignable to a mutable one.
- S7: hidden optional or rest parameters (`g: () => string = f` then
  `h: (s: string) => string = g`) compile today and misbehave. Absent from
  all 171 ledger rows. Rule: reject lengthening a function type unless the
  source is a fresh function literal that visibly ignores the extra
  parameters; hiding a defaulted parameter alone stays legal. Measured cost:
  0 diagnostics on 511 function-typed declaration sites.
- S11: per-overload implementation checks. v3.10's union-of-returns
  mitigation passes the user's `return 42` witness by construction. Adopt
  for implementations (17 of 32 overload sets in the corpus need work, 6 a
  refactor); defer the declaration-side overlap check.
- S14: generic returns checked against `T[K]` (the user's example needs a
  conditional return type to witness it) and index-signature writes that
  weaken a named property (`answers[key] = "no"`). Both missing; adopt.
- S9: spread hiding a property outside an operand's declared type is
  unsound in today's TypeScript and in v3.10. Adopt the rule (an earlier
  operand's property becomes `unknown` when a later inexact operand could
  hide it, unless that operand is a fresh literal or an exact type) as a
  Phase 2 item together with exactness: fresh literals and `as const` are
  exact; exact parameter and return types are the cooperative escape.
  Measured estimate 116 diagnostics (zod 68, hono 29, monorepo 18, redux
  1); the Redux `{...state, x}` idiom is exempt; the affected idiom is
  `{key: value, ...opts}` and 67 of 131 last operands are call results that
  need exact return types. Do not ship blind; measure with the exactness
  mechanism built.

## Where v3.10 stands, with evidence

- ".d.ts target must not weaken the rules": adopted for every writable
  reference and value-flow gate (arrays, tuples, properties, union writes,
  readonly, spread, predicates, arity), regardless of where the target is
  declared. Two reducers keep the trust boundary: method-syntax bivariance
  for `.d.ts`-declared methods, and the eOPT origin. Without the first,
  lib.es5.d.ts fails its own conformance (`CallableFunction extends
  Function`, `Generator extends IteratorObject`), every class decorator
  fails (`ClassDecorator` takes `TFunction extends Function`), and the
  corpus gains 1,075 diagnostics (commander 339 of 341, preact 418 of
  419); `readonly` in the lib overlay fixes 3 of 177 on the five projects,
  the rest need 465 lib.dom positions rewritten. Function-typed callbacks
  passed to libraries stay contravariant, which is what the user's
  "callback or writable reference" sentence protects. Both reducers are
  listed assumptions in the trust report. Totals: v3.10 913, the user's
  rule as written 2,234, with the reducers 928.
- eOPT scoping to declarations the consumer owns stays: unscoped forcing
  adds 58 diagnostics, every one against a `.d.ts` the consumer cannot
  fix; the 122 consumer-fixable ones are unaffected.
- S3's inheritance clause: already enforced at the value-flow site by
  property invariance (derived `readonly x: Dog` is not assignable to base
  `x: Animal`), so the declaration-level rule is legal but the derived
  type cannot stand in for the base. State that; no change to §B.4 needed.
- S12 (corrected 2026-09-18 after the v4 judge): TS2589/TS2859 already
  report failure (cost 0). The coinductive assumption for a recurring
  declaration pair is standard and the user's own `Chain<T>` example
  depends on it; the widest reading is rejected in the rule text. The
  `isDeeplyNestedType` cutoff, which today answers "assume related", is
  ADOPTED as a failure only together with an annotation escape, because
  without the escape 3 of 5 projects and 3 of 45 packages newly fail with
  no source location to point at (cost review §6.4). Order independence:
  the purity invariant covers the new mechanisms; the Relater's
  cycle-breaker (GH #44572) is open in both designs and stays named.
- Methods non-writable under sound (v3.10 appendix C7) stays as the
  decision, with its reasoning, since the user left it undecided.
- Typed exceptions: dropped from the sound mode as the user's design says
  (corpus: 747 throw sites, 285 catch blocks, 13 typed catch clauses; the
  forced strict family already gives `unknown` catch variables). §H becomes
  an appendix note, not a phase.

## Repairs to the user's text (for the user to apply; we do not push)

- S14a example: use a conditional return type
  (`K extends "yes" ? "yes" : string`) so the witness demonstrates the rule.
- S5: add the mechanism sentence (readonly-ness compared at every
  value-flow site, never only property types).
- S8: say how density propagates (an array literal without elisions is
  dense; lib methods that build new arrays are marked as returning dense
  arrays; everything else is `T | undefined` on read).

## Other findings

- The method gate, applied at the boundary, makes zod-openapi's test
  configuration finish (0.47 s, 185 diagnostics): it locates the cost in
  hono's route-type accumulation; not a maintainer fix.
- The inherited scratch build dies with "concurrent map writes" under
  SOUND_STATS; a stats run that dies looks like a crash. Harness note.
- S9, S7 and S11 numbers are census estimates; no build implements them.

## Decision

Plan v4 on the user's 15-point spine, in the user's voice and length, with
v3.10 as the evidence appendix by reference. Every S-point carries: rule,
accept/reject, mechanism (built / designed), measured status, cost, and the
decision above. The `.d.ts` sentence is restated with the two reducers. A
final section lists the challenges to the user's design with their
evidence, and the three text repairs, as text the user can paste.

## Addendum after the v4 judge (scratchpad/judge-v4.md)

Six text fixes for v4.1: the S12 inversion above (body and pasteable block
3); the "Build in steps" step-2 rewrite and the schedule/performance
sentence must either revert to the user's wording or be listed as changes
8 and 9 with their evidence (v3.10 §K.3 item 4; §J.9); the codemod "+2"
citation is §F.6, not §K.1 item 3; one canonical `.d.ts` statement with the
other two spots pointing at it; the two over-length paragraphs become
labeled blocks or pointers.

## Correction after the revision-2 soundness review (2026-09-18)

v4.1's proposed change 5 (rewrite S14's `answer` example with a conditional
return type) is WITHDRAWN. The reviewer tested the user's original example:
`const bad: "yes" = answer("yes")` compiles today and `answer("yes")` returns
`"no"` at runtime, a real static/runtime mismatch at the call site with no
rewrite needed. The user's example stands. Only the note that the mismatch
is observed at a literal call site, not at the return statement, is worth
adding.
