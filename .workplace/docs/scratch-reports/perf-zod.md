# Why `--sound` collapses on zod 3.23.8

Read-only performance investigation. No repository file was changed. All builds
and runs are in the scratchpad.

## 1. Setup

Checkout and config, unchanged from the dogfood member's run:

```
cd /tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/dogfood/zod
<bin> -p tsconfig.lib.json --noEmit [--sound]
```

Instrumented build. The prototype has no per-gate switches, so instead of nine
separate builds I copied `tsc/` into the scratchpad and added one environment
variable, `SOUND_OFF=<gate>,<gate>,...`, that forces a named gate inert while
`--sound` stays on.

- source copy: `.../scratchpad/perf/tsc/`
- switch helpers: `.../scratchpad/perf/tsc/internal/checker/soundoff.go`, `.../internal/core/soundoff.go`
- binary: `.../scratchpad/perf/tsgo-bisect` (built with `source .workplace/tools/env.sh; go build ./cmd/tsc`)
- runners: `.../scratchpad/perf/run.sh` (one variant), `only.sh` (per-gate), `prof.sh` (with `--pprofDir`), `projects.sh` (the other four projects)
- raw output: `.../scratchpad/perf/res/`, profiles in `.../scratchpad/perf/prof/`

Switch names and the gate each one disables:

| switch | site |
|---|---|
| `arrays` | array and tuple invariance, `relater.go:1326` |
| `methods` | method contravariance, `relater.go:1574` |
| `arraylit` | the fresh-array-literal exemption, `relater.go:3906` (this one *removes* a relaxation) |
| `unionwrite` | union write intersection, `checker.go:22060` |
| `asnever` | `as never` ban, `checker.go:12525` |
| `catchany` | `catch (e: any)` ban, `checker.go:4286` |
| `spread` | generic spread and spread conflicts, `checker.go:13533`, `checker.go:13713` |
| `eopt` | `exactOptionalPropertyTypes` forcing, `checker.go:940` |
| `strictfamily` | strict-family forcing, `core/compileroptions.go:296` |
| `all` | every switch above |

Three further switches were added for fix probes: `purearrays` (invariance
without `c.currentNode`), `notuples` (mutable `Array` invariant, tuples
covariant), `typestrings` (`typeToStringEx` returns a constant),
`structfallback` (skip the invariance error-elaboration structural fallback at
`relater.go:3372`), `recheckfailures` (reuse a cached relation failure while
elaborating, `relater.go:3147`).

Safety caps: `GOMEMLIMIT=24GiB` on every run, a wall-clock cap per run enforced
by the runner (`kill -9`, reported as `capped=yes`). Peak RSS comes from
`/usr/bin/time -v` when a run finishes and from sampled `VmHWM` when it is
capped. A capped run is memory-bound at `GOMEMLIMIT`, so its wall time is a
lower bound, not a measurement.

## 2. Bisection

zod, `tsconfig.lib.json --noEmit`, one gate changed at a time.

| variant | wall | peak RSS | diagnostics |
|---|---|---|---|
| baseline, no `--sound` | 0.16 s | 56 MB | 0 |
| `--sound`, every gate off (`SOUND_OFF=all`) | 0.31 s | 76 MB | 0 |
| `--sound`, all gates live | capped 150 s | 24.4 GB (at `GOMEMLIMIT`) | none emitted |
| `arrays` off | capped 240 s | at `GOMEMLIMIT` | none emitted |
| `methods` off | 36.8 s | 7.9 GB | 89 |
| `arrays` + `methods` off | 0.65 s | 40 MB | 78 |
| only `arrays` live | 32.6 s | 7.7 GB | 11 |
| only `methods` live | capped 75 s | 23.4 GB | none emitted |
| only `unionwrite` live | 0.85 s | 84 MB | 0 |
| only `asnever` live | 0.63 s | 72 MB | 1 |
| only `catchany` live | 0.24 s | 72 MB | 0 |
| only `spread` live | 0.25 s | 60 MB | 1 |
| only `eopt` live | 0.24 s | 56 MB | 76 |
| only `strictfamily` live | 0.18 s | 56 MB | 0 |

Two gates carry the whole cost. Method contravariance
(`relater.go:1574`) is dominant: alone it never finishes inside 75 s and reaches
the 24 GB memory limit. Array and tuple invariance (`relater.go:1326`) is
secondary but large: alone it finishes in 32.6 s and 7.7 GB, which is 200x time
and 140x memory. With both off, the remaining seven gates together cost 0.65 s
and 40 MB, which is baseline.

The reference numbers in the ledger (1386 s, 209 GB) are the uncapped run. I did
not reproduce those, deliberately: the host is shared and a 209 GB run is not a
safe measurement to repeat. Every number above is memory-capped at 24 GB.

## 3. Profiles

### 3.1 Only method contravariance live, 120 s, `--singleThreaded`

`go tool pprof -top`, `.../perf/prof/only-methods/8-cpuprofile.pb.gz`:

```
Duration: 120.62s, Total samples = 375.43s (311.25%)
  77.92s 20.75%  runtime.gcDrain                          (cum 274.09s, 73.01%)
  45.68s 12.17%  runtime.findObject
  34.14s  9.09%  runtime.spanClass.sizeclass
  20.78s  5.53%  runtime.scanObject                       (cum 125.41s, 33.40%)
   1.61s  0.43%  checker.(*NodeBuilderImpl).typeToTypeNode (cum 58.91s, 15.69%)
```

Cumulative, compiler frames only:

```
  94.23s 25.10%  Relater.isRelatedToEx
  91.68s 24.42%    Relater.propertiesRelatedTo
  89.48s 23.83%      Checker.compareSignaturesRelated
  81.75s 21.78%  Checker.typeToStringEx
  73.30s 19.52%  Relater.typeArgumentsRelatedTo
  65.45s 17.43%  Checker.getTypeNamesForErrorDisplay
  60.01s 15.98%  NodeBuilder.TypeToTypeNode
  52.22s 13.91%  NodeBuilderImpl.mapToTypeNodes
  50.87s 13.55%  Relater.reportRelationError
  18.72s  4.99%  Relater.reportUnmatchedProperty
```

Heap, `inuse_space`, 16.0 GB total:

```
  13326.47MB 83.33%  NodeBuilderImpl.mapToTypeNodes (cum)
   3646.10MB 22.80%  slices.Grow (identifier node arena)
   2033.58MB 12.72%  slices.Grow (IndexedAccessTypeNode arena)
   1348.85MB  8.43%  slices.Grow (TypeReferenceNode arena)
```

Of the relation's 94 s, 82 s is spent rendering type names for error messages,
and 83% of live heap is the syntax trees the node builder makes while doing so.
GC then consumes 73% of CPU cleaning up after it.

### 3.2 Same variant with type-name rendering elided (`typestrings`)

Still capped, 180 s and 23.2 GB, so error rendering is an amplifier and not the
cause. The profile now shows the recursion plainly:

```
  80.05s 34.98%  Relater.isRelatedToEx
  79.99s 34.96%    Relater.propertiesRelatedTo
  79.64s 34.80%      Relater.isPropertySymbolTypeRelated
  79.16s 34.59%        Checker.compareSignaturesRelated
  79.02s 34.53%          Relater.signaturesRelatedTo
  70.17s 30.66%            Relater.typeArgumentsRelatedTo
  69.89s 30.54%              Relater.structuredTypeRelatedToWorker.func1   <- relateVariances
                                (back into isRelatedToEx, 70.16s)
  35.86s 15.67%  Relater.reportUnmatchedProperty -> symbolToString (36.0s)
```

`structuredTypeRelatedToWorker.func1` is the `relateVariances` closure defined at
`relater.go:3341`. The cycle is closed: variance comparison of type arguments
descends into method signature comparison, which compares type arguments again,
which re-enters `relateVariances` one level deeper.

### 3.3 Only array invariance live, 45 s, `--singleThreaded`

```
  35.83s 23.53%  Relater.isRelatedToEx
  34.69s 22.78%    Checker.compareSignaturesRelated
  26.10s 17.14%  Relater.typeArgumentsRelatedTo
  23.94s 15.72%  Checker.typeToStringEx
  17.06s 11.20%  Relater.reportRelationError
 112.15s 73.65%  runtime.gcDrain
```

Allocation profile, 6.86 GB total: `getVariances` accounts for 197.89 MB, which
is 2.89%.

### 3.4 With the invariance elaboration fallback suppressed, all gates live, 7.7 s

```
   5.64s 55.46%  Relater.isRelatedToEx
   5.54s 54.47%    Checker.compareSignaturesRelated
   2.91s 28.61%  Checker.resolveStructuredTypeMembers
   2.45s 24.09%  Checker.isWeakType
   2.07s 20.35%  Checker.instantiateType
   4.14s 40.71%  runtime.gcDrain
```

No error rendering left in the top frames. What remains is ordinary structural
comparison, member resolution and instantiation.

## 4. Mechanism

Four lines, in order.

**Step 1, `relater.go:1318-1332`.** `getVariances` short-circuits `Array`,
`ReadonlyArray` and tuples to a cached covariant table. Under `--sound` the
mutable cases instead get an all-invariant table from
`getSoundInvariantArrayVariances` (`relater.go:1351`).

**Step 2, `relater.go:1574`.** `methodBivariant` becomes false for any method
whose target declaration is in sound-compiled source, so method parameters are
compared contravariantly. This also changes what `getVariancesWorker` and
`getAliasVariances` measure for zod's own generic classes and aliases: type
parameters that were Covariant become Invariant, because they now occur in a
contravariant position through a method parameter.

**Step 3, `relater.go:3363-3374`, the amplifier.** When the type-argument
comparison fails, `relateVariances` would normally return false immediately.
Line 3372 declines that early exit whenever errors are being reported and any
variance is Invariant, and falls through to a full structural comparison. The
comment says why: "In order to make it easier to diagnose *why* such types are
invariant, if any of the type parameters are invariant we reset the reported
errors and instead force a structural comparison (which will include
elaborations that reveal the reason)." That heuristic was written for
`--strictFunctionTypes`, where invariance is rare. Sound mode makes Invariant the
common case, so the explanation path becomes the main path.

The forced structural comparison walks every property of the target
(`propertiesRelatedTo`), which for `Array` means `concat`, `pop`, `push`,
`reduce`, `slice` and the rest, and for zod means the whole `ZodType` surface.
Each method comparison compares its signatures, each signature compares type
arguments, and each type-argument comparison re-enters `relateVariances`, which
fails again, which forces another structural comparison one level down. zod's
types are mutually recursive and every method returns a new instantiation
(`ZodOptional<this>`, `ZodIntersection<this, T>`), so the re-comparison tree
grows multiplicatively with nesting depth. It terminates only on the backstops:
`r.relationCount` exhaustion, which is TS2859, and the 100-level
`sourceStack`/`targetStack` limit plus `isDeeplyNestedType`, which is TS2589.
Those 34 diagnostics in the ledger are this recursion hitting its limits.

**Step 4, `relater.go:4834` and `printer.go:59`.** Every failure at every level
renders both type names: `reportRelationError` calls
`getTypeNamesForErrorDisplay`, which calls `typeToStringEx`, which builds a
syntax tree through `NodeBuilder.TypeToTypeNode` and
`nodebuilderimpl.go:349 mapToTypeNodes`. `checkTruncationLength`
(`nodebuilderimpl.go:146`) caps the printed string at 160 characters, but the cap
is per call, and there are millions of nested failures. This is 22% of CPU and
83% of live heap in the methods-only profile, and it is what turns a slow run
into a 209 GB run.

A fifth line makes it worse in principle but not in practice.
**`relater.go:3143-3147`** deliberately does not reuse a cached relation failure
while elaborating errors, so each elaboration re-walks a subtree it has already
decided. Forcing reuse alone changes nothing measurable: still capped at 200 s
and 25 GB. The elaboration fallback is what creates the work; the cache miss only
fails to contain it.

### Hypotheses ruled out by measurement

- **Relation cache misses because gating depends on `c.currentNode`.** Making
  invariance a pure function of the types (`purearrays`) leaves the arrays-only
  run at 34.3 s against 32.6 s. No effect. The `c.currentNode` dependence is
  still a real *determinism* hazard, because `getRelationKey`
  (`relater.go:3143`) keys only on the type pair, so the same pair can be decided
  with the gate live and reused with it inert. That is a correctness argument,
  not a performance one.
- **Variance-probe recursion failing to converge.** `getVariances` and
  `getVariancesWorker` do not appear anywhere in the CPU profiles.
  `getVariances` is 2.89% of allocations in the arrays-only run. The ledger's
  §5.4 finding that `getSoundInvariantArrayVariances` allocates on every call and
  is not memoised (`relater.go:1348-1360`) is correct but costs about 3% of
  allocation, not 4000x memory. Memoising it is worth doing and will not move the
  headline number.
- **Conditional-type instantiation explosion.** `instantiateType` is 20% of the
  residual 8 s run and does not appear near the top of the collapsed runs.
- **`exactOptionalPropertyTypes` forcing.** 0.24 s on its own, and turning it
  off leaves the blowup intact.

## 5. Do the proposed fixes remove it

| fix | result | evidence |
|---|---|---|
| (a) invariance as a pure function of the types, no `c.currentNode` | No | arrays-only 34.3 s / 7.9 GB against 32.6 s / 7.7 GB. Keep it for determinism, not speed. |
| (b) exempt `.d.ts`-declared types by provenance on the type | No, for this case | Not tested; true by construction. Every type zod compares while checking itself is declared in its own `src/*.ts`, so no provenance exemption applies. It does protect a consumer of zod's `.d.ts`, which is what `soundGateApplies` (`checker.go:14168`) already does through the target declaration. |
| (c) invariance for mutable `Array` only, tuples fixed | No | arrays-only with tuples covariant: 32.3 s / 7.7 GB against 32.6 s / 7.7 GB. zod's cost is in `Array` and in its own classes, not in tuples. |
| (d) do not force `exactOptionalPropertyTypes` | No | 0.24 s alone; with it off and everything else live the run is still capped. It changes 76 diagnostics, not the cost. |

The fix that does work is to bound or skip the invariance error-elaboration
structural fallback at `relater.go:3363-3374`.

| probe | wall | peak RSS | diagnostics |
|---|---|---|---|
| all gates live, elaboration fallback suppressed | 9.2 s, 9.5 s repeat | 3.97 GB | 113 |
| the same plus cached-failure reuse | 9.5 s | 4.08 GB | 115 |
| cached-failure reuse alone | capped 200 s | 25.0 GB | none emitted |
| type names elided, arrays only | 7.9 s | 2.4 GB | 11 |
| elaboration fallback suppressed and type names elided | 8.5 s | 3.97 GB | 113 |

From 1386 s and 209 GB to 9.2 s and 3.97 GB, with every gate live. That is the
whole collapse, in one branch.

Two caveats the designer needs.

**It changes diagnostics.** On zod, TS2859 goes from 20 to 0 and TS2589 from 9 to
5, which is the point, but TS2344 rises from 5 to 19 and TS2375 from 17 to 22,
because errors that were previously buried under a capacity failure now surface.
Total goes 117 to 113. Invariance errors also lose the elaboration that explains
which member made the type invariant, so the message must be replaced, not just
removed. That is the same place the ledger's §5.11 message belongs.

**It is not sufficient.** 9.2 s against a 0.16 s baseline is 57x time and 52x
memory, far outside a 2x budget. The residual is genuine work: structural
comparison of zod's classes 55%, member resolution 29%, instantiation 20%. To
reach 2x, an invariant type-argument comparison must decide the relation from the
arguments alone and stop, reporting the two argument types, instead of walking
the interface at all. That is the ledger's §5.4 pre-check, applied at
`relater.go:3363` rather than only to arrays.

The other four projects are unaffected by the change, which is the evidence that
it is safe to try:

| project | baseline | `--sound` | `--sound` with the fallback suppressed |
|---|---|---|---|
| hono | 0.53 s, 188 MB, 0 | 0.4-0.7 s, 68-90 MB, 86 | 0.15-0.49 s, 37-90 MB, 86 |
| fastify/demo | 0.41 s, 140 MB, 0 | 0.36 s, 124 MB, 7 | 0.35 s, 124 MB, 7 |
| redux app | 0.34 s, 100 MB, 0 | 0.39 s, 112 MB, 13 | 0.32 s, 108 MB, 13 |
| zx | 0.16 s, 52 MB, 0 | 0.22 s, 52 MB, 9 | 0.15 s, 44 MB, 9 |

Diagnostic counts are identical with and without it on all four.

## 6. Performance invariant and measurement recipe

**Invariant.** For every project in the suite, `--sound` stays within 2x the
baseline wall time and 2x the baseline peak RSS, and emits no TS2589 and no
TS2859 that the baseline does not also emit.

The diagnostic half of the invariant matters more than the timing half. TS2589
and TS2859 are the checker reporting that it gave up, and they appear earlier and
far more cheaply than a 200x wall time does. A single new TS2859 on a small
project is the same defect as 1386 s on zod, caught in 0.5 s. Gate on it.

**Recipe.** Per project, from the project root:

```
export GOMEMLIMIT=8GiB          # canary: any project that reaches this has collapsed
for i in 1 2 3; do
  /usr/bin/time -f "base %e %M" timeout 60 <bin> -p <config> --noEmit
done
for i in 1 2 3; do
  /usr/bin/time -f "sound %e %M" timeout 60 <bin> -p <config> --noEmit --sound
done
```

Take the median of three. `%M` is peak RSS in KB. Sub-second runs on a loaded
host vary by about 2x, so compare against
`max(2 x median_base, median_base + 0.3 s)` rather than `2 x median_base` alone.

| project | config | base wall | base RSS | sound wall must be under | sound RSS must be under |
|---|---|---|---|---|---|
| zod v3.23.8 | `tsconfig.lib.json` | 0.16 s | 56 MB | 0.46 s | 112 MB |
| hono v4.13.8 | `tsconfig.build.json` | 0.53 s | 188 MB | 1.06 s | 376 MB |
| fastify/demo | `tsconfig.json` | 0.41 s | 140 MB | 0.82 s | 280 MB |
| redux app | `tsconfig.sound.json` | 0.34 s | 100 MB | 0.70 s | 200 MB |
| zx | `tsconfig.json` | 0.16 s | 52 MB | 0.46 s | 104 MB |

Fail the run if `timeout` fires, if `GOMEMLIMIT` is reached, or if
`grep -cE 'error TS(2589|2859)'` is higher under `--sound` than at baseline.

zod is the only project in the set that discriminates, so keep it first and keep
it cheap to run. The one-line canary, worth running on every commit that touches
`relater.go`:

```
cd <zod> && GOMEMLIMIT=8GiB timeout 60 <bin> -p tsconfig.lib.json --noEmit --sound
```

Today that times out. With the elaboration fallback suppressed it returns in
9.2 s. When the type-argument pre-check lands it should return in under 0.5 s.

## 7. Confidence and unknowns

High confidence:

- The gate attribution. Two gates, `relater.go:1574` and `relater.go:1326`,
  carry the whole cost; the other seven together cost 0.65 s. Measured by
  isolation in both directions.
- The amplifier. Suppressing one branch at `relater.go:3372` takes the full-gate
  run from unmeasurable to 9.2 s and 3.97 GB, reproduced twice, with all gates
  live.
- The four ruled-out hypotheses. Each was measured, not reasoned.

Medium confidence:

- The exact ratio between "relation work" and "error rendering" inside the
  collapsed runs. Both capped runs are memory-bound at `GOMEMLIMIT`, so GC
  dominates their profiles and the split between the two is distorted. The
  direction is unambiguous, the percentages are not.

Unknowns:

- I did not reproduce the uncapped 1386 s and 209 GB; the host is shared and a
  209 GB run is not worth repeating. The ledger's numbers are taken as given and
  every number here is capped at 24 GB.
- Fix (b) is reasoned, not measured. Carrying provenance on the type needs code
  that does not exist yet, and for zod checking itself the conclusion follows
  from the file layout alone.
- Whether suppressing the fallback is acceptable as a shipped behavior is a
  design question, not a performance one. It removes the elaboration that
  explains an invariance failure, and it changes 8 diagnostics on zod. A bounded
  version, for example allowing the fallback only when the target's property
  count and nesting depth are under a threshold, would keep the message on small
  types where it is useful. I did not measure a bounded variant.
- The residual 9.2 s has not been attacked. I know what it is made of
  (comparison 55%, member resolution 29%, instantiation 20%) but not how much of
  it a type-argument pre-check would remove.
