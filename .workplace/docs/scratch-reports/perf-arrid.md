# perf-arrid: the `arrid` stack overflow, and the residual array-gate cost

Scratch build: `scratchpad/arridfix/` (copy of `varspike/`), binary `tsgo-fix`.
Every measurement in `scratchpad/arrid/` (`r.sh`, `med.sh`, `sweep.sh`,
`tally.sh`, `delta.sh`, `top.sh`, `w.sh`, `gateperf.sh`, `bcheck.sh`,
`bidem.sh`, `bcmp.sh`, `bvsp.sh`). `GOMEMLIMIT=16GiB`, `timeout -s KILL 300`,
fresh `--tsBuildInfoFile` per run, medians of three where stated. No Git
writes, repository read-only.

**Equivalence check first.** `tsgo-fix` with `SOUND_EXP=synvar,arrid` is
byte-identical to `tsgo-syn` on the seven sound test cases, the 14-case
council4 R4/generics set and the 27-case `varspike/acc` set, and reproduces
the crash. The required check passes: hono as shipped, `tsconfig.build.json`,
round-5 flags, **86** diagnostics under both `tsgo-sound` (0.51 s / 188 MB)
and `tsgo-fix` (0.52 s / 192 MB).

---

## Headline

1. The crash is **not** a deep-recursion problem. It is an **exact two-cycle
   on one type pair**, invisible because `arrid` starts a *fresh* `Relater`
   for every element-identity question and every recursion guard the relater
   owns lives on that struct.
2. `arridcap` (a nesting bound on the identity fast path, falling through to
   the guarded comparison) removes all four crashes and is
   **diagnostic-identical** to the shipped design on every witness and on all
   45 packages except the 12 diagnostics the crashes were hiding.
3. `zod-validator`'s 4.42x is **not `arrid`**. It is array invariance inside
   TypeScript's probe-based **variance measurement** of zod's own generics,
   which `synvar` never reaches because zod ships as `.d.ts`.
   A per-measurement work budget answering *Invariant* (`varhard`) takes it
   to **1.64x wall / 1.63x RSS**.
4. `capnweb`'s new `TS2589` is the **arrays variance table**, not `arrid`.
   Taking `Array` out of the table and letting `arrid` be the sole mechanism
   (`noarrayvar`) removes it, at a cost of **−1 diagnostic**.
5. `zod-openapi`'s test config is the **one remaining budget failure** and it
   is the `instantiationCount >= 5_000_000` work cap, not a depth limit. No
   bound on the relater fixes it. The only measured cure is giving
   third-party `.d.ts` generics a declaration-site variance summary, which
   costs **519 extra diagnostics across 38 of 45 packages**. Not recommended.
6. The round-6 memo decision 4 (`any[]` target acceptance) is **not free**:
   it moves `zod-validator`'s test config from 0.33 s / 100 MB to
   **228 s / 17.5 GB with 3 new `TS2589`**.

---

## 1. Reproduction and trace

Witness, `packages/conform-validator/wit/w1.ts`, 11 lines as in ledger 06
§2.6. Configuration `tsconfig.w1.json`.

| run | rc | wall | RSS | diagnostics | crash |
|---|---|---|---|---|---|
| baseline | 2 | 0.08 | 24 MB | 2 | no |
| `SOUND_EXP=synvar,arrid` | 2 | 2.60 | 1,072 MB | 0 | **yes** |
| `+arridcap` | 2 | 0.09 | 28 MB | 2 | no |

`rc=2` on both the clean run and the crash. **The exit code does not
distinguish them** (tsc exits 2 for "errors found", Go exits 2 for
`fatal error`), and the crash prints *zero* diagnostics. A count-only harness
reads the crash as "0 errors" and a rc-only harness reads it as "has errors".

Stderr, 6,522 lines, `1,578,975 frames elided`:

```
runtime: goroutine stack exceeds 1000000000-byte limit
fatal error: stack overflow
goroutine 1130 gp=0x3acfb04394a0 m=134 [running]:
checker.(*Checker).checkTypeRelatedToEx(0x3acfb33b4a08, 0x3acfb338bd40, 0x3acfb3c067e0, ...)   relater.go:367
checker.(*Checker).checkTypeRelatedTo(...)                                                    relater.go:361
checker.(*Checker).isTypeRelatedTo(...)                                                       relater.go:209
checker.(*Checker).compareTypesIdentical(...)                                                 relater.go:123
checker.(*Relater).structuredTypeRelatedToWorker(0x3acfb5caca80, 0x3acfb0194fc0, 0x3acfb01950a0, ...)  relater.go:4083
checker.(*Relater).structuredTypeRelatedTo(0x3acfb5caca80, 0x3acfb0194fc0, 0x3acfb01950a0, ...)       relater.go:3423
checker.(*Relater).recursiveTypeRelatedTo(0x3acfb5caca80, 0x3acfb0194fc0, 0x3acfb01950a0, ...)        relater.go:3364
checker.(*Relater).isRelatedToEx(0x3acfb5caca80, 0x3acfb0194b60, 0x3acfb0194ee0, ...)                 relater.go:2820
checker.(*Relater).typeRelatedToSomeType(0x3acfb5caca80, 0x3acfb0194b60, 0x3acfb3c067e0, ...)         relater.go:3202
checker.(*Relater).eachTypeRelatedToSomeType(0x3acfb5caca80, ..., 0x3acfb3c067e0)                     relater.go:3234
checker.(*Relater).structuredTypeRelatedToWorker(0x3acfb5caca80, 0x3acfb338bd40, 0x3acfb3c067e0, ...) relater.go:3554
...  the same eleven frames again, relater 0x3acfb5cac9c0, then 0x3acfb5cac900, ...
```

Two facts the trace settles.

- **The type pair does not change.** Every `relater.go:4083` frame carries the
  same source and target, `0x3acfb0194fc0` / `0x3acfb01950a0`; every
  `relater.go:394` frame carries the same element pair,
  `0x3acfb338bd40` / `0x3acfb3c067e0`. It is a two-cycle, not a sequence of
  ever-deeper instantiations.
- **The relater changes every hop.** Receivers `0x3acfb5caca80`,
  `0x3acfb5cac9c0`, `0x3acfb5cac900` descend by `0xc0` per cycle: a new
  `Relater` per identity question.

The cycle is 11 frames and about 7.1 KB of Go stack per hop
(`0x3acfd4e02688` to `0x3acfd4e05e50` spans two hops), so 1.58M frames is
roughly 143,500 iterations and 1.02 GB: exactly the 1e9-byte goroutine limit.

Shape: the element pair is a type and a **union**; one member of that union
relates back through an `Array` reference whose element pair is the original
one. The witness needs all three of hono's route-type accumulation, a zod v4
schema and `arrid` (ledger 06 §2.6 established that two-of-three does not
crash); the cycle itself is only that union edge.

---

## 2. Mechanism

`compareTypesIdentical` (`relater.go:122`) calls `isTypeRelatedTo`
(`relater.go:170`), which for structured types calls `checkTypeRelatedTo`
(`relater.go:361`) → `checkTypeRelatedToEx` (`relater.go:367`), and line 382
is `r := c.getRelater()`.

`getRelater` (`relater.go:2750`) hands out a **pristine** `Relater`, and
`putRelater` (`relater.go:2759`) clears it. Every recursion guard is a field
on that struct (`relater.go:2735-2748`):

| guard | site | what a fresh relater does to it |
|---|---|---|
| `maybeKeysSet` exact-cycle coinduction | `relater.go:3309` | empty: the two-cycle is invisible |
| broadest-equivalent constrained key | `relater.go:3319` | empty |
| `sourceStack`/`targetStack` 100-level backstop | `relater.go:3323` | length 0 |
| `isDeeplyNestedType(..., 3)` expanding flags | `relater.go:3337`, `3343` | stacks empty, never fires |
| `relationCount` work budget | `relater.go:3301` | reset to `(16_000_000 - relation.size())/8` |

So the guard that would have caught this in one line — `maybeKeysSet.Has(id)`
returning `TernaryMaybe` — never sees the repeat, because the repeat happens
one `Relater` down. The identity relation's cache does not help either:
`checkTypeRelatedToEx` writes a result only when the comparison *completes*,
and this one never does, so `isTypeRelatedTo`'s cache probe
(`relater.go:193-199`) misses every time.

The relation is also **not part of the cache key**: `getRelationKey`
(`checker.go:18057`) only sorts the pair by type id when `isIdentity`. That
matters for candidate (a) below.

**Two sibling call sites have the same hole**, both in
`typeArgumentsRelatedTo`:

- `relater.go:4240`, the `Unmeasurable` variance branch — pre-existing
  TypeScript code, `related = r.c.compareTypesIdentical(s, t)` from inside a
  live relater. It rarely fires because `Unmeasurable` variance is rare.
- `relater.go:4265`, the `idfast` experiment, same call in the Invariant
  branch.

`arrid` did not introduce the pattern; it made it fire on **every** mutable
`Array<X>` versus `Array<Y>` pair. The fix routes all three through one
helper (`arridfix.go`), so the root cause is closed once rather than at the
one site the crash names.

---

## 3. Candidates, implemented and measured

All in `arridfix/tsc/internal/checker/arridfix.go`, selected by `SOUND_EXP`,
so one binary measures them all. `identicalFast` returns
`(Ternary, decided bool)`; an undecided answer is **not** a verdict, and the
`arrid` site falls through to the variance table below it, where
`relateVariances` decides invariance inside the caller's own relater with
every guard intact. (`TernaryUnknown` cannot be used as the decline signal:
it is `1`, and the site tests `!= TernaryFalse`, so a decline would read as
"identical".)

| # | candidate | `SOUND_EXP` | four crashing packages | seven sound cases + 41 witnesses | build 45 wall/RSS | spec 45 wall/RSS |
|---|---|---|---|---|---|---|
| — | shipped, unbounded | `arrid` | **4 crashes** | identical (reference) | 4.92 / 192 MB | 34.31 / 4,555 MB, 4 crashes |
| a | identity inside the caller's relater | `arrid,arridrel` | all pass | **identical** | 4.85 / 205 MB | 26.21 / 4,657 MB |
| b | nesting-depth bound, fall through | `arrid,arridcap` | all pass | **identical** | 4.91 / 209 MB | 27.51 / 4,706 MB |
| b′ | in-flight pair set, fall through | `arrid,arridcycle` | all pass | **identical** | — | 2.32 s on typebox alone vs 0.76 for (b) |
| c | drop `arrid`, arrays gate only | `synvar` | all pass | loses `r4-any` | 4.92 / 197 MB | 14.30 / 1,053 MB, −212 diagnostics |
| d | pointer fast path | (in `identicalFast`) | n/a | n/a | **never fires**: `arridPtrHit=0` | same |

Per-package diagnostics on the four formerly-crashing packages are
**byte-identical across (a), (b) and (b′)**, and differ from (c) only on
`conform-validator` (2 diagnostics `arrid` owns).

Notes on each.

- **(a) `arridrel`** swaps `r.relation` to `identityRelation` for the
  duration, so the stacks, maybe-set and work budget are shared. Two things
  must be undone by hand. Because `getRelationKey` omits the relation, an
  identity key can collide with an assignable key the outer walk has in
  flight, so entries the sub-walk leaves on the maybe stack are dropped
  (`resetMaybeStack(maybeStart, 0, false)`) rather than committed under the
  caller's relation, and a `Maybe`/`Unknown` answer is treated as a decline
  rather than as identity. Correct, and the fastest of the three on the spec
  configs, but it reaches into the relater's invariants.
- **(b) `arridcap`** is a single `int` on the `Checker`, default bound 3,
  `SOUND_ARRID_DEPTH` to tune. It bounds *nested fresh relaters*, not type
  depth, so `T[][][]` costs one level per dimension. Cheapest to reason
  about.
- **(b′) `arridcycle`** cuts exactly the observed cycle with an in-flight
  pair set, and is the only candidate that is *slower*: 2.32 s versus 0.76 s
  on `typebox-validator` and 2.22 s versus 0.80 s on `typedriver-validator`,
  from map traffic on every element pair. Rejected on cost.
- **(d)** is worthless: `arridPtrHit` is 0 on every package measured, because
  `isRelatedToEx` already returns early when the two array types are the same
  object, so a pointer-equal *element* pair never reaches the `arrid` site.

### What to answer at the bound: reject, accept, or neither

| answer at the bound | `conform-validator` spec | `typedriver-validator` spec |
|---|---|---|
| fall through to the variance table (default) | 2 | 8 |
| `arridbndreject` — reject | **10** | 8 |
| `arridbndaccept` — accept as identical | 2 | 8 |

**Fall through, and do not guess.** Rejecting invents 8 diagnostics on one
package. Accepting is unsound in principle: it asserts identity without
checking. Falling through hands the question to the mutable-array invariance
the `arrays` gate already implements through `relateVariances`, which decides
it by **mutual assignability** inside the caller's relater. Mutual
assignability is sound for a mutable array — writing a `B` is fine because
`B` is assignable to `A`, reading an `A` as `B` is fine because `A` is
assignable to `B` — so the fallback is the plan's own pre-R4 soundness floor,
not a relaxation of it. §B.2.2 chose identity over mutual assignability for
predictability and cost, not for soundness, which is exactly why degrading to
it at a bound is safe.

For the record: a coinductive *accept* on an **exact** cycle (the
`maybeKeysSet` mechanism) is the standard greatest-fixed-point reading of
equality on recursive types and would be sound; a coinductive accept on a
**depth heuristic** (`isDeeplyNestedType`) is not, because a difference
deeper than the bound is missed. Since falling through costs nothing, there
is no reason to take even the sound version of the risk.

---

## 4. The three slow cases

### 4.1 `zod-validator`, 4.42x wall / 6.25x RSS with zero diagnostics

Gate attribution, build config, median of three (`gateperf.sh`):

| configuration | wall | RSS |
|---|---|---|
| baseline | 0.11 | 32 MB |
| sound, final design | 0.53 | 200 MB |
| **arrays gate off** | **0.11** | **32 MB** |
| `arrid` off, arrays on | 0.54 | 192 MB |
| `synvar` off | 0.52 | 204 MB |
| arrays only (methods off, no `arrid`) | 0.53 | 200 MB |
| `arrid` only (arrays and tuples off) | 0.53 | 200 MB |

**Neither mechanism is the cost; array invariance is, and either mechanism
alone produces all of it.** Counters (`SOUND_STATS=1`), sound versus
arrays-off:

```
variance      n=62  ms=406     ->  n=62  ms=19
relatedToEx   72,919           ->  8,644
argInv        2,786            ->  14
argInv2ndLeg  2,323            ->  12
deepNested    2,339            ->  0
idFastMiss    6                ->  0      (arrid fires six times all run)
synvarSyms    0                ->  0
```

`outerSucc n=185 ms=407` against `variance n=62 ms=406`: **essentially the
whole delta is inside TypeScript's probe-based variance measurement.** Under
invariant arrays each marker-pair comparison runs a second, instantiating leg
per array occurrence, so each of 62 measurements costs about 6.5 ms instead
of 0.3 ms.

`synvarSyms=0` names the reason it is not already fixed: `synvarApplies`
(`synvar.go:130`) returns false for any declaration in a `.d.ts`, and zod v4
ships as `.d.ts`. Syntactic variance never reaches it.

**Fix, `varhard`:** the per-measurement work budget that already exists for
`varsoft`/`varsoft2` (`relater.go:1498-1502`, spent at `relater.go:3266-3284`),
with the **sound** exhaustion answer. `varsoft` and `varsoft2` answer "the
marker instantiations *are* related", which measures the parameter Covariant
and re-opens precisely the `Dog[]`/`Animal[]` hole R4 closes. `varhard`
answers "not related", which combines to **Invariant**: it rejects more and
accepts nothing new. It sets `r.overflow` so every enclosing frame answers
false without consulting or writing the relation cache, and
`checkTypeRelatedToEx` already treats an overflow inside a measurement as the
conservative answer rather than a `TS2589` (`relater.go:395-405`).

| `SOUND_VARCAP` | wall | RSS | diagnostics |
|---|---|---|---|
| baseline | 0.11 | 32 MB | 0 |
| unbounded | 0.53 | 200 MB | 0 |
| 2000 (default) | **0.18** | **52 MB** | 0 |
| 500 | 0.14 | 36 MB | 0 |
| 200 | 0.12 | 28 MB | 0 |

At the existing default of 2000: **1.64x wall, 1.63x RSS, zero
diagnostics** — inside the 2x budget. Cost across the whole monorepo: one
extra diagnostic, `clerk-auth/src/index.test.ts(243,37) TS2769`
(`acceptsToken` not in `PendingSessionOptions`), an ordinary overload
rejection, not a capacity diagnostic.

### 4.2 `capnweb/src/index.ts:52`, the new `TS2589`

Owned by the **arrays variance table**, confirmed by the same attribution:

| configuration | capacity diagnostics |
|---|---|
| baseline | 0 |
| sound, final design | **1** |
| `arrid` off, arrays on | 1 |
| arrays only | 1 |
| **arrays off** | **0** |
| **`arrid` only** | **0** |

Relater work is tiny (647 `relatedToEx` against 520 at baseline, `deepNested=0`,
`overflow=0`), so it is not a relation-walk problem. `--generateTrace` names
the limit exactly:

```
instantiateType_DepthLimit  instantiationDepth=100  instantiationCount=956  typeId=1351
instantiateType_DepthLimit  instantiationDepth=100  instantiationCount=968  typeId=1286
```

`instantiationDepth == 100` (`checker.go:22605`) with fewer than 1,000
instantiations: a genuinely **100-deep chain**, not a work explosion. The
types are `capnweb/dist/index.d.ts` line 80's `R` and line 105's `T`, plus
`keyof T`, inside this declaration set:

```ts
type Result<R> = IsAny<R> extends true ? UnknownResult : ... R extends RpcCompatible<R> ? ... : never;
type ArrayProvider<E> = { [K in number]: MethodOrProperty<E> } & {
  map<V>(callback: (elem: MapCallbackValue<E>) => MapCallbackReturn<V>): Result<Array<V>>;
};
type Provider<T> = MaybeCallableProvider<T> & (T extends ReadonlyArray<unknown> ? ... : { ... } & {
  map<V>(callback: (value: MapCallbackValue<NonNullable<T>>) => MapCallbackReturn<V>): Result<Array<V>>;
});
```

`Provider<T>` contains a mutable `Array<V>` in a method return inside a
recursive conditional type. With `Array` covariant the comparison resolves in
one leg; with `Array` in the invariant variance table it runs a second leg
that instantiates the recursive conditional one more round, and a chain
already near 100 crosses it.

**Fix, `noarrayvar`:** take `Array` out of the sound-invariant variance table
(`isSoundInvariantArrayOrTupleTarget`) and let `arrid` be the sole mechanism
for mutable-array invariance. Mutable tuples keep the table.

This is not a loss of coverage. `arrid` sits *before* the table at the
reference-versus-reference site and does not consult `soundGateOff("arrays")`,
so a marker-pair comparison during the measurement of an enclosing generic
still goes through it: `interface Box<T> { items: T[] }` is still measured
Invariant. Confirmed empirically — `noarrayvar` is **diagnostic-identical to
the shipped design on all 41 witnesses**, including `acc/a18-box-study01` and
`acc/a20-mutable-list`, and across all 45 packages it changes exactly three
diagnostics, all of them `capnweb`'s `TS2589` (1 build, 2 spec) disappearing.
The identity check at the reference site decides the same question without
instantiating.

### 4.3 `zod-openapi`'s test config, 22.7x wall / 14.7x RSS and four `TS2589`

The one case nothing in the relater fixes.

| lever on top of the recommendation | wall | RSS | diag | cap |
|---|---|---|---|---|
| baseline | 0.76 | 308 MB | 0 | 0 |
| recommendation | 15.42 | 3,928 MB | 187 | 4 |
| `+idfast` | 15.26 | 4,040 MB | 187 | 4 |
| `+eitherexpand` | 11.20 | 3,348 MB | 186 | 1 |
| `+idfast,eitherexpand` | 15.11 | 4,568 MB | 186 | 1 |
| `+synvardts` | **0.37** | **124 MB** | 199 | **0** |
| `+synvardts,synvardtsbi` | **0.40** | **124 MB** | **187** | **0** |

CPU profile (`--pprofDir --singleThreaded`, 17.29 s, 119.6 s of samples):

```
80.84%  runtime.gcDrain          (42.02% runtime.(*lfstack).pop)
19.87%  runtime.scanObject
13.50%  checker.(*Relater).isRelatedToEx
13.36%  checker.(*Relater).signatureRelatedTo
```

Allocation profile, 1,910 MB total: `addInheritedMembers` 225 MB,
`newObjectType` 187 MB, `instantiateSymbolTable` 450 MB cumulative,
`getObjectTypeInstantiation` 241 MB, `newArrayTypeMapper` 65 MB. It is not
compute, it is **type-object allocation and the GC that follows**.
`GOMAXPROCS` barely moves it (512 → 15.17 s, 32 → 13.50 s, 8 → 13.73 s), so
the 512 idle GC workers are not the story either.

`--generateTrace` settles which limit fires, and it is **not** the one in
`capnweb`:

```
instantiateType_DepthLimit  instantiationCount=5000000  instantiationDepth=9  typeId=142157
instantiateType_DepthLimit  instantiationCount=5000000  instantiationDepth=8  typeId=142489
...  1,121,092 such events, plus 451,321 recursiveTypeRelatedTo_DepthLimit
```

`instantiationCount >= 5_000_000` at depth 7-9: the **per-expression work
cap** (`checker.go:22605`), reset per source element and per expression
(`checker.go:2303`, `2566`, `7752`). Over five million instantiations for a
single expression, more than a million times over. Four `TS2589` are reported
because the checker deduplicates on `c.currentNode`. Shallow and
astronomically wide: hono's route-type accumulation across hundreds of
`app.openapi(createRoute({...}))` calls in a 3,734-line test file, where each
registration re-instantiates the accumulated route type and array invariance
doubles the instantiating legs.

Only `synvardts` removes it, by giving zod's `.d.ts` generics a
declaration-site variance summary so the marker pairs never need
instantiating at all (`topCalls` 484,224 → 46,119; `relatedToEx` 4,744,053 →
105,788, *below* the baseline's 248,208).

**Its price is why it is not recommended.** Across the 45 packages'
test configs it adds **519 diagnostics in 38 of 45 packages** — the largest
single contributors `inertia` +68, `session` +48, `stytch-auth` +29,
`oauth-providers` +25, `otel` +22 — and 20 on the build configs. Lib must be
excluded or it also breaks `acc/a8-lib-generics`: read syntactically, sound
method contravariance makes `ReadonlyMap<K, V>` invariant in `V` because
`forEach`'s callback takes a `ReadonlyMap<K, V>`, and widening `ReadonlyMap`
is an acceptance case the plan owes. Restoring the declared tier's bivariant
method parameters for `.d.ts` declarations (`synvardtsbi`, `synSkip` on method
parameters) fixes `a8` and brings `zod-openapi` back to the shipped design's
exact 187, but only removes 1 of the 519: the rest come from `synvar` being a
conservative syntactic approximation (`synvarInvSyms` 253 of 363 symbols
against the probe's 51 of 130), not from the method rule.

`eitherexpand` is the only cheap partial: 15.4 → 11.2 s and 4 → 1 capacity
diagnostics, for −1 diagnostic. Still 15x. Not enough to matter.

---

## 5. The recommendation, measured

```
SOUND_OFF=structfallback,recheckfailures
SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard
```

**Diagnostics against the shipped design, all 45 packages, keyed on
file(line,col) and code:** −3 (`capnweb` `TS2589`: `src/index.ts(52,9)` on the
build config, the same plus `src/index.test.ts(62,17)` on the spec config),
+1 (`clerk-auth/src/index.test.ts(243,37) TS2769`), +12 that the four crashes
were hiding. Identical on the seven sound test cases and on all 41 witnesses.

### 45 packages, build configs, 204 files, 19,166 lines

| design | wall sum | peak RSS | diag | capacity | crashes |
|---|---|---|---|---|---|
| baseline | 4.44 | 65.6 MB | 0 | 0 | 0 |
| shipped `synvar,arrid` | 4.92 | 192.5 MB | 71 | 1 | 0 |
| `+arridcap` | 4.91 | 209.0 MB | 71 | 1 | 0 |
| `+arridcap,noarrayvar` | 4.85 | 208.9 MB | 70 | 0 | 0 |
| **recommendation** | **4.45** | **61.5 MB** | **70** | **0** | **0** |

**1.00x wall, 0.94x RSS, no capacity diagnostics.** Passes.

### 45 packages, spec configs, 370 files, 52,361 lines

| design | wall sum | peak RSS | diag | capacity | crashes |
|---|---|---|---|---|---|
| baseline | 10.85 | 323.7 MB | 7 | 0 | 0 |
| shipped `synvar,arrid` | 34.31 | 4,554.8 MB | 329 | 6 | **4** |
| `+arridcap` | 27.51 | 4,706.3 MB | 341 | 6 | 0 |
| `+arridcap,noarrayvar` | 26.36 | 4,698.1 MB | 340 | 4 | 0 |
| **recommendation** | **25.01** | **4,046.9 MB** | **340** | **4** | **0** |
| recommendation excluding `zod-openapi` | **9.31** | **120 MB** | 153 | 0 | 0 |
| baseline excluding `zod-openapi` | 10.10 | 164 MB | 7 | 0 | 0 |

**2.31x wall, 12.5x RSS, 4 capacity diagnostics — fails.** Excluding
`zod-openapi`: **0.92x wall, 0.73x RSS, 0 capacity diagnostics — passes.**
One package of 45 is the entire failure: 15.70 s and 3,952 MB of the 25.01 s
and 4,047 MB, and all four capacity diagnostics.

Worst packages under the recommendation, spec configs:

| package | baseline | recommendation |
|---|---|---|
| `zod-openapi` | 0.75 s / 316 MB | 15.70 s / 3,952 MB |
| `typedriver-validator` | 0.72 s / 164 MB | 0.39 s / 76 MB |
| `zod-validator` | 0.28 s / 80 MB | 0.33 s / 100 MB |
| `mcp` | 0.34 s / 112 MB | 0.33 s / 120 MB |
| `typebox-validator` | 0.64 s / 148 MB | 0.31 s / 64 MB |

### The four formerly-crashing packages, spec configs, median of three

| package | baseline | shipped | recommendation |
|---|---|---|---|
| `conform-validator` | 0.26 s / 88 MB / 0 | **crash** | 0.26 s / 88 MB / 2 |
| `firebase-auth` | 0.20 s / 60 MB / 0 | **crash** | 0.20 s / 56 MB / 2 |
| `typebox-validator` | 0.70 s / 148 MB / 0 | **crash** | 0.31 s / 64 MB / 0 |
| `typedriver-validator` | 0.75 s / 168 MB / 7 | **crash** | 0.36 s / 72 MB / 8 |

All four pass; two are faster than baseline.

### The five original projects, median of three, fresh buildinfo

| project | config | baseline | shipped | recommendation | diag base / shipped / rec |
|---|---|---|---|---|---|
| zod | `tsconfig.lib.json` | 0.18 s / 52 MB | 0.17 s / 44 MB | 0.16 s / 40 MB | 0 / 117 / 117 |
| hono | `tsconfig.build.json` | 0.53 s / 192 MB | 0.42 s / 136 MB | 0.41 s / 140 MB | 0 / 125 / 125 |
| fastify/demo | own | 0.36 s / 128 MB | 0.36 s / 116 MB | 0.34 s / 116 MB | 0 / 4 / 4 |
| redux app | `tsconfig.sound.json` | 0.35 s / 100 MB | 0.33 s / 92 MB | 0.34 s / 92 MB | 0 / 13 / 13 |
| zx | own | 0.19 s / 52 MB | 0.18 s / 48 MB | 0.18 s / 52 MB | 0 / 13 / 13 |

Every project at or below baseline on both axes; no diagnostic changes.
hono's 125 under the round-6 design against the 86 of ledger 05's round-5
prototype is the design's own evolution, not this change: my build reproduces
86 exactly under the round-5 flags.

### Tightening both bounds is free

| setting | build 45 wall / RSS / diag / cap | spec 45 wall / RSS / diag / cap |
|---|---|---|
| `SOUND_VARCAP=2000`, `SOUND_ARRID_DEPTH=3` | 4.45 s / 61.5 MB / 70 / 0 | 25.01 s / 4,047 MB / 340 / 4 |
| `SOUND_VARCAP=500` | 4.36 s / 69.7 MB / 70 / 0 | 24.19 s / 3,695 MB / 340 / 4 |
| `SOUND_ARRID_DEPTH=1` | 4.47 s / 69.7 MB / 70 / 0 | 24.62 s / 4,002 MB / 340 / 4 |

Both tighter settings are **diagnostic-identical** to the recommendation at
`(file, line, column, code)` on all 45 packages under both configurations, and
identical to the shipped design on all 41 witnesses, separately and together.
`zod-validator`'s build config improves from 1.42x to **1.17x wall** and from
1.63x to **1.13x RSS** at `SOUND_VARCAP=500`.

So the rule can take the stricter numbers: **variance budget 500, identity
nesting bound 1.** A bound of 1 means the identity fast path never nests at
all, which is the simplest statement of the rule and is what the crash
demands; nothing in 45 packages or five projects declined even at 3
(`arridDeclined=0` everywhere sampled), so no real code depends on nesting.

### `any[]` target acceptance, round-6 memo decision 4

`arridany` accepts an `Array` pair whenever either element type is `any`.

| scope | recommendation | `+arridany` |
|---|---|---|
| build 45, wall / RSS / diag / cap | 4.45 s / 61.5 MB / 70 / 0 | 4.43 s / 65.6 MB / 62 / 0 |
| spec 45, wall / RSS / diag / cap | 25.01 s / 4,047 MB / 340 / 4 | **241.26 s / 17,902 MB** / 270 / 3 |
| `zod-validator` spec | 0.33 s / 100 MB / 0 cap | **228.36 s / 17,482 MB / 3 cap** |
| `zod-openapi` spec | 15.70 s / 3,952 MB / 4 cap | 4.12 s / 1,408 MB / 0 cap |

It drops 8 build and 73 spec diagnostics, including the acceptance case
`council4-witness/r4-any` (`declare const xs: any[]; const ys: string[] = xs;
ys[0].toUpperCase()`), which is the only witness `arrid` alone catches. And it
moves the cost rather than removing it: 692x on `zod-validator`'s test
config, with 3 new `TS2589`, because a fast rejection becomes a walk through
the whole `any`-typed graph. **Decision 4 should not be taken as written**
without a measurement on a package that uses `any[]` at scale.

---

## 6. Harness rule

Measured facts the rule has to cover.

1. **Exit code alone is not a crash signal.** The clean witness run and the
   crashing one both return `rc=2`. A crash must be detected by
   `fatal error|panic:|^runtime:` in stderr, not by the exit code.
2. **A crash prints zero diagnostics.** `conform-validator` under the shipped
   design: `rc=2`, 0 diagnostics, 2.0 GB. A count-only superset check reads
   that as green.
3. **`tsc -b` under-reports and cannot be substituted for per-package runs.**
   Cold, repo root, `"sound": true` in `tsconfig.base.json`: shipped design
   `rc=2`, 20 diagnostics, then `fatal error: stack overflow`; recommendation
   `rc=2`, 16.35 s, 4.0 GB, 406 diagnostics, 7 capacity, no crash.
4. **The two routes disagree in both directions.** `-b` against the union of
   the per-package `-p` sweeps, keyed on `file(line,col): TScode`: 2 only in
   `-b` (`capnweb/src/index.ts(52,9)` and `src/index.test.ts(62,17)`,
   `TS2589`, under *both* designs), 9 only in `-p` (7 `TS6196` and 1 `TS2322`
   in `typedriver-validator`, 1 `TS2769` in `clerk-auth`). So the primary gate
   passes per-package for `capnweb` while a `tsc -b` adoption still sees two
   capacity diagnostics.
5. **A warm `tsc -b` replays cached diagnostics and is blind to the design.**
   Three designs — round-5, `+arridcap`, the full recommendation — all returned
   **406 diagnostics and 7 capacity** in 1.03-1.44 s on a warm tree, because
   `SOUND_EXP` is not hashed into `.tsbuildinfo`. Any `-b` measurement needs a
   cleared output tree and buildinfo; three back-to-back warm runs are stable
   at 406/7, so the route is idempotent once converged, but a warm number is
   not a measurement of the design under test.

Proposed rule.

> **§J.9 harness.** Every acceptance run records the **exit code**, the full
> **stderr**, wall time and peak RSS per configuration, with a fresh
> `--tsBuildInfoFile`.
>
> A run whose stderr matches `fatal error|panic:|^runtime: ` **fails the
> primary gate**, whatever its exit code and whatever its diagnostic count.
> A crash is never a diagnostic result: the run is discarded, not counted.
>
> The superset check is keyed on `(file, line, column, code)`, not on counts.
> A count-only comparison cannot distinguish a crash, a
> `noEmitOnError`-plus-`composite` cascade, or one diagnostic replacing
> another.
>
> Per-package status is recorded **per configuration**, one
> `-p <config> --noEmit` run each, for every configuration in the project —
> build and test alike. One `tsc -b` run over a monorepo root is **not** a
> substitute: it stops at the first crash, it turns a failed dependency into
> `TS6305` instead of checking the dependent, and its diagnostic set differs
> from the per-package union in both directions. Run both and report both.
>
> A `tsc -b` measurement clears the output tree and every `.tsbuildinfo`
> first. A warm build replays cached diagnostics and reports the same numbers
> for designs that differ.

---

## 7. Recommended R4 rule text

> **R4 (element identity).** When sound mode applies to the declaration under
> check, a mutable `Array<S>` is related to a mutable `Array<T>` only if `S`
> and `T` are the **same type**. Identity, not mutual assignability, is the
> rule: it is the one the reader can predict, it fails in constant time on a
> mismatch, and it never walks `Array`'s own interface. `ReadonlyArray` stays
> covariant; a mutable tuple is invariant in each element slot; an array
> literal with no other live binding keeps the covariant table.
>
> **Mechanism.** The element-identity question is asked of the identity
> relation, and it is asked **without leaving the relater that asked it**. The
> relater owns every recursion guard — the exact-cycle maybe-set, the
> `isDeeplyNestedType` expanding flags, the 100-level stack backstop and the
> per-comparison work budget — and all four are fields on that struct, so a
> nested top-level comparison starts with all of them empty and a type pair
> that reaches its own element type recurses until the Go stack is gone.
>
> **Recursion bound.** The identity fast path does not nest: an
> element-identity question asked from inside another one **declines to
> answer**. (The implementation takes a bound, `SOUND_ARRID_DEPTH`, on nested
> comparisons rather than on type depth; 1 and 3 are diagnostic-identical on
> everything measured, so 1 is the rule.) A declined answer
> is not a verdict: the caller falls through to the invariance decision the
> variance table makes inside its own relater, which compares the element
> types by mutual assignability. Mutual assignability is sound for a mutable
> array, so the fallback is a loss of predictability and nothing else. The
> bound must never be read as "not identical" — that invents diagnostics — nor
> as "identical" — that asserts what was not checked.
>
> **`Array` is not in the variance table.** Mutable-array invariance is
> decided at the reference-versus-reference site by this rule alone. Putting
> an invariant `Array` entry in the variance table as well is redundant, and
> it makes every *measurement* of an enclosing generic run a second,
> instantiating leg per array occurrence, which is what pushes a recursive
> conditional type over the instantiation depth limit. The identity check
> propagates into measured variance on its own, through the marker-pair
> comparison, so `interface Box<T> { items: T[] }` is still measured
> Invariant.
>
> **Variance measurement is bounded.** A probe-based variance measurement
> under sound mode gets a work budget (`SOUND_VARCAP`, 500). On
> exhaustion the measurement answers **Invariant**, the conservative
> direction: it rejects more and accepts nothing new. Answering Covariant
> would re-open the very hole R4 closes for any generic whose measurement is
> too expensive. An exhausted budget is not a capacity diagnostic and is not
> reported to the user.
>
> **`any[]` is not exempt.** An `Array<any>` on either side is compared by the
> same rule. Exempting it drops the `any[]`-to-`string[]` acceptance case, and
> measured on this monorepo it moves cost rather than removing it: one
> package's test configuration goes from 0.33 s and 100 MB to 228 s and
> 17.5 GB with three new capacity diagnostics. Round-6 memo decision 4 needs
> its own measurement before it is adopted.

### Performance gate wording

> **§J.9 performance gate.** Per configuration, against the same project
> compiled without `--sound`, median of three with a fresh
> `--tsBuildInfoFile`: wall time within **2x** and peak RSS within **2x**, with
> an absolute floor of 1 s and 256 MB below which the ratio is not counted.
> Zero new `TS2589`/`TS2859` against baseline, keyed on
> `(file, line, column, code)`. Zero runs whose stderr matches
> `fatal error|panic:|^runtime: `.
>
> The gate is reported **per configuration and per package**, never as a sum.
> A sum hides the shape this round found: 44 of 45 packages at 0.92x wall and
> 0.73x RSS, and one package at 20.9x wall, 12.5x RSS and four capacity
> diagnostics. A single-package failure is a gate failure and is named in the
> report with the limit it hits.
>
> A configuration that fails only through the instantiation work cap
> (`instantiationCount >= 5_000_000`) is recorded as a **capacity** failure,
> distinct from a relation-depth failure: the two have different causes and
> different remedies, and the relater's own bounds do not touch the first.

---

## 8. Confidence and unknowns

**High confidence.**

- The crash mechanism. The trace shows the same type pair and a new relater
  per hop, all five guards are relater fields at named lines, and three
  independent bounds each fix all four packages with identical diagnostics.
- `arrid` is not `zod-validator`'s cost and not `capnweb`'s `TS2589`. Both
  attributions are a clean single-variable sweep with the counters agreeing.
- `capnweb` is `instantiationDepth == 100`; `zod-openapi` is
  `instantiationCount >= 5_000_000`. Both read straight off
  `--generateTrace`.
- `noarrayvar` loses no coverage on the witness sets and changes exactly three
  diagnostics across 45 packages.
- The `any[]` exemption's cost. One package, but a 692x one with new capacity
  diagnostics.

**Medium confidence.**

- Choosing (b) `arridcap` over (a) `arridrel`. They are diagnostic-identical
  everywhere I measured and (a) is 1.3 s faster over 45 spec configs. I prefer
  (b) because it does not swap the relation on a live relater, and the
  relation is absent from the cache key, which makes (a)'s correctness rest on
  two hand-written compensations. If the 5 percent matters, (a) is measured
  and works.

**Not established.**

- **Whether `zod-openapi`'s test configuration can be brought inside budget at
  all without changing declared-tier variance.** I ruled out `idfast`,
  `eitherexpand`, `varhard`, `noarrayvar`, `arridrel` and the depth bounds.
  `synvardts` works and costs 519 diagnostics. I did not try bounding the
  instantiation cap itself, nor narrowing sound array invariance to arrays
  whose element type is reachable from sound-compiled source.
- **Why `capnweb`'s `TS2589` survives `noarrayvar` under `tsc -b` but not
  under `-p`.** It is present under both designs, so it is not caused by this
  change, but I could not isolate it: warm `-b` runs replay cached
  diagnostics, and clearing the output tree needs a recursive delete I was
  asked not to run.
- **The 519-diagnostic figure's composition.** I attributed it to `synvar`
  being a conservative syntactic approximation (`synvarInvSyms` 253 of 363
  against the probe's 51 of 130) and ruled out the method rule as the main
  cause, but I did not classify the 519 by shape.
- **The four other project kinds of ledger 06** (commander, preact, the nest
  starter, class-validator, DefinitelyTyped). I measured only the monorepo and
  the original five.
