# Affordable invariance: where method contravariance and array invariance spend their time, and which designs make them cheap

Design research, grounded in measurement. The repository was not modified. All
builds and runs are in the scratchpad.

## 1. Setup

Instrumented copy of `tsc/` at
`.../scratchpad/perf/tsc/`, binary `.../scratchpad/perf/tsgo-b2`, built with
`source .workplace/tools/env.sh; GOFLAGS=-p=16 go build -o ../tsgo-b2 ./cmd/tsc`.

Verified faithful to the repository: `diff -rq` over `tsc/internal` shows
differences only in `checker/checker.go`, `checker/printer.go`,
`checker/relater.go` (the switches and counters below), plus the two
`soundoff.go` files and `pprof.go`. No gate logic differs.

Three switches:

- `SOUND_OFF=<gate>,...` — the existing per-gate bisection switch
  (`arrays`, `methods`, `arraylit`, `unionwrite`, `asnever`, `catchany`,
  `spread`, `eopt`, `strictfamily`, `all`) plus the two fix probes this report
  builds on: `structfallback` (skip the invariance error-elaboration structural
  fallback, `relater.go:3379`) and `recheckfailures` (reuse a cached relation
  failure on the reporting pass, `relater.go:3152`).
- `SOUND_EXP=<experiment>,...` — new: `idfast`, `noinv2`, `eitherexpand`,
  `varord`, `structfirst`, `varcap`, `varsoft`, `varsoft2`, `arrid`, `arridok`,
  `arridany`. Each is described in section 4.
- `SOUND_STATS=1|variances` — new: counters printed to stderr at exit
  (`checker.DumpSoundStats`, called from `cmd/tsc/main.go`), including
  per-outermost-check work and time attribution and per-symbol variance
  measurement cost.

Runners: `.../perf/r.sh` (one run, wall/peak-RSS/diagnostics/counters),
`.../perf/prof2.sh` (same with `--pprofDir`), `.../perf/sweep3.sh` (median of
five over the five projects and seven configurations), `.../perf/w/check.sh`
(the witness set). Raw output in `.../perf/res2`, `res5`, `res6`, profiles in
`.../perf/prof2`.

Caps on every run: `GOMEMLIMIT=24GiB` for zod probes, `8GiB` for the sweep (it
doubles as a collapse canary), wall-clock cap enforced by the runner. Profiles
and counter runs use `--singleThreaded`; the median sweep uses the default
thread count. Both are reported, because they differ: zod's capacity
diagnostic count is 3 single-threaded and 5 multi-threaded, which is the
`c.currentNode` non-determinism of §A.3 Invariant 1 showing up as a diagnostic
difference, not just a timing one.

Naming used throughout:

| label | configuration |
|---|---|
| base | no `--sound` |
| no2gates | `--sound`, array/tuple invariance and method contravariance both off |
| A | `--sound`, all gates, elaboration fallback bounded (`structfallback`) |
| B | plus cached-failure reuse on the reporting pass (`recheckfailures`) |
| V | plus variance measured with the ordinary method rule (`varord`) |
| I | plus array invariance decided by element identity (`arrid`) |

## 2. Question 1: where the time goes under method contravariance alone

zod `tsconfig.lib.json --noEmit --sound`, only the method gate live, the
elaboration fallback bounded, `--singleThreaded`: **7.99 s, 2.14 GB, 32
diagnostics, 3 of them TS2589**. Baseline in the same build: 0.24 s, 60 MB, 0
diagnostics.

### 2.1 The answer barely changes; the work changes 15-fold

Counters, baseline against methods-only+A:

| counter | base | methods only + A | ratio |
|---|---|---|---|
| outermost checks that succeeded | 3865 | 3812 | 0.99x |
| outermost checks that failed | 4012 | 4206 | 1.05x |
| `checkTypeRelatedToEx` calls (incl. nested) | 19730 | 39072 | 2.0x |
| `isRelatedToEx` entries | 47755 | 717843 | 15x |
| `recursiveTypeRelatedTo` entries | 31069 | 522158 | 17x |
| `structuredTypeRelatedToWorker` entries | 13422 | 303052 | 23x |
| `propertiesRelatedTo` | 6463 | 197902 | 31x |
| `signaturesRelatedTo` | 7207 | 364224 | 51x |
| invariant type-argument positions | 14 | 21934 | 1567x |
| ... of which the contravariant leg ran | 12 | 15298 | 1275x |
| symbols whose measured variance has an Invariant position | 7 of 86 | 24 of 88 | — |
| `typeToStringEx` calls | 24 | 1122 | 47x |
| `reportRelationError` calls | 6 | 431 | 72x |

The gate is not finding more errors. It decides almost exactly the same number
of top-level questions (+5% failures) and spends 15 times more relation steps
doing it.

### 2.2 The split the question asks for

Time attributed at the outermost `checkTypeRelatedToEx` (nested calls folded
into their outermost caller, `relater.go:358`):

| bucket | base | methods only + A |
|---|---|---|
| (a) outermost checks that FAIL | 4012 calls, 3 ms, 5474 steps | 4206 calls, 711 ms, 114 074 steps |
| (b) outermost checks that SUCCEED | 3865 calls, 64 ms, 42 281 steps | 3812 calls, 6833 ms, 603 769 steps |
| (c) error rendering | 24 type names | 1122 type names, 431 relation errors |

So **(b) dominates: 85% of the run is inside relations that still return the
same answer they returned before, and take 100x longer to do it.** (a) is real
but small: 0.7 s. (c) is negligible once the fallback is bounded — before
bounding it, `perf-zod.md` §3.1 measured it at 22% of CPU and 83% of live heap,
so A is what moves error rendering from dominant to irrelevant.

### 2.3 What (b) actually is: one variance measurement

`SOUND_STATS=variances` times each real variance computation
(`getVariancesWorker`, `relater.go:1379`, the `stackIndex < 0` branch):

```
VARMEASURE ZodType      ms=5346.2  work=582763  in out [independent] [independent]
VARMEASURE ZodEffects   ms=5345.5  work=582682  in out [independent] [independent]
VARMEASURE ZodOptional  ms=5344.9  work=582636  in out (unreliable)
VARMEASURE ZodArray     ms=5341.6  work=581545  in out (unreliable) [independent]
VARMEASURE ZodUnion     ms=5340.1  work=581155  out (unreliable)
VARMEASURE ZodBranded   ms=1441.1  work=121420  in out (unreliable) [independent] (unreliable)
VARMEASURE ZodCatch     ms=72.3    work=8325    in out (unreliable)
VARMEASURE ZodObject    ms=6.7     work=836     ...
```

These times are inclusive and nested; the outermost is `ZodType` at 5346 ms and
582 763 relation steps, which is **81% of all relation work in the run** and
67-85% of its wall time (the total for depth-1 measurements is 5358 ms). Note
what `in out` means here: `VarianceFlagsInvariant` is `0`
(`types.go:317`), so "Invariant" is the outcome when **both** marker
comparisons fail —
`isTypeAssignableTo(C<sub>, C<super>)` and `isTypeAssignableTo(C<super>, C<sub>)`
at `relater.go:1424-1425`. Measuring Invariant means paying for two failures,
and failure is the expensive direction.

The mechanism, in order:

1. `relater.go:1581` (`methodBivariant`) makes zod's own methods compare their
   parameters contravariantly.
2. `relater.go:1424` therefore measures `ZodType`'s first type parameter as
   Invariant instead of Covariant, and 17 more zod symbols with it.
3. `relater.go:4050` (`typeArgumentsRelatedTo`, the invariant arm) then compares
   every nested type argument in **two** directions instead of one: 21 934
   invariant positions, second leg run 15 298 times.
4. zod's methods return fresh instantiations of the same recursive family
   (`ZodOptional<this>`, `ZodEffects<this, ...>`), so each direction descends
   into another pair of distinct type identities, and the fan-out multiplies.
   The coinductive backstops do fire — 126 839 `maybeKeysSet` hits and 44 564
   `isDeeplyNestedType` cut-offs (`relater.go:3288`) — and they are what keeps
   the number finite, not small.

Profile of the same run without error rendering (`perf-zod.md` §3.2) shows the
identical cycle. Profile of the best full-gate configuration (section 5) shows
what is left when the fan-out is gone: GC 55-76%, relation walk 20-35%,
`resolveStructuredTypeMembers` 11-12%, `isWeakType` 9-10%, `instantiateType`
7.5-10%.

**The headline for question 1: under method contravariance, on zod, the cost is
not the errors and not the reporting. It is one structural variance measurement
of `ZodType`, and the bidirectional type-argument comparisons that measurement's
Invariant answer then imposes on every use site.**

## 3. The general law the measurements obey

Every experiment in section 4 is explained by one rule, and it is the opposite
of the intuition that a stricter rule costs more:

> **Failure prunes, success explores, and a mixture is worse than either.**

- Uniform strictness is cheap per decision: a failed comparison returns
  immediately and the failure is cached globally (`relater.go:3336`, "a false
  result goes straight into global cache").
- Uniform leniency is cheap because comparisons succeed early and never walk
  the members underneath.
- A mixture — some symbols Invariant, some Covariant — walks into the lenient
  parents and then pays for the strict children, repeatedly, with type
  identities that differ at every level so the cache never hits.

Measured instances of the law, all zod, all single-threaded:

| configuration | wall |
|---|---|
| array gate alone, A + B | 11.06 s |
| all gates, A + B (zod's classes uniformly Invariant) | 5.01 s |
| all gates, A + B + V (zod's classes uniformly Covariant) | 9.94 s |
| all gates, A + B + bounded measurement (mixture) | 125 s, 22 GB |

All seven gates together cost **less** than the array gate alone, because
method-driven invariance fails at the type-argument level before the walk
reaches the arrays inside. Any design that makes some of a recursive family
strict and the rest lenient is the worst case.

## 4. Candidates, measured

zod numbers are median of five, default thread count, `GOMEMLIMIT=8GiB`
(`sweep3.sh`), except where marked (st) for single-threaded probes. zod base in
the same sweep: **0.29 s, 84 MB, 0 diagnostics** (base varies 0.20-0.42 s
across sweeps; the sub-second projects vary 2-4x and do not discriminate).

Witness set (`.../perf/w/`, `--strict --sound`, one file each): `g3`
(`Both<T>{produce():T;consume(x:T)}`, ledger 03 G3), `g4` (`BoxOut<out T>` with
`set(v:T)`, G4), `g5a` (`Recur<T>` self-recursive, G5), `g5b` (`NodeA`/`NodeB`
mutual recursion, G5), `g5c` (function-typed property, rejected in both modes),
`direct` (method contravariance with no generics anywhere), and three
must-accepts: `acc-producer` (`Producer<T>{get():T;all():T[]}`), `acc-callback`
(`refine(check:(arg:T)=>boolean)`, net covariant), `acc-same` (identical
instantiation of a fluent self-returning class).

| id | design | site | zod wall | zod RSS | zod diag | zod TS2589/2859 | 4-project diag (hono/fastify/redux/zx) | witnesses | verdict |
|---|---|---|---|---|---|---|---|---|---|
| — | as built | — | >150 s, capped | 24 GB (cap) | none emitted | — | 58/7/13/9 | all kept | unusable |
| — | both gates off | — | 0.54 s | 80 MB | 78 | 0 | 58/4/7/5 | all lost | the sub-flag |
| **A** | bound the elaboration fallback: on an invariant type-argument failure, do not force the structural re-comparison | `relater.go:3379` | 9.82 s | 4.0 GB | 113 | 5 | 58/7/13/9 | all kept | **keep** |
| **B** | reuse a cached relation failure on the reporting pass | `relater.go:3152` | 9.49 s | 4.0 GB | 115 | 5 | 58/7/13/9 | all kept | **keep** (8.4x on the array-only path: 44.9 s to 11.1 s st) |
| C | identity/mutual fast path in the invariant arm, in-flight Relater, no fresh one (`idfast`) | `relater.go:4050` | 7.66 s (st, methods only) vs 7.99 | 2.6 GB | 32 | 3 | not run | all kept | **reject**: 3017 hits against 29 856 misses, more work and more memory |
| C' | second (contravariant) leg with `reportErrors=false` (`noinv2`) | `relater.go:4053` | 10.01 s (st) vs 7.99 | 2.1 GB | 32 | 3 | not run | all kept | reject, no win |
| **D-ord** | variance measured with the ordinary (bivariant-method) rule; contravariance applies to the relation, never to measurement (`varord`) | `relater.go:1581` + `getVariancesWorker` | 6.24 s with A+B; **0.31 s (st)** methods-only | 2.1 GB | 90 | **0** | 58/7/13/9 | **loses g3, g5a, g5b**; keeps g4, g5c, direct | **keep as a scoped rule** |
| D-cap | bounded sound measurement, conservative Invariant on exhaustion (`varcap`, budget 200/2000) | `relater.go:358` | >200 s, capped | 24 GB | none | — | — | — | **refuted**, mixture |
| D-soft | bounded sound measurement, optimistic fallback, `TernaryMaybe` (`varsoft`) | `relater.go:3243` | 110-134 s (st) | 22 GB | 94 | 7 | — | all kept | **refuted**, mixture; 12.6M relation steps |
| D-soft2 | same, `TernaryUnknown` so nothing is cached, forced Covariant on exhaustion (`varsoft2`) | `relater.go:3243` | 122-125 s (st) | 22 GB | 94-95 | 7 | — | all kept | **refuted**, identical numbers |
| E | earlier coinductive cut-off: `expandingFlags != 0` instead of `== Both` (`eitherexpand`) | `relater.go:3296` | >200 s, capped | 24 GB | none | — | — | — | **refuted**: `Maybe` is not cached, so the walk repeats |
| F1 | no variance shortcut at all under sound for sound-declared generics; compare structurally (`structfirst`) | `relater.go:4014` | >200 s, capped | 24 GB | none | — | — | all kept | **refuted**, and it is the correct-answers design |
| **F2** | array/tuple invariance decided by element-type **identity**, not mutual assignability (`arrid`) | `relater.go:4014` | 10.01 s with A+B; **2.48 s (st)** arrays-only+A+B (from 11.06) | 4.0 GB | 122 | 5 | 58/**4**/13/**13** | all kept | **keep**, with the caveat in 4.2 |
| F2' | identity as a success-only fast path, answers unchanged (`arridok`) | same | 6.38 s (st) arrays-only vs 11.06 | 1.9 GB | 12 | 0 | not run | all kept | partial: half the win, no semantic change |
| F2'' | identity plus an `any`-element carve-out (`arridany`) | same | 14.17 s (st) arrays-only | 3.8 GB | 14 | 0 | not run | all kept | **reject**: leniency explores |
| **A+B+V+I** | all four kept items | — | **2.21 s** | **812 MB** | 117 | **0** | 58/4/13/13 | loses g3, g5a, g5b | **recommended** |

### 4.1 Candidate A changes no answer, only messages

`relater.go:4098-4107`: when `varianceCheckFailed` is set, a **successful**
structural comparison is discarded and `false` is returned anyway ("use variance
error (there is no structural one) and return false"). The forced walk therefore
cannot change the verdict of the comparison it elaborates. It does change which
diagnostics survive, because the walk consumes `relationCount` and nesting
depth: on zod, TS2859 goes to 0 and TS2589 from 9 to 5 while TS2344 rises from 5
to 21, as errors previously buried under a capacity failure surface. On the four
other projects the diagnostic set is byte-identical with and without it.

Message quality, `Dog[]` into `Animal[]`:

```
fallback on  (as built):
  error TS2322: Type 'Dog[]' is not assignable to type 'Animal[]'.
    Types of property 'concat' are incompatible.
      ... Type 'ConcatArray<Animal>' is not assignable to type 'ConcatArray<Dog>'.
        The types returned by 'slice(...).pop()' are incompatible between these types.
          Type 'Animal | undefined' is not assignable to type 'Dog | undefined'.
fallback bounded (A):
  error TS2322: Type 'Dog[]' is not assignable to type 'Animal[]'.
    Property 'bark' is missing in type 'Animal' but required in type 'Dog'.
with F2 as well:
  error TS2322: Type 'Dog[]' is not assignable to type 'Animal[]'.
```

A is a straight improvement for arrays: it deletes exactly the
`concat`/`slice(...).pop()` chain ledger 05 §5.11 complains about. It is a small
loss for a user generic: `Both<Dog>` into `Both<Animal>` loses the
"Types of property 'consume' are incompatible" line and keeps only the
type-argument mismatch. Both cases want the dedicated message §B.7 describes,
naming the invariant position — one new diagnostic message, not new machinery.

### 4.2 Candidate F2 is cheaper because it is stricter, and it is not a pure tightening

Identity of the element types replaces two assignability walks. On a mismatch it
answers in one cached identity comparison instead of two structural failures,
which is where the 4.5x on the array-only path comes from (11.06 s to 2.48 s st).

It changes answers in both directions:

- **+27 on zod, +4 on zx**: all `any`-element arrays, for example
  `error TS2322: Type 'any[]' is not assignable to type 'string[]'` at
  `zx src/core.ts(170,3)`. Mutual assignability accepts these because `any`
  relates both ways; identity rejects them. They are genuinely unsound
  (`const xs: any[] = [1]; const ys: string[] = xs` gives `ys[0]` a number), so
  under sound mode's own premises they are true positives with an adoption cost,
  not false ones. Exempting `any` costs the whole win (F2'', 14.17 s).
- **-3 on fastify-demo**: the three knex `DeferredKeySelection` diagnostics
  ledger 05 classifies as false positives disappear. Hypothesis, not verified:
  one assignability leg on those types hits a recursion or depth limit and
  answers false, where the identity relation short-circuits on reference
  identity. This must be explained before F2 ships, because it is an answer
  changing in the lenient direction.

## 5. Recommended design

Four changes, in this order. Each is small, each was measured.

**R1 (= A). Bound the invariance elaboration fallback.** At
`relater.go:3379`, when the failing type-argument comparison sits under an
Invariant position and errors are being reported, do not force the structural
re-comparison; report the two argument types with a dedicated message naming the
invariant position. Rule text: *the explanation path for invariance never
re-derives the relation; it reports the two type arguments that failed and the
position that made them invariant.* Answer-preserving by construction
(§4.1). Better array messages. Required by everything else.

**R2 (= B). Reuse a cached relation failure on the reporting pass.**
`relater.go:3152`. Rule text: *a cached failure is authoritative while
elaborating; the elaboration uses the recorded failure rather than re-deriving
it.* Messages lose some depth on re-reported failures. 8.4x on the array path
(44.9 s to 11.1 s single-threaded, confirming council v3's independent
measurement).

**R3 (= D-ord). Method contravariance applies to relations, never to variance
measurement.** Rule text: *under `--sound`, a method-syntax member's parameters
are compared contravariantly in every type relation, except inside
`getVariancesWorker`'s marker comparisons, which keep TypeScript's
method-bivariant rule. Declaration-site variance stays what it is without sound
mode; sound strictness is applied by the comparison the variance summary stands
in for.* This is the "cheaper partial rule" the brief asks about, and it is the
single largest lever measured anywhere in this investigation: methods-only goes
from 7.99 s / 2.14 GB / 3 capacity diagnostics to **0.31 s / 68 MB / 0**, which
is baseline.

Justification beyond cost: variance measurement is classification, exactly like
the narrowing and conditional-`extends` cases §C.1 and §F.4 already exclude, and
like the `in`/`out` annotation check at `checker.go:2688` which is a separate
code path and keeps working (witness `g4` still reports TS2636 under R3).

What R3 gives up, precisely: an unsoundness that is witnessed **only** through a
type parameter of the *same* generic, where the contravariant occurrence is not
reached by any other comparison. That is witnesses `g3`, `g5a`, `g5b` — ledger
03's G3 and G5. It keeps G4, keeps the function-typed-property case (`g5c`), and
keeps direct method contravariance on non-generic method-bearing objects
(`direct`), which is the case §B.1 is actually about.

**R4 (= F2). Array and tuple invariance decided by element-type identity.**
Rule text: *for a mutable `Array` or mutable tuple target under sound mode, the
element types must be identical, not merely mutually assignable; a fresh array
literal keeps its existing exemption.* Cheaper and stricter (§4.2). Ship it with
the fastify regression in §4.2 explained first.

### Measured result of R1-R4 together

Median of five, default threads, `GOMEMLIMIT=8GiB`:

| project | base wall | base RSS | R1-R4 wall | R1-R4 RSS | base diag | R1-R4 diag | new TS2589/2859 |
|---|---|---|---|---|---|---|---|
| zod v3.23.8 | 0.29 s | 84 MB | 2.21 s | 812 MB | 0 | 117 | 0 |
| hono v4.13.8 | 0.17 s | 24 MB | 0.17 s | 28 MB | 0 | 58 | 0 |
| fastify demo | 0.35 s | 124 MB | 0.42 s | 124 MB | 0 | 4 | 0 |
| redux app | 0.59 s | 168 MB | 0.72 s | 148 MB | 0 | 13 | 0 |
| zx | 0.26 s | 76 MB | 0.16 s | 52 MB | 0 | 13 | 0 |

Single-threaded, the same configuration is 1.41 s / 592 MB on zod.

Against the plan's acceptance criterion (§A.3 Invariant 2):

- **Primary gate (no new TS2589/TS2859): PASSES on all five projects.** This is
  the first configuration measured anywhere in this work that does. As built the
  run does not finish; with R1+R2 only, zod emits 5 capacity diagnostics.
- **Secondary gate (within 2x, or base + 0.3 s): PASSES on the four
  applications, FAILS on zod at 7.6x wall and 9.7x peak RSS.** It also misses
  the 5x stretch, by about 50%. From >150 s and 24 GB to 2.21 s and 812 MB is
  three orders of magnitude, and it is still not 2x.

## 6. Question 4: the decision, and the sub-flag trade-off

**Can the two gates reach the plan's budget? No.** Not with any combination
measured here, and the residual is not an amplifier that one more branch
removes. After R1-R4 the zod profile is GC-bound over ordinary work: relation
walk 20-35%, `resolveStructuredTypeMembers` 11-12%, `isWeakType` 9-10%,
`instantiateType` 7.5-10%, with 1.9M relation steps against 48k at baseline. The
remaining cost is the checker answering 4x as many questions because a stricter
relation makes upstream retries (overload resolution, union matching) ask more of
them: 83k top-level checks against 20k, 79k of which fail.

**The sub-flag boundary should not be "both gates off".** The measured ledger
says the boundary belongs one level in:

| what is switched off | zod | hono | fastify | redux | zx | witnesses lost |
|---|---|---|---|---|---|---|
| nothing (R1-R4) | 117 diag, 2.21 s | 58, 0.17 s | 4, 0.42 s | 13, 0.72 s | 13, 0.16 s | g3, g5a, g5b (from R3) |
| the array gate too | 85 diag, 0.21 s (st) | 58 | 4 | 7 | 5 | all array/tuple cases |
| both gates (today's sub-flag proposal) | 78 diag, 0.54 s | 58 | 4 | 7 | 5 | every witness |

Two things this makes concrete:

1. **The generic-variance half of the method gate costs the most and finds the
   least.** On the current prototype and the current dogfood checkouts, the
   method gate produces **zero** diagnostics on hono, fastify-demo, redux-app
   and zx, and 30 on zod which are all false positives of the invariance it
   induces (19 TS2344 such as `Type 'this' does not satisfy the constraint
   'ZodTypeAny'`, 8 TS2322 such as `Type 'ZodNever' is not assignable to type
   'ZodTypeAny'`, 3 TS2589). Switching R3 on loses exactly G3, G5a, G5b, three
   synthetic witnesses, and nothing else measurable.
2. **The array gate is where the real-project value is**: all 13
   gate-attributable diagnostics on the four applications are array or tuple
   invariance (fastify 3, redux 6, zx 4, hono 0), and after R4 that becomes
   fastify 0, redux 6, zx 8, hono 0. It is also, after R3, the whole remaining
   cost: with the array gate off, R1-R4 on zod is 0.21 s, which is baseline.

So if a sub-flag is needed, put it on **array and tuple invariance alone**
(`--soundArrays`, on by default, off for a project that cannot pay 7.6x on a
zod-class library), and ship the method gate always-on in its R3 form, which is
free. That is the inverse of the sub-flag §M currently contemplates, and it
follows from the measurement: the expensive gate is the one with the real
findings, and the valuable-looking gate is free once it stops measuring
variance.

**A cheaper partial array rule, if even that is too much.** R4's own numbers
say the lever is failure cost, so the remaining knob is where invariance
applies: mutable `Array`/tuple targets whose declaration is sound-compiled, at
value-flow sites only (item 4's sixth relation), with identity semantics. The
sixth relation removes the classification sites — the 16 TS2344 constraint
failures on zod are exactly such sites — so items 4 and 6a/6b are not
independent: **landing item 4 first should be re-measured before any sub-flag
decision is taken**, because it removes a class of diagnostics and a class of
comparisons that this investigation still pays for.

## 7. Confidence and unknowns

High confidence:

- The attribution in section 2. Direct counters, single-threaded, reproduced
  three times within 4% (7.99, 8.28, 8.31 s), and the per-symbol variance
  measurement times come from timing the exact branch that computes them.
- That candidate A cannot change a verdict (`relater.go:4098-4107`), and that it
  does change which diagnostics get reported.
- R3's cost and its exact soundness loss: 0.31 s against 7.99 s, and the witness
  table (`g3`, `g5a`, `g5b` go clean; `g4`, `g5c`, `direct` still report).
- The refutations: D-cap, D-soft, D-soft2, E and F1 were each built and run, not
  reasoned about. F1 is the design with the correct answers and it does not
  finish in 200 s.
- The law in section 3, from four independent configurations including the
  counter-intuitive one (all gates cheaper than the array gate alone).

Medium confidence:

- The 2.21 s figure for R1-R4 on zod. Median of five, but zod's own baseline
  ranges 0.20-0.42 s across sweeps on this shared host, so the ratio is 5x-11x
  depending on which baseline you take. The single-threaded pair (1.41 s against
  0.24 s) gives 5.9x.
- R4's net diagnostic effect. +27 on zod, +4 on zx, -3 on fastify. The additions
  are `any`-element arrays and defensible; the three removals are not yet
  explained.

Unknowns, in the order they should be closed:

1. **hono does not reproduce.** Ledger 05 §3.2 records 86 diagnostics with 28
   from the two gates (14 narrowing, 10 array invariance, 4 method
   contravariance). This build gives 58 with **0** from either gate, with both
   binaries (mine and the earlier `tsgo-bisect`), with and without
   `--skipLibCheck false`. The dogfood checkout's `tsconfig.base.json` was
   modified at 18:41 by another session and now sets `skipLibCheck: true`. The
   sub-flag ledger in section 6 rests on this, so the hono measurement needs
   re-establishing before the decision is final. The four contravariance
   diagnostics the ledger attributes to hono's `EventProcessor` hierarchy are,
   in this build, two TS2345 on `E["headers"]` constraints and two TS100070
   union writes in the same file, all present with both gates off.
2. **fastify's three lost diagnostics under R4** (§4.2).
3. **The truncated-measurement cache.** D-soft2 showed that returning
   `TernaryUnknown` avoids caching optimistic entries and still explodes, so the
   bounded-measurement family is dead for a different reason than cache
   poisoning; but if anyone revisits it, note that a truncated comparison in this
   relater cannot avoid influencing the global cache through its parent frames
   (`relater.go:3336`).
4. **Interaction with item 4 (the sixth relation).** Everything here was
   measured with the shipped `c.currentNode` gating. 16 of zod's 21 TS2344 are
   classification sites that item 4 removes, and `maybeKeysSet` and
   `relationCount` are not relation-keyed (council v3 blocker 3), so the numbers
   in section 5 will move when item 4 lands. Re-measure then.
5. Not measured at all: incremental or watch builds, the LSP path, `Map`/`Set`
   declared-site invariance (§B.6 fix 7) under R3, and any project larger than
   zod.
