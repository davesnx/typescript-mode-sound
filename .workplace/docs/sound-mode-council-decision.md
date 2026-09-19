# Council decision: sound-mode design review (2026-09-17)

Four read-only reviewers examined `.workplace/docs/sound-mode-design.md`:
type theorist, Go implementer, ecosystem contrarian, architecture contrarian.
Full reports live in the session scratchpad (council-theory.md,
council-impl.md, council-ecosystem.md, council-architecture.md).

## Recommendation

Keep the architecture: a new `tsc/internal/sound/` package over the existing
parser and binder, plain Hindley-Milner unification with Rémy levels, and a
separate `isSubtype` at fixed boundaries, hooked additively into the per-file
diagnostics path. Revise the design on the points below before any code.
No reviewer asked for a rework.

## Why

- Every alternative fails on measured evidence. Gating the existing checker
  (ALT-1) puts nominal identity inside a cached relation reached from 199
  internal call sites and breaks lib.d.ts, where 1757 of 2708 interfaces
  relate only by shape. Delegating boundaries to the relater (ALT-3) has no
  exported type constructors. A core IR first (ALT-4) needs types to
  elaborate. None delivers the HM algorithm the user asked for.
- Simple-sub (ALT-2) is deferred, not rejected. Its advertised gain
  (`firstOf(1, "x")`) is hollow: TypeScript rejects that program today. Its
  real gain is the missing type-variable case in `isSubtype`, which a small
  extension covers. Trigger for porting Simple-sub whole: the extension needs
  a second bound direction.
- Every API the package needs exists with the stated signature; a compiled
  probe confirmed no import cycle and that the binder alone provides symbol
  tables, members, enum exports, and the flow graph.

## Blockers fixed in the revision

1. Generalization: array and object literals with mutable content are
   expansive. Phase 1 generalizes only function literals and identifiers
   bound to schemes. The unconditional "literal is a value" shortcut is
   deleted (polymorphic mutable cell hole).
2. Declared variance is verified against the declaration body. Mutable
   array elements and writable fields are invariant; method parameters flip
   polarity. New diagnostic and test.
3. `isSubtype` gets a type-variable case: prune, reflexivity, otherwise
   unify and record. Unifying a variable with `any` records a crossing.
4. Four diagnostic texts collide with existing messages and break the
   generated Go file; reworded.
5. An object literal with no expected type and no unique field match is an
   error (100090). Tests 2 and 25 are rewritten with declared interfaces.
6. Constrained and variant type parameters are out of Phase 1; examples and
   test 7 drop the constraint.
7. The hook suppresses the implicit-any codes (TS7005, TS7006) and eight
   duplicated codes when `sound` is on, otherwise the flagship
   `const id = (x) => x` cannot compile clean.

## Should-fix folded into the revision

Exact prelude table (Array, String, Number, Math), operator typing table,
supertype instantiation through `extends`/`implements`, `void` return and
lesser-arity callback rules, one diagnosed direction for `any` crossings,
`!= null` narrowing, semantic closedness for exhaustiveness that survives
narrowing, union expected types for object literals, inherited members in
excess and missing checks, reported node per diagnostic, deterministic
printer, literal widening rule in §E, element access and `for...of` in
Phase 1, ambient declarations placed in Phase 2, JSX corrected to Phase 3,
`.bind(obj)` and wrapper-arrow exemptions for method detachment.

## Tradeoffs and risks

- Phase 1 is file-local, so no real project file type-checks before
  Phase 2. The strictness line is testable only on synthetic programs until
  imports and a trusted `.d.ts` boundary exist.
- Phase 2 needs hand-written variance-annotated nominal wrappers for
  `Array`, `Promise`, `Map` and the lib surface a dogfood project touches,
  and a decision on the `Any` split before dogfooding, because crossings
  become frequent once imports exist.
- lib.d.ts relies on structural relations internally; this is a wall for
  every architecture, not only ALT-1, and needs its own council before
  Phase 2 scoping.
- Size: about 3750 to 4500 lines of Go across 13 files; the bidirectional
  plumbing in expression inference is the least certain estimate.

## Final call

Revise the design (one pass, listed above), then implement in the
implementer's increment order: plumbing first and alone, then nominal
skeleton, HM core, subtyping, classes and enums, narrowing on the binder's
flow graph, escape hatches. Cut the `this`-detachment rule and class
definite-assignment first if Phase 1 runs long.
