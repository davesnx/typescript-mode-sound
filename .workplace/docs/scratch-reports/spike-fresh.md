# spike-fresh: carrying freshness into the relation walk

Scratch build `scratchpad/fresh/tsc` (copy of `scratchpad/vf/tsc`), binaries
`scratchpad/fresh/tsgo-f0` (unmodified rebuild), `tsgo-f1` (trace only),
`tsgo-f2` (the carrier), `tsgo-f3` (the carrier plus the deliberately unsound
variant used as a control). Repository never touched, no Git writes, no
sub-agents. Every run: fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`,
`timeout -s KILL` (300 s, 120 s on the spec sweep), exit code and stderr both
recorded, crash detected by `fatal error|panic:|^runtime:` on both streams,
diagnostic diffs keyed on `(file, line, column, code)`. Harness:
`scratchpad/fresh/r.sh`, `five.sh`, `med.sh`, `perf.sh`, `pkgs.sh`, `dd.sh`,
`key.sh`. `$TMPDIR` unset, no `rm -rf`, no `mv`.

**Line numbers.** Pre-existing code is cited in the pristine
`scratchpad/vf/tsc` tree, so every number lines up with spike-sixth and
the plan. Code this spike added is cited in `scratchpad/fresh/tsc` and is
always named as such.

**Required checks, done before anything else.**

| check | expected | measured |
|---|---|---|
| hono as shipped (`scratchpad/tsgo-sound`, `tsconfig.build.json`) | 86 | **86** |
| hono under the current design (`SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard`) | 125 | **125** |
| my rebuild vs `arridfix/tsgo-fix`, same switches, hono | identical | **byte-identical** |
| full pipeline reproduced (`wT2`: five projects, `vf,tuparr,eoptscope`) | 44/57/2/14/8 = 125 | **keyed-identical, all five** |
| `+propinv` reproduced (`wP`) | 145, +20 | **145, +20, same 20 sites** |

Every number below is measured from that reproduced baseline, so it is
directly comparable with spike-sixth §5.

---

## 1. Why freshness is lost: it is not the relater

**The relater already asks, per level, and gets it right.** The shipped
exemption (`soundvf.go:140` in the pristine `vf` tree) tests the *enclosing source object type* of each
property comparison, and `source` at depth *n* is that level's own object
type. On `const d1: Box = { inner: { v: 'hello' } }` the trace shows depth 1
exempted on the outer literal and depth 2 exempted on the nested literal,
which still carries its own flags. On the must-reject `const inner =
{ v: 'hello' }; const c1: Box = { inner }` the trace shows depth 1 exempted
and depth 2 **firing**, because `inner`'s declared type is the *widened* form
and carries no literal flags. The per-level machinery works.

**What breaks both idioms is widening, outside the relater.**
`getReturnTypeFromBody` calls `c.getWidenedType(returnType)`
(`checker.go:20690`) on every function's inferred
return type. For an object-literal type that reaches
`getWidenedTypeOfObjectLiteral` (`checker.go:18862`), which rebuilds the type
with `c.newAnonymousType(t.symbol, members, …)` and then keeps only two flags:

```go
// checker.go:18883
result.objectFlags |= t.objectFlags & (ObjectFlagsJSLiteral | ObjectFlagsNonInferrableType)
```

so `ObjectFlagsFreshLiteral` (bit 13), `ObjectFlagsObjectLiteral` (bit 7) and
`ObjectFlagsContainsObjectOrArrayLiteral` (bit 17) are all dropped — and
dropped **recursively**, because `getWidenedProperty` (`checker.go:18894`)
widens each property the same way. By the time any comparison runs, the
literal's provenance is gone at *every* level.

Trace, hono's conninfo shape (witness A1, `SOUND_DBG=propinv`; `[-]` means no
literal flags, `[FOC]` means Fresh+ObjectLiteral+ContainsLiteral):

```
[propinv]      d=2 prop=remote src={ remote: { address: string; port: number; }; }[-]
               stack=(x: number) => { remote: {…}; }[-] / { remote: {…}; }[-]
[propinv-fire] d=2 prop=remote st={ address: string; port: number; }[-] tt=Addr[-] id=0
[propinv]      d=1 prop=port   src={ address: string; port: number; }[-]
[propinv-fire] d=1 prop=port   st=number[-] tt=number | undefined[-] id=0
[propinv]      d=1 prop=port   src={ address: string; port: number; }[FOC]   <- the literal's own check, exempted
```

The same literal shape appears twice: once with its flags intact (the
contextual check of the literal expression, correctly exempted, no `-fire`
line) and once widened with no flags (the arrow's return type inside the
variable-initializer comparison, which fires and is what gets reported).

Trace, zod's shape (witness B1): source
`Promise<Res | { status: string; value: Set<unknown>; }>[-]` with the union
member `[-]` — same cause, `finalizeSet`'s own inferred return type widened at
`checker.go:20690`.

**Answer to task 1:** the nested literal's type is already regular *and*
widened when the outer comparison runs; the relater never sees freshness
because it was erased by the return-type inference of the function holding the
literal, not because `propertyRelatedTo` fails to ask.

**Where the source type of a nested comparison comes from:** the property type
of the source object type, via `getTypeOfSourceProperty(sourceProp)`
(`relater.go:4702`). Nested literal freshness *does* survive into the property
type (`getRegularTypeOfObjectLiteral`, `checker.go:28722`, drops only
`FreshLiteral` and keeps `ObjectLiteral`; the flags at depth 2 in the last
trace line above are real) — but only on the path that has not been widened.
Widening is what kills it, and widening is what an inferred return type always
gets.

---

## 2. Option (a) is a no-op, and was always going to be

Implemented as `soundPropSourceFresh` (`fresh` tree, `soundvf.go:229`, `SOUND_EXP=propfreshA`):
skip invariance when the **source property** type carries
`FreshLiteral|ObjectLiteral|ArrayLiteral`. One extra conjunct at
`relater.go:4719`.

| project | `propinv` | `+propfreshA` |
|---|---|---|
| zod | 48 | 48 |
| hono | 71 | 71 |
| fastify demo | 3 | 3 |
| redux app | 14 | 14 |
| zx | 9 | 9 |
| **all** | **145** | **145** |

Keyed diff: empty on all five. Two independent reasons, both visible in the
trace:

1. The flags are `[-]` on the source property type at every one of the eleven
   sites, for the reason in §1.
2. Where they are *not* gone, option (a) is redundant: the same type becomes
   `source` one level down, and the shipped enclosing-object test already
   exempts it there. Option (a) can only ever fire one level *earlier* than a
   test that already exists.

Its soundness argument is fine — a source property type carrying
`FreshLiteral` can only be the type of an object-literal expression inside the
expression under check, because widening and `getTypeOfVariableOrParameterOrProperty`
both destroy the flag before it can become any binding's declared type. It
simply has nothing to do.

---

## 3. Option (b) as briefed cannot fire, and a per-Relater flag is unsafe

The brief's (b) pushes a flag "when the top-level source is a fresh literal".
At hono's site the top-level source is **the arrow function's type**, not a
literal; at zod's it is `Promise<…>`. Neither walk starts at a fresh literal,
so the push never happens. Confirmed by the traces in §1: the source stack's
root is `(x: number) => {…}` and `Promise<Res | {…}>`.

There is a second, harder problem with any per-`Relater` carrier, and it is
**not** the one §B.2 names. §B.2 says a mid-walk relation switch is unsafe
because `maybeKeysSet` and `relationCount` are not keyed by relation. For a
freshness flag inside *one* relation the binding constraint is the relation
cache itself:

```go
// relater.go:3316
id, constrained := getRelationKey(source, target, intersectionState, …)
if entry := r.relation.get(id); entry != RelationComparisonResultNone { … }
```

An answer that depends on walk state not present in `id` poisons every later
walk: a `TernaryTrue` cached by a fresh walk is returned verbatim to a
non-fresh one. That is unsound, not merely imprecise.

**Correcting the plan's own blocker:** keying such a flag needs no new
machinery at all. `getRelationKey` already writes `intersectionState` into the
key (`checker.go:18085`, `b.writeUint32(uint32(intersectionState))`), and
`maybeKeysSet` is keyed on the same `id` (`relater.go:3375`). A third
`IntersectionState` bit would therefore key the relation cache *and* the
in-flight assumption set for free. `relationCount` is per-`Relater`, per walk,
and needs no keying because the relation never changes. So §B.2's deferred
"relation-keyed `maybeKeys`/`relationCount`" — option (c) — is **not** what a
freshness flag needs, and spike-sixth §10 unknown 3 ("they look like the same
blocker") is wrong about that.

I did not build the `IntersectionState` variant, because a better carrier
needs no walk state at all (§4), and because a bit still cannot express the
one thing soundness requires: *which* function produced the value (§4.2).

---

## 4. What I built: freshness carried as a type

`SOUND_EXP=propfresh`. 86 lines of code in `soundvf.go:263-375`, one new
object flag, one new cache kind, one boolean parameter threaded through
`compareSignaturesRelated`.

### 4.1 The mechanism

The carrier is a **type**, not walk state, because types are already the
relation-cache key. At the one place that knows both a function and its return
type — the source side of a signature's return-type comparison — the source
return type is replaced by a copy marked with a private flag. Every row below
is in `scratchpad/fresh/tsc`:

| piece | where |
|---|---|
| `ObjectFlagsSoundFreshReturn = 1 << 31` | `types.go:655` (bit 31 was the only free Object-specific bit) |
| `CachedTypeKindSoundFreshReturn` | `checker.go:135` |
| `soundReturnedLiteralOf(node, fn)` | `soundvf.go:269` — is this literal returned by *this* function? |
| `soundLiteralNodeOf(t)` | `soundvf.go:301` — recover the literal expression from a type |
| `soundFreshReturnView(sig, t)` / `soundFreshView` | `soundvf.go:316` / `:323` — the substitution, union-aware |
| `soundMarkFresh(t)` | `soundvf.go:342` — the memoised marked copy |
| the hook | `relater.go:1811-1816`, inside `compareSignaturesRelated` |
| the relation gate | `relater.go:4978`, `signatureRelatedTo` passes `r.soundVFGate()` |
| the consumer | `soundvf.go:201`, one extra flag in the existing exemption |

`soundLiteralNodeOf` works because every rebuild of an object-literal type
passes the literal's own symbol to `newAnonymousType`
(`createObjectLiteralType` at `checker.go:13456` sets it;
`getRegularTypeOfObjectLiteral` at `checker.go:28720` and
`getWidenedTypeOfObjectLiteral` at `checker.go:18879` both preserve it), so a
widened literal type still names its literal.

`soundReturnedLiteralOf` walks *up* from the literal and accepts only:
parentheses and `satisfies` (transparent), a `return` statement whose
containing function is `fn`, a concise arrow body where the arrow is `fn`, and
`PropertyAssignment` into an enclosing object literal. Everything else —
variable declarations, call arguments, assignment expressions — stops the
walk. The property-assignment step is §B.3's recursive rule expressed
syntactically: `{a: {b: 1}}` in a return position constructs both objects
right there, so both are unaliased at their own level, while `{a: bound}`
leaves `bound`'s own type (never an object-literal type, so never markable) to
be judged on its own merits one level down.

### 4.2 Soundness argument

The claim: a value is safe to widen at level *n* of a source-side comparison
if it was constructed by an object literal that (i) the source signature's own
function returns, and (ii) is reachable from that return expression through
property assignments only.

1. **No binding inside the callee.** By (ii), the literal's only containing
   expression is another returned literal. A binding would require the literal
   to be a variable initializer, a call argument, or an assignment
   right-hand side — each of which ends the upward walk. So nothing inside
   `fn` holds the object when `fn` returns.
2. **No binding from an earlier call.** The literal is evaluated afresh on
   every call to `fn`, so no value from a previous call is the same object.
3. **No binding outside.** The only reference the caller obtains is the one
   the comparison is about, whose static type after the assignment is the
   *target*'s. `§B.3`'s hazard needs a second, narrower-typed reference; there
   is none.
4. **Recursion terminates in non-literal types.** A nested position holding a
   bound value has that binding's declared type, which went through
   `getWidenedTypeOfObjectLiteral` or an annotation, and is not markable, so
   invariance applies there. This is exactly what rejects `§B.3` witness 3.
5. **Purity.** `soundMarkFresh` is memoised per type id under its own cache
   kind, so the same literal always yields the same marked type. The relater
   reads only `objectFlags`. No mutable checker field is consulted (§A.3
   Invariant 1 holds).
6. **Cache correctness.** The marked copy is a *different* `*Type`, so
   `getRelationKey` produces a different key. The fresh answer and the
   non-fresh answer live in different cache entries by construction. No
   keying work, no `maybeKeysSet` change, no second `Relater`.

**Clause (i) is load-bearing, and I measured that rather than asserting it.**
`SOUND_EXP=propfreshT` drops it (`soundvf.go:283,286`), keeping everything
else — i.e. it is what a purely type-level freshness flag would license.
Result: it wrongly accepts exactly one witness, E1:

```ts
function e1other() { return { v: 'hello' } }      // return type: the widened literal
const e1leaked = e1other()                        // a live binding to one of its values
export const e1: GetWide = () => e1leaked         // the arrow's return type is the SAME type object
e1().v = 42
e1leaked.v.toUpperCase()                          // TypeError, confirmed under node
```

`node` on the erased program prints
`TypeError: leaked.v.toUpperCase is not a function`. A flag on a type cannot
distinguish `e1other`'s return type from `e1leaked`'s declared type, because
they are the same type. Comparing the literal's enclosing function against
`sig.declaration` does, and costs one pointer comparison.

### 4.3 What the carrier does not cover

- **Async and generator functions.** The signature's return type is
  `Promise<T>`/`Generator<…>`, whose symbol is not a literal, so nothing is
  marked and the walk into the type argument is not a signature-return step.
- **Helper-call returns** (zod's `finalizeSet(elements)`): the returned value
  is not a literal in this function. §B.3 clarification 4 already decides this
  class is a rejection, so the carrier deliberately leaves it.
- **A literal aliased by an assignment expression inside the return
  expression** (`return { box: (stash = { v: 1 }) }`) is rejected by the
  carrier — the walk stops at the `BinaryExpression`. Note the shipped
  container-level exemption is *more* permissive here and accepts the same
  shape without any function return (`const g1: WideBox = { box: (g1stash = { v: 'hello' }) }`,
  witness G1, accepted both before and after this change, and `node` confirms
  the `TypeError`). That is a pre-existing hole in the shipped exemption, not
  one this carrier introduces, and it needs expression-level alias analysis,
  not a carrier.

---

## 5. Measurement, five projects

Baseline is the reproduced full pipeline (`SOUND_EXP=synvar,arrid,arridcap,`
`noarrayvar,varhard,vf,tuparr,eoptscope`, `SOUND_OFF=structfallback,recheckfailures`,
`--sound`) on the private copies in `scratchpad/vf/work`.

| project | pipeline | `+propinv` | `+propinv,propfresh` | carrier's effect |
|---|---|---|---|---|
| zod | 44 | 48 (+4) | **48 (+4)** | 0 |
| hono | 57 | 71 (+14) | **63 (+6)** | **−8** |
| fastify demo | 2 | 3 (+1) | **3 (+1)** | 0 |
| redux app | 14 | 14 (+0) | **14 (+0)** | 0 |
| zx | 8 | 9 (+1) | **9 (+1)** | 0 |
| **all** | **125** | **145 (+20)** | **137 (+12)** | **−8** |

Increment 2's value-flow half therefore costs **+12, not +20**, and its
false-positive share falls from 55 percent (11 of 20) to 25 percent (3 of 12).

**The eight removed, keyed on `(file, line, column, code)`** — every one a
`TS2322` on a `conninfo` adapter, and nothing else moved anywhere:

```
src/adapter/aws-lambda/conninfo.ts(45,14)        src/adapter/lambda-edge/conninfo.ts(11,14)
src/adapter/bun/conninfo.ts(10,14)               src/adapter/netlify/conninfo.ts(53,14)
src/adapter/cloudflare-pages/conninfo.ts(22,48)  src/adapter/vercel/conninfo.ts(3,48)
src/adapter/cloudflare-workers/conninfo.ts(3,48) src/adapter/deno/conninfo.ts(8,14)
```

**The nine true positives are all kept**, unchanged in file, line, column and
code: hono `middleware/combine/index.ts:49`, `:107`, `request.ts:214`,
`context.ts:685`, `utils/cookie.ts:267`, `middleware/language/language.ts:232`;
zod `types.ts:879`; zx `goods.ts:132`; fastify `routes/api/tasks/index.ts:106`.

### 5.1 Re-classifying spike-sixth's eleven

spike-sixth calls all eleven one class with one cause. Measured here, they are
three classes, and only eight are false positives the design should remove.

| # | sites | verdict |
|---|---|---|
| 8 | hono's `conninfo` adapters | **false positive, removed by the carrier.** The literal is returned by the very arrow whose type is being checked. |
| 2 | zod `types.ts:3806`, `:3808` (`finalizeSet`) | **§B.3 clarification 4's own named, accepted cost.** The value comes out of an unmarked helper call. The plan's stated fix is a verified `fresh` marker on `finalizeSet`, not a weaker default. |
| 1 | zod `types.ts:3679` (`finalizeMap`) | **not reachable by any carrier.** `const finalMap = new Map()` is declared *outside* the async arrow (`types.ts:3678`) and captured by it, so the nested value is held by an enclosing binding. §B.3's alias-count test rejects this correctly on the text; proving the binding dead is the flow work §B.3 already re-costs at §C.2 scale. |

All three zod sites fire on the same property, confirmed by trace:
`prop=value st=Map<any, any>` / `st=Set<unknown>` against `tt=this["_output"]`.

### 5.2 False-negative check

Two suites, keyed diffs.

| suite | `propinv` | `+propfresh` |
|---|---|---|
| `fresh/wit` (`w.ts`, `w2.ts`, `w3.ts`, `w4.ts`; 38 labelled cases) | 25 | **19** |
| `vf/wit` (spike-sixth's 17 §B.2 cases) | 13 | **13**, keyed-identical |

The six the carrier removes from the witness project are the three conninfo
shapes (`w.ts:13`, `:16`, `:21`) and the three must-accept F cases
(`w2.ts:72`, `:75`, `:91`). Every must-reject stays: C1-C4 in `w.ts`, E1-E6
and the mixed-return F5 in `w2.ts`, and all six §B.3 shallow-copy cases in
`w4.ts`.

The brief's own aliasing witness is C1 and it is still rejected:

```ts
const c1inner = { v: 'hello' }
export const c1: Box = { inner: c1inner }   // TS2322 w.ts(83,26), before and after
c1.inner.v = 42
c1inner.v.toUpperCase()                     // TypeError
```

`§B.3`'s three shallow-copy must-rejects are rejected both directly and
through a function return (`w4.ts:10,14,18` and `w4.ts:21,22,23`), so the
carrier does not reopen them in the position it licenses.

### 5.3 Equivalence with the carrier off

| check | result |
|---|---|
| rebuilt binary, pipeline switches only, five projects | **keyed-identical to `wT2`** |
| `propfresh` on, `propinv` off, five projects | **keyed-identical to `wT2`** |
| `propfreshT` vs `propfresh`, witness suite | differs by exactly one site, `w2.ts(22,34)` |

The second row matters: substituting a marked copy changes type identity and
therefore relation-cache keys, and it still produces byte-identical
diagnostics. The copy is inert except through `soundPropInvariant`.

### 5.4 Performance

Median of three, fresh buildinfo per run, `scratchpad/vf/work`.

| project | pipeline | `+propinv` | `+propinv,propfresh` |
|---|---|---|---|
| zod | 0.16 s / 36 MB | 0.18 s / 56 MB | 0.14 s / 40 MB |
| hono | 0.40 s / 132 MB | 0.41 s / 136 MB | 0.40 s / 124 MB |
| fastify demo | 0.35 s / 124 MB | 0.33 s / 120 MB | 0.36 s / 128 MB |
| redux app | 0.36 s / 88 MB | 0.42 s / 100 MB | 0.34 s / 100 MB |
| zx | 0.17 s / 52 MB | 0.25 s / 60 MB | 0.18 s / 52 MB |

All cells inside run-to-run noise on these projects; the carrier allocates one
memoised type per returned literal actually compared, so there is nothing to
measure here. The 45-package monorepo is the real safety check:

| sweep | diagnostics | capacity | crashes | wall sum | wall max | RSS max |
|---|---|---|---|---|---|---|
| `tsconfig.build.json`, 45 pkgs, `propinv` | 40 | 0 | 0 | 5.11 s | 0.25 s | 60 MB |
| `tsconfig.build.json`, 45 pkgs, `+propfresh` | **40** | 0 | 0 | 5.25 s | 0.25 s | 64 MB |
| `tsconfig.spec.json`, 44 finishing, `propinv` | 51 | 0 | 0 | 11.19 s | 0.54 s | 200 MB |
| `tsconfig.spec.json`, 44 finishing, `+propfresh` | **51** | 0 | 0 | 9.66 s | 0.42 s | 136 MB |

Per-package keyed diffs: **0 packages differ** in either configuration.
zod-openapi's spec configuration is killed at the timeout with and without the
carrier, which is spike-sixth §7's pre-existing R4-at-classification-sites
regression and is untouched by this work.

---

## 6. Rule text

### For §B.3, replacing the paragraph that ends "`ObjectFlagsFreshLiteral`/`ObjectFlagsObjectLiteral` is the nearest available carrier and it survives exactly one level"

> **Freshness is carried into the walk as a type, not as walk state, and the
> carrier is installed at one place: the source side of a signature's
> return-type comparison.**
>
> A per-level test on the source object type is already the right test and is
> already implemented; what defeats it is that a function's inferred return
> type is widened before any comparison runs, and widening drops every literal
> flag from the whole tree, recursively. The rule is therefore stated about
> the *literal expression*, and the checker is given a way to see it:
>
> A source-side object type is **fresh at its own level** when it is the
> widened type of an object literal that (a) the function owning the source
> signature returns, and (b) is reachable from that return expression through
> property assignments, parentheses and `satisfies` only. Both halves are
> required. Half (a) alone is unsound: a function's inferred return type is
> also the declared type of any variable bound to one of its results, and no
> flag on a type can tell the two apart — the must-reject program is
> `function mk() { return { v: "hello" } }; const leaked = mk(); const g:
> (() => { v: string | number }) = () => leaked`. Half (b) is the recursive
> half of the alias-count test: a nested literal written in place is
> constructed there and is fresh at its own level, while a nested position
> holding a bound value has that binding's own type, which is never a literal
> type and is therefore judged on its own merits one level down.
>
> Implementation shape, for an implementer: mark a memoised copy of the source
> return type with a private object flag, at the source-return step of
> signature comparison, and let the existing per-level exemption read that flag
> alongside `ObjectFlagsFreshLiteral`. A copy is a distinct type and therefore
> a distinct relation-cache key, so the fresh answer and the non-fresh answer
> cannot collide. Do **not** mark array-literal types: an array literal's
> widened type is interned by element type (`createFinalArrayType`), so a flag
> there would exempt every `T[]` in the program, which is the same interning
> hazard this section already names for evolving arrays.
>
> **Not covered, and stated so rather than left to a reader.** An `async` or
> generator function's return type is `Promise<T>`/`Generator<…>`, whose own
> type is not a literal, so a literal returned from one is not fresh under this
> rule. A value returned by an unmarked helper call is not fresh, by
> clarification 4 above, which is a restatement of the same boundary. A literal
> aliased by an assignment expression *inside* the return expression
> (`return { box: (stash = { v: 1 }) }`) is correctly rejected by this rule,
> but the same shape in a plain object literal
> (`const g: Box = { box: (stash = { v: 1 }) }`) is accepted by the
> container-level exemption and is a real, separate hole that only
> expression-level alias analysis closes.

### For §B.2, replacing the sentence "a safe mid-walk fallback needs `maybeKeys`/`relationCount` keyed by relation"

> A safe mid-walk *relation* switch needs `maybeKeys` and `relationCount` keyed
> by relation, and this plan still declines it. A per-level *rule* variation
> inside one relation is a different and much cheaper question:
> `getRelationKey` already writes `intersectionState` into the key, and
> `maybeKeysSet` is keyed on the same value, so one further `IntersectionState`
> bit keys both caches with no new machinery; `relationCount` is per-walk and
> needs no keying at all because the relation does not change. Either that bit,
> or the type-substitution carrier §B.3 describes, is sufficient. The keying
> work this section defers is not on the critical path for freshness.

### For §K.2, appended to the acceptance criterion

> **Increment 2's value-flow half, measured.** On the five dogfood projects,
> against the fully corrected Phase 1' pipeline (125 diagnostics), property
> invariance at value-flow sites costs **+12**: nine true positives by the rule
> and three residual on zod, of which two are §B.3 clarification 4's own
> accepted "unmarked helper call" class and one needs the flow work §B.3
> already re-costs. The nested-freshness carrier §B.3 specifies removes the
> whole hono `conninfo` class, eight diagnostics, at a cost of 86 lines and no
> measurable time or memory: five projects unchanged within noise, and the
> 45-package monorepo keyed-identical in both its build and spec
> configurations, 0 crashes, 0 capacity diagnostics. Increment 2 does not ship
> without the carrier; without it the false-positive share of its own cost is
> 55 percent and concentrated in one very common idiom
> (`export const x: SomeFnType = (c) => ({ … })`).

---

## 7. What option (c) is still needed for

Nothing on this path. Specifically:

- **Not for the freshness carrier.** It needs no walk state, so it needs no
  keying (§4.2 point 6).
- **Not for a per-level rule variation in general.** The
  `IntersectionState`-bit route keys both the relation cache and
  `maybeKeysSet` for free (§3).
- **Still needed for what §B.2 actually deferred**: switching *relation* mid
  walk, so a nested `.d.ts`-declared substructure could be checked by the
  library's own rule inside a sound-compiled target's comparison. That needs
  per-relation `maybeKeys` and `relationCount`, and this spike found no
  false-positive cost that motivates it — consistent with §B.2's own
  recommendation to fund it only if one is measured.

Three things remain impossible without work that is *not* (c):

1. zod `types.ts:3679`: a nested value held by a captured enclosing binding.
   Needs §B.3's alias-count test with real flow analysis, unified with §C.2.
2. Witness G1 (`{ box: (stash = { v: 1 }) }`): aliasing created inside an
   otherwise fresh literal. Same flow analysis; the container-level exemption
   accepts it today.
3. zod `types.ts:3806`/`:3808`: an unmarked helper call. Needs the `fresh`
   return marker and its verification rule (§B.3), which §M open question 1
   already scopes to a lib-declared list for v1.

---

## 8. Witnesses

All under `scratchpad/fresh/wit/`, one project, `exactOptionalPropertyTypes`
and `strict` on.

| file | contents |
|---|---|
| `w.ts` | A1-A5 the conninfo idiom (concise body, block body, two returns, plus two controls); B1-B4 the Promise/helper idiom; C1-C4 must-reject aliasing; D1-D2 must-accept controls |
| `w2.ts` | E1-E6 attack cases on the carrier (type-level leak, closure capture, bound nested value, assignment inside the return expression, helper call, captured literal); F1-F5 the idiom the carrier exists for, including one mixed-return must-reject |
| `w3.ts` | G1-G2 the pre-existing container-level hole, with a runnable `node` demonstration |
| `w4.ts` | §B.3's own three shallow-copy witnesses, verbatim, each also through a function return |

Two of them were run as erased JavaScript under `node` to confirm the hazard
is real rather than hypothetical: E1 and G1 both print
`TypeError: … .toUpperCase is not a function`.

---

## 9. Confidence and unknowns

**High confidence.** The cause of the eleven false positives is
`getWidenedType` in `getReturnTypeFromBody` (`checker.go:20690`) reaching
`getWidenedTypeOfObjectLiteral` (`checker.go:18862`, flag retention at
`:18884`), traced with a debug print at the gate rather than inferred. Option
(a) is a measured no-op, keyed diff empty on all five. The carrier removes
exactly hono's eight `conninfo` diagnostics and moves nothing else on five
projects and 89 package configurations. The nine true positives are kept at
identical keys. `propfresh` with `propinv` off is keyed-identical to the
baseline on all five, which is what makes the type substitution safe to reason
about.

**High confidence, and the correction to the plan.** Option (c) is not the
blocker spike-sixth §10 unknown 3 thought it was.
`getRelationKey(source, target, intersectionState, …)` already keys on
`intersectionState`, and `maybeKeysSet` shares that key.

**High confidence, and the correction to spike-sixth §5.** The eleven are not
one class. Eight are false positives; two are the plan's own accepted
helper-call cost; one (`types.ts:3679`) is a captured enclosing binding that
§B.3's text rejects correctly.

**Medium confidence.** Whether a maintainer would accept "returned by this
function" as the freshness boundary for a *named* function referenced by value
(witness F4: `const f4: GetWideBox = f4mk`). I argue it is sound — the literal
is fresh on every call and nothing inside `f4mk` binds it — and the carrier
accepts it, but it is a wider licence than the hono idiom strictly needs, and
a reviewer may want it narrowed to function *expressions* at the site. One
`ast.IsFunctionExpression`-family test would narrow it.

**Medium confidence.** The 86-line implementation is a spike, not a shipping
patch. It marks only object-literal types and only at the source-return step;
the symmetric positions a real patch would have to consider (a marked type
reaching `identicalFast`, `TypeToString` in an error chain, subtype reduction
with `propfresh` forced on for every relation rather than only the sound one)
are exercised only to the extent five projects and 89 package configurations
exercise them.

**Unknown.** (1) Whether the idiom generalises: the carrier's whole measured
effect is one library's eight adapters, all written by one author in one
style. A larger corpus could show the idiom is more common (the likely case,
since `export const x: SomeFnType = (c) => ({…})` is how every callback-typed
export is written) or that async variants dominate, in which case the
`Promise<T>` gap in §4.3 matters more than the case that was fixed.
(2) Whether marking array-literal types can be made safe; I did not try,
because `createFinalArrayType` interning is exactly the hazard §B.3 already
names, and no measured site needed it. (3) Whether the `IntersectionState`-bit
route has a hidden cost: several call sites reset `intersectionState` to
`IntersectionStateNone`, which would silently drop a freshness bit — always
conservatively, never unsoundly, but the precision loss is unmeasured because
I did not build it. (4) zod-openapi's spec configuration is still a timeout and
this spike neither improves nor worsens it.
