# Decision memo: dogfood round 2 (2026-09-18)

Source: `.workplace/docs/ledger/06-dogfood-round-2.md` (monorepo with 45
packages and project references, two allowJs/JSDoc projects, a Nest starter
and a decorator library, a types-only package; hono as shipped re-verified
at 86).

## Verified facts that change the plan

- R4's element-type identity check overflows the Go stack in
  `compareTypesIdentical` on 4 of 45 monorepo packages (hono route + zod v4
  schema + conform adapter; 11-line witness). The process dies with an
  empty diagnostic set, which a count-only harness reads as green.
- Performance: `zod-validator` fails the 2x gate (4.42x wall, 6.25x RSS)
  with zero diagnostics; `capnweb` emits a new TS2589 from the arrays gate;
  `zod-openapi` tests run 17.2 s and 4.5 GB with four TS2589.
- JS/JSDoc projects: commander 45.1 and preact 49.3 per 1000 lines, of
  which 190 of 202 on commander are the forced strict family on JavaScript
  code; no Phase 1' item touches them. `--sound` does not force `checkJs`
  in the prototype; forcing it would add 491 diagnostics on preact.
  Excluding the two JS projects, nine projects measure 2.1 per 1000,
  matching round 5's 2.0.
- Project references: an internal package with a `references` entry always
  resolves to the sibling's `dist/*.d.ts` (a trust boundary); unbuilt, the
  compiler reports TS6305 and does not fall back to source. Only a
  bundler-style `exports` to `src` reaches source (same diagnostics, 3.4x
  wall). `tsc -b` with `"sound": true` composes, but one run under-reports
  when a package crashes or `noEmitOnError` stops the graph.
- Decorators: factory arguments, parameter-decorator arguments, decorated
  field initializers and method returns are already gated as ordinary value
  flow; the Nest starter goes 0 to 1 (an eOPT hit on a `.d.ts` type).
- Types-only packages: `--sound` is a complete no-op.
- Seven new false-positive classes: `Array.isArray` intersections (`X &
  any[]`, fixed by item 7), `new Array(n)` typed `any[]`, a precise array
  into an `any[]` target, a shared module-level empty-array sentinel, the
  `x?: T | undefined` codemod breaking `Equal<A, B> extends true` type
  tests, polymorphic `this` inside a fresh array, and `noImplicitAny`'s
  TS7034/TS7005 on the evolving arrays §B.3 exists for.
- Method: the superset check must key on location, not diagnostic code
  (`TS2379` replaces `TS2740` at the same sites); `strict` already defaults
  to true in this compiler, so the forced strict family only bites projects
  that turned a flag off explicitly.

## Decisions

1. R4 identity must be recursion-safe: bound `compareTypesIdentical` with
   the relater's own cycle guard (or compute identity through the identity
   relation with its cache and maybe-set), never with unguarded recursion.
   A compiler crash is a blocker-severity soundness failure of the harness
   as well: every harness and CI check records exit code and stderr, and a
   crash fails the run regardless of counts.
2. Performance gate extended: the array gate must pass the 2x budget and
   the no-new-TS2589 rule on every package of the monorepo, not only the
   five original projects; `zod-validator`, `capnweb` and `zod-openapi`
   join the mandatory suite. The spike root-causes both the crash and the
   remaining array-gate cost.
3. JavaScript files are a trust tier, `inferred`: their declarations are
   consumed like `checked` declarations by TypeScript files, but sound
   gates and the forced strict family do not apply inside them unless the
   file opts in through the per-file level (§D.11). `--sound` does not
   force `checkJs`. The two JS projects are re-graded under that rule.
4. `any[]` as a target accepts any mutable array (the `any` element is the
   escape, counted in the trust report); `new Array(n)` is retyped in the
   Tier A overlay as `(T | undefined)[]` with `n` holes and is fresh at the
   construction site; a shared module-level mutable sentinel is a true
   positive with the cooperative fix `readonly`/`as const` stated in the
   diagnostic; the codemod skips files whose only use of the widened
   property is inside a type-level equality test, and §F.6 says so.
5. §D.9: correct the `paths`/references bullet; the `checked` marker (item
   10) is the only way soundness crosses a `references` boundary, which
   raises its priority to immediately after item 9 (already adjacent) and
   requires `--build` support in the same item. A `tsc -b` run must report
   per-package status.
6. §K.1 item 2: the superset check keys on file and position, not code.
   §D.8: state that the strict family defaults on and the forcing only
   affects explicit opt-outs; the `noImplicitAny` evolving-array
   diagnostics are addressed by §B.3's evolving-array rule and counted
   there.
7. The plan's realism claim is re-stated per kind with round 2 numbers:
   monorepo 1.9 per 1000 (met with the marker and the crash fix), Nest and
   decorator libraries met, types-only not applicable, JS/JSDoc met only
   under decision 3 (otherwise not).

## Final call

Spike the crash and the array-gate cost; revise to v3.5; final judge pass.
No commits.

## Addendum after the array-identity spike (scratchpad/perf-arrid.md, 2026-09-18)

Verified: the crash is a two-cycle on one type pair, not deep recursion. The
element-identity question opened a fresh Relater per question, and all five
recursion guards (maybe-set, broadest-equivalent key, 100-level stack,
isDeeplyNestedType, work budget) are fields of the Relater, so a pristine one
is blind. Two sibling sites in typeArgumentsRelatedTo have the same hole.
zod-validator's 4.42x is the probe-based variance measurement, not identity;
capnweb's TS2589 is the invariant Array entry in the variance table pushing
a recursive conditional type over instantiationDepth 100; zod-openapi's test
config hits instantiationCount 5,000,000, a limit no relater bound touches.

Adopted (measured on 45 packages and the five projects, hono = 86 check):
- R4 mechanism: the identity question is asked inside the asking Relater; a
  nested element-identity question declines to answer and the caller falls
  through to the variance table's own invariant comparison (mutual
  assignability, sound for mutable arrays). Never read a declined answer as
  "not identical" or "identical".
- Array is removed from the variance table under sound; mutable-array
  invariance is decided at the reference-versus-reference site by R4 alone.
- Probe-based variance measurement under sound gets a work budget (500);
  on exhaustion it answers Invariant.
- Result: build configs 0.98x wall, 1.06x RSS, 0 capacity, 0 crashes; spec
  configs 0 crashes, 44 of 45 packages at 0.92x wall and 0.73x RSS; one
  package (zod-openapi tests) remains at 20.9x wall with four capacity
  diagnostics and is named as the open item. Diagnostics: minus three
  (capnweb TS2589), plus one, plus the twelve the crashes hid; identical on
  the seven test cases, 41 witnesses and the five original projects.
- Decision 4's `any[]` target acceptance is WITHDRAWN: measured, it moves
  one test configuration from 0.33 s to 228 s and 17.5 GB with three new
  capacity diagnostics and drops the only witness identity alone catches.
  It needs its own measurement before adoption.
- Harness: crash detection by stderr pattern `fatal error|panic:|^runtime:`
  (exit code is 2 in both the clean and the crashing run); superset check
  keyed on (file, line, column, code); per configuration and per package,
  build and test alike; `tsc -b` reported alongside, cold, with cleared
  buildinfo, never as a substitute; instantiation-cap failures recorded as
  capacity, distinct from relation-depth failures.
- Performance gate: per configuration and per package, never summed; floors
  of 1 s and 256 MB below which ratios are not counted.
