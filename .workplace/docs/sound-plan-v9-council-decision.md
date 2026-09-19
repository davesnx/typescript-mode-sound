# Decision memo: final two spikes (2026-09-18)

Sources: scratchpad `spike-fresh.md` (Increment 2 freshness carrier) and
`spike-reach.md` (eOPT scoping through mapped types; zod-openapi levers).
Scratch compiler only; repository untouched; hono 86/125 checks held; 0
crashes in 2,683 recorded outputs.

## Verified facts

- Freshness is lost by `getReturnTypeFromBody` widening at checker.go:20690
  reaching `getWidenedTypeOfObjectLiteral` (18862), whose flag retention at
  18883 drops `FreshLiteral`/`ObjectLiteral` recursively before any
  comparison. Not a relater problem. A per-Relater flag would poison the
  relation cache (keyed on source, target, intersection state).
- Carrier that works: 86 lines; the source return type is replaced by a
  memoised copy carrying a private object flag at the source-return step of
  signature comparison, only for literals the compared function itself
  returns (dropping that half wrongly accepts a crashing witness). A copy
  is a distinct cache key. Result: Increment 2 costs +12 on five projects
  (zod 48, hono 63, fastify 3, redux 14, zx 9), all eight hono conninfo
  false positives gone, all nine true positives kept, no false negatives,
  45-package sweeps keyed-identical. Relation-keyed maybeKeys/relationCount
  are not needed; three classes stay out of reach (captured enclosing
  binding, assignment aliasing a value inside a fresh literal, unmarked
  helper calls needing the verified `fresh` marker).
- eOPT: the `missing` type is added once program-wide on the generic mapped
  type in `getTemplateTypeFromMappedType`; following `MappedSymbolLinks.
  syntheticOrigin` reaches the mswjs shape and zx's two-level `Partial<Omit>`.
  A second defect: `Required<T>` strips only `missing`, leaving a scoped
  `.d.ts` optional as `T | undefined`; fixed by symmetric scoping. redux 19
  to 8, byte-identical to eOPT off; one added TS2375 on prometheus; timings
  unchanged.
- zod-openapi spec: lever one (array invariance only for sound-reachable
  element types) is diagnostic- and time-neutral everywhere, keeps every
  witness, and does not recover the package (23.65 s vs 14.65 s at step 0)
  because the variance probe uses `isTypeAssignableTo`, so R4 never fired
  during marker measurement under the sixth relation; §K.1's motivation is
  retracted. Lever two: the lowest instantiation cap that leaves every other
  diagnostic unchanged (300,000) gives 12.6 s, 17x baseline, with 65
  capacity diagnostics; a cap that reaches budget corrupts redux.

## Decisions

1. Adopt the freshness carrier as Increment 2's mechanism (§B.3/§K.2 rule
   text from spike-fresh); correct spike-sixth's classification (eight false
   positives, two helper-call class, one correctly rejected); the
   relation-keyed cache work stays deferred and is no longer a prerequisite.
2. Adopt origin-following and symmetric scoping for eOPT (§F.6); redux reads
   8; the React application returns to Met.
3. zod-openapi's test configuration is the plan's single named permanent
   exception: a test file accumulating route types across hundreds of
   registrations exceeds the instantiation work cap under any sound array
   rule; the realism claim reads "all build configurations; 44 of 45 test
   configurations". Retract lever one's motivation; record lever two's
   numbers.
4. §J.8 verdicts: Node service, React application, CLI, monorepo (build; 44
   of 45 test), JS/JSDoc under the inferred tier, decorator application and
   library, types-only: met on measurement. Libraries: met within a quarter
   (zod 44 real signature changes; hono 57, Context family 12).
5. Round 9 judge grades v3.9 and answers the user's question directly.
