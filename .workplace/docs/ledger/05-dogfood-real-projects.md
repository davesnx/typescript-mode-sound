# Ledger 05: dogfood the `--sound` prototype on real projects

Date: 2026-09-17. Read-only measurement. Five real projects, real
`node_modules`, their own `tsconfig.json` where this build accepted it.
Binary under test: `scratchpad/tsgo-sound`, `Version 7.1.0-dev`, built from
this checkout. Baseline is the same binary without `--sound`.

---

## Summary

1. All five projects type-check clean on the baseline. Under `--sound` they
   report 231 new diagnostics over 38,229 lines, 6.0 per 1000 lines.
2. 142 of the 231 (3.7 per 1000) come from the forced strict family, almost
   all from `exactOptionalPropertyTypes`, which the prototype already
   forces although the plan schedules it for Phase 2.
3. Only 90 of the 231 (2.4 per 1000) come from a real sound gate.
4. Of those 90 I judge 13 true positives (14 percent) and 77 false
   positives (86 percent).
5. The largest false-positive class is the checker running out of capacity.
   34 diagnostics in zod, all TS2859 or TS2589, are not soundness findings.
6. The second largest is `Array.isArray`. Under `--sound` the negative
   branch of an array type guard no longer removes the array member. 14
   hono diagnostics, from 58 `Array.isArray` calls in 32 files.
7. Array and tuple invariance ignores the `.d.ts` trust boundary, so user
   code that hands its own array to a library-declared array parameter is
   rejected. 17 diagnostics.
8. False positives cascade. In the React app one rejected `configureStore`
   call degraded `AppDispatch` and produced 4 more errors in 3 files.
9. zod cannot be adopted today at any effort. `--sound` needs 1386 seconds
   and 209 GB peak resident memory on 6,338 lines, against 0.19 seconds and
   53 MB on the baseline.
10. Two correctness gaps, each with a runtime-crashing witness `--sound`
    accepts: tuple invariance never fires, and `Map`, `Set` and `Record`
    keep their mutation holes.

---

## 1. Method

For each project, from the project root:

```
npm install --cache <scratch>/npm-cache --no-audit --no-fund --ignore-scripts
<bin> -p <tsconfig> --noEmit                              # baseline
<bin> -p <tsconfig> --noEmit --sound                      # sound
<bin> -p <tsconfig> --noEmit --exactOptionalPropertyTypes # isolation run
```

`<bin>` and all clones live under
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/`:
the binary is `tsgo-sound`, the clones are in `dogfood/`, raw compiler
output in `dogfood/out/`, probe programs in `dogfood/probe/`.

**Separating the strict family from the sound gates.** `--sound` forces
nine options on. `GetStrictOptionValue`
(`tsc/internal/core/compileroptions.go:295`) returns true for the whole
strict family, and `tsc/internal/checker/checker.go:939-942` also forces
`exactOptionalPropertyTypes`. No flag turns them off while `--sound` is on.
So I also ran the baseline plus `--exactOptionalPropertyTypes` alone. Every
project already sets `strict: true`, so that is the only strict-family
change that matters, except in zod which sets
`strictPropertyInitialization: false` (its isolation run adds that flag
too). "Sound-gate diagnostics" below is the set difference: present under
`--sound`, absent in the isolation run, computed with `comm` over
`file(line,col): error TScode` keys.

**Line counts** are `wc -l` over the exact program file set,
`node_modules` excluded, confirmed with `--listFiles`.

**Config changes I had to make.** Two projects use options this
TypeScript 7 build has removed, so the baseline aborted before checking
anything. A team cannot start without this edit. zod trips on
`downlevelIteration` (TS5102) and `moduleResolution: node10` (TS5108); I
wrote `tsconfig.sound.json` with `module: esnext` and
`moduleResolution: bundler`, plus `tsconfig.lib.json` to exclude tests and
benchmarks. The redux app trips on `esModuleInterop: false` (TS5108),
`baseUrl` (TS5102) and TS5090 on the non-relative `paths` entry; I wrote
`tsconfig.sound.json` with `paths: {"@/*": ["./src/*"]}` and
`types: ["vite/client"]`. hono, fastify/demo and zx ran on their own config
unchanged.

---

## 2. Projects and headline numbers

| Project | Kind | Commit | Lines | tsconfig |
|---|---|---|---|---|
| colinhacks/zod v3.23.8 | Generics-heavy library | `ca42965df46b2f7e2747db29c40a26bcb32a51d5` | 6,338 | written |
| honojs/hono v4.13.8 | Generics-heavy framework | `098e11912ab244c5c33931de007f04dc8e3c2929` | 25,979 | own (`tsconfig.build.json`) |
| fastify/demo | Node service | `5cd560125b3c2f0d42192bc7f493e8e3b9e75e52` | 1,550 | own |
| reduxjs/redux-essentials-example-app, branch `tutorial-steps-ts` | React application | `ec4657debf4e516a88bb91839fcc894d735a5a2e` | 1,491 | written |
| google/zx | CLI and tooling | `65fc542d88baac578967e22bea28cb610976578c` | 2,871 | own |

I added hono after zod turned out to be unmeasurable in normal time, so
slice (a) has a usable data point either way.

| Project | Base | Sound | Strict family | Sound gates | Sound /1000 | Gates /1000 |
|---|---|---|---|---|---|---|
| zod | 0 | 117 | 76 | 41 | 18.5 | 6.5 |
| hono | 0 | 86 | 51 | 35 | 3.3 | 1.3 |
| fastify/demo | 0 | 7 | 4 | 3 | 4.5 | 1.9 |
| redux app | 0 | 13 | 6 | 7 | 8.7 | 4.7 |
| zx | 0 | 8 | 5 | 4 | 2.8 | 1.4 |
| **All** | **0** | **231** | **142** | **90** | **6.0** | **2.4** |

zx also **loses** one diagnostic under `--sound` that the isolation run
reports (3.5). `--sound` is not a superset of the options it forces on.

| Project | Base wall | Base RSS | Sound wall | Sound RSS |
|---|---|---|---|---|
| zod | 0.19 s | 53 MB | 1386 s | 209 GB |
| hono | 0.44 s | 221 MB | 0.47 s | 209 MB |
| fastify/demo | 0.37 s | 123 MB | 0.39 s | 127 MB |
| redux app | 0.37 s | 98 MB | 0.37 s | 94 MB |
| zx | 0.21 s | 37 MB | 0.18 s | 53 MB |

Four of five projects show no cost; zod shows 7300x time and 4100x memory.

---

## 3. Per project

### 3.1 zod v3.23.8, 6,338 lines, generics-heavy library

```
cd zod
<bin> -p tsconfig.lib.json --noEmit                       # 0,   0.19 s, 53 MB
<bin> -p tsconfig.lib.json --noEmit --sound               # 117, 1386 s, 209 GB
<bin> -p tsconfig.lib.json --noEmit \
      --exactOptionalPropertyTypes --strictPropertyInitialization   # 76, 0.22 s
```

Codes: TS2379 60, TS2859 20, TS2375 17, TS2589 9, TS2344 5, TS2322 3, then
TS2394, TS2345 and TS100071 once each. 110 of the 117 are in `types.ts`.

| Class | Count | Verdict |
|---|---|---|
| Checker capacity (TS2859, TS2589, and the TS2344 errors that follow) | 34 | False positive. Not a soundness statement. |
| `as never` ban (TS100071) | 1 | True positive. Works as designed. |
| Other relation errors (TS2322, TS2345, TS2394, 2 late TS2375) | 6 | Unclassified. The capacity failures upstream make the types unreliable. |

```
src/types.ts(433,26): error TS2859: Excessive complexity comparing types 'ZodNullable<this>' and 'ZodTypeAny'.
src/helpers/partialUtil.ts(39,15): error TS2589: Type instantiation is excessively deep and possibly infinite.
src/helpers/partialUtil.ts(41,11): error TS2344: Type '{ [k in keyof T["shape"]]: ZodOptional<DeepPartial<T["shape"][k]>>; }' does not satisfy the constraint 'ZodRawShape'.
```
Verdict: false positives. The baseline compares the same types and resolves
the same `DeepPartial` in 0.19 seconds. The constraint error is downstream
of the checker giving up on the instantiation.

```
src/types.ts(5301,22): error TS100071: Sound mode: 'never' is not a valid type assertion target.
```
Verdict: true positive, the rule working as designed. The blocker matters
more than the counts. During the sound run the process
holds 1400 to 2500 percent CPU and grows resident memory steadily: 9 GB at
12 s, 17.3 GB at 36 s, 25.6 GB at 60 s, 209 GB at the end. Baseline peak is
53 MB. Cause, from the source: `getVariances` (`relater.go:1317-1334`)
short circuits arrays and tuples to a cached covariant table, with the
upstream comment "Arrays and tuples are known to be covariant, no need to
spend time computing this". Under `--sound` that path calls
`getSoundInvariantArrayVariances`, which allocates a fresh
`[]VarianceFlags` on every call, is not memoised, and returns invariant.
Invariance then forces a two-direction structural comparison of the whole
`Array` interface (`concat`, `pop`, `slice`, `reduce`), which recurses
through zod's mutually recursive generic types. Every array diagnostic in
the other four projects shows the same descent into `concat(...)` and
`slice(...).pop()`, so this is one mechanism, not two.

### 3.2 hono v4.13.8, 25,979 lines, generics-heavy framework

```
cd hono
npm install --legacy-peer-deps ...                              # plain install fails, 5.12
<bin> -p tsconfig.build.json --noEmit                           # 0,  0.44 s
<bin> -p tsconfig.build.json --noEmit --sound                   # 86, 0.47 s
<bin> -p tsconfig.build.json --noEmit --exactOptionalPropertyTypes  # 51
```

35 sound-gate diagnostics:

| Class | Count | Verdict |
|---|---|---|
| Array type-guard narrowing lost | 14 | False positive |
| Array or tuple invariance | 10 | False positive (6 inspected, 4 share the pattern) |
| Method contravariance | 4 | True positive |
| `as never` ban (TS100071) | 4 | True positive, but the fix is `unsafeCast` |
| Union write (TS100070) | 3 | True positive |

```
src/helper/ssg/ssg.ts(122,5): error TS2322: Type 'BeforeRequestHook[] | BeforeRequestHook' is not assignable to type 'BeforeRequestHook'.
src/middleware/cache/index.ts(46,45): error TS2339: Property 'split' does not exist on type 'string | string[]'.
src/middleware/cache/index.ts(47,11): error TS7006: Parameter 'directive' implicitly has an 'any' type.
```
The first sits under `if (!Array.isArray(hooks)) { return hooks }`, the
second under `return (Array.isArray(vary) ? vary : vary.split(','))`.
Verdict: false positives. The guard's negative branch must remove the array
member and no longer does (5.2). The TS7006 is a cascade, where the `.map`
callback loses its contextual type.

```
src/adapter/aws-lambda/handler.ts(631,5): error TS2322: Type 'ALBProcessor' is not assignable to type 'EventProcessor<LambdaEvent>'.
  Types of property 'getPath' are incompatible.
    Type '(event: ALBProxyEvent) => string' is not assignable to type '(event: LambdaEvent) => string'.
```
Verdict: true positive. `EventProcessor<LambdaEvent>` promises to accept
any `LambdaEvent`, and `ALBProcessor.getPath` reads `ALBProxyEvent` fields
that an API Gateway event lacks. The dispatch is safe in practice because
hono picks the processor first, but the declared type is wrong. The fix is
a discriminated union, not an annotation. Four diagnostics, one design.

```
src/adapter/aws-lambda/handler.ts(620,5): error TS100070: Sound mode: type '{ 'set-cookie': string[]; }' cannot be written to property 'headers' through a union type; the member property types are 'Record<string, string | string[]...
src/validator/validator.ts(162,38): error TS100071: Sound mode: 'never' is not a valid type assertion target.
```
Both true positives. The first is the `#33911` hole the plan targets: the
result object is one of several response shapes and the write suits one.
The second is `await validationFunc(value as never, c as never)`, where the
casts exist because the generic signature cannot otherwise be satisfied, so
under the plan they become `unsafeCast` with `// @sound-unsafe`. That is a
relabel, not a fix.

`src/utils/crypto.ts(52,18): error TS2684` rejects
`Array.prototype.map.call(new Uint8Array(buffer), ...)` because
`string[]` is not assignable to `unknown[]`. Verdict: false positive. `map`
only reads its receiver.

### 3.3 fastify/demo, 1,550 lines, Node service

```
cd fastify-demo
<bin> -p tsconfig.json --noEmit                               # 0, 0.37 s
<bin> -p tsconfig.json --noEmit --sound                       # 7, 0.39 s
<bin> -p tsconfig.json --noEmit --exactOptionalPropertyTypes  # 4
```

3 sound-gate diagnostics, all false positives: 1 array invariance, 1 silent
change to a library's inferred result type, 1 cascade from that change.

```
src/plugins/app/users/users-repository.ts(32,13): error TS2322: Type 'DeferredKeySelection<any, "roles.name", true, {}, false, {}, never>[]' is not assignable to type '{ name: string; }[]'.
  The types returned by 'pop()' are incompatible between these types.
```
The code is
`const roles: ({ name: string })[] = await trx('roles').select('roles.name')...`.
Verdict: false positive. The array is a freshly awaited query result with
one alias and no write, and the message never mentions arrays, invariance
or sound mode.

```
src/plugins/app/tasks/tasks-repository.ts(62,51): error TS2339: Property 'total' does not exist on type 'DeferredKeySelection<Task & { total: number; }, string, true, Raw<any>, false, {}, never>'.
```
Verdict: false positive, and the worst kind. A probe in the project
isolates it: with `const qb = knex<Row>('t').select('*')`, the builder type
`typeof qb` is identical in both modes, but `Awaited<typeof qb>` is `Row[]`
on the baseline and
`DeferredKeySelection<Row, string, false, {}, false, {}, never>[]` under
`--sound`. Only `Awaited` differs, so a conditional type inside knex's own
declarations took a different branch. `--sound` did not reject the program.
It silently gave the program a different type, and the visible error
appears six lines later with no connection to a sound rule.
`src/routes/api/tasks/index.ts(30,5): error TS2345` is the cascade, where
the route handler returns the mistyped rows.

These two are not cascades of the `exactOptionalPropertyTypes` errors above
them. I patched the two `orderBy` calls that cause those and both stayed. I
then reverted the patch and reproduced the original counts, 0 and 7.

```
src/routes/api/tasks/index.ts(170,7): error TS2412: Type 'number | undefined' is not assignable to type 'number' with 'exactOptionalPropertyTypes: true'.
```
Verdict: strict family, and a true positive for hygiene. The line above
writes `userId ?? null` to the database and this line writes bare `userId`
to the returned object, so the two disagree.

### 3.4 redux-essentials example app, 1,491 lines, React application

```
cd redux-app
<bin> -p tsconfig.sound.json --noEmit                               # 0,  0.37 s
<bin> -p tsconfig.sound.json --noEmit --sound                       # 13, 0.37 s
<bin> -p tsconfig.sound.json --noEmit --exactOptionalPropertyTypes  # 6
```

7 sound-gate diagnostics: 1 `catch (e: any)` (true positive), 1 tuple
invariance on Redux Toolkit's `Tuple`, 4 cascades from that one rejection,
and 1 array invariance on a fresh `.map()` result.

```
src/api/client.ts(44,17): error TS100072: Sound mode: a catch clause variable cannot be annotated 'any'; use 'unknown' instead.
```
Verdict: true positive. The body does `err.message ? err.message : data`,
which is defensive by luck, and `any` removes the check. Two-line fix.

```
src/app/store.ts(15,3): error TS2719: ... Two different types with this name exist, but they are unrelated.
  Type 'Tuple<[ListenerMiddleware<...>, ThunkMiddleware<...>, Middleware<...>]>' is not assignable to type 'Tuple<Middlewares<...>>'.
    The types returned by 'concat(...)' are incompatible between these types.
```
The code is
`middleware: (getDefaultMiddleware) => getDefaultMiddleware().prepend(listenerMiddleware.middleware).concat(apiSlice.middleware)`.
Verdict: false positive. `Tuple` and `Middlewares` are both declared in
`@reduxjs/toolkit`'s `.d.ts`, so the trust boundary should keep the gate
inert. The array is freshly built and `configureStore` only reads it.

That one rejection produced four more, all of this shape:

```
src/components/Navbar.tsx(30,16): error TS2345: Argument of type 'AsyncThunkAction<void, void, {...}>' is not assignable to parameter of type 'UnknownAction'.
```
The others are `Navbar.tsx(34,16)`, `LoginPage.tsx(25,20)` and
`main.tsx(19,18)`. Verdict: false positives, all cascades. `AppDispatch` is
`typeof store.dispatch`, so when `configureStore` was rejected the store
type lost its thunk-aware dispatch overloads and every `dispatch(thunk)` in
the application broke. One false positive in one line of `store.ts` failed
five files. In a typed-store framework the blast radius of a false positive
is the whole application.

```
src/features/notifications/notificationsSlice.ts(112,13): error TS2322: Type '{ id: string; read: false; isNew: true; }[]' is not assignable to type 'NotificationMetadata[]'.
```
The code is
`const notificationsMetadata: NotificationMetadata[] = action.payload.map((n) => ({ id: n.id, read: false, isNew: true }))`.
Verdict: false positive. The array comes straight from `.map()`, has one
alias, and goes to `upsertMany`, which copies out of it. A developer would
annotate the callback return type or write `read: false as boolean`.

### 3.5 zx, 2,871 lines, CLI and tooling

```
cd zx
<bin> -p tsconfig.json --noEmit                               # 0, 0.21 s
<bin> -p tsconfig.json --noEmit --sound                       # 8, 0.18 s
<bin> -p tsconfig.json --noEmit --exactOptionalPropertyTypes  # 5
```

4 sound-gate diagnostics, all array invariance and all false positives,
plus one diagnostic that `--sound` loses.

```
src/core.ts(743,7): error TS2322: Type 'ProcessPromise[]' is not assignable to type 'PipeAcceptor[]'.
src/core.ts(889,28): error TS2322: Type 'string[]' is not assignable to type 'TSpawnStoreChunks'.
```
The first is `const refs = []`, then `refs.push(from)` in a loop, then
`return refs` from a function declared `: PipeAcceptor[]`. That is exactly
the evolving array in straight-line scope that plan §D4 says should be
accepted; the fix is to annotate the empty array. The second repeats at
columns 46 and 64 and is the default parameter
`store: TSpawnStore = { stdout: [stdout], stderr: [stderr], stdall: [stdall] }`.
It is a false positive on three counts: the arrays are fresh literals, they
sit inside a fresh object literal, and the target type is declared in
`zurk`'s `.d.ts`. The plan's fresh-literal exemption covers properties
only, not array element positions inside a fresh literal.

The lost diagnostic is `src/goods.ts(129,9): error TS2345`, which the
`--exactOptionalPropertyTypes` run reports and `--sound` does not, although
`--sound` forces that option on.

---

## 4. Cross-project rate table

Sound-gate diagnostics per 1000 lines, by gate.

| Gate | zod | hono | fastify | redux | zx | All |
|---|---|---|---|---|---|---|
| Checker capacity (TS2859, TS2589, TS2344) | 5.36 | 0 | 0 | 0 | 0 | 0.89 |
| Array type-guard narrowing lost | 0 | 0.54 | 0 | 0 | 0 | 0.37 |
| Array and tuple invariance | 0 | 0.38 | 0.65 | 0.67 | 1.39 | 0.44 |
| Cascade from a sound false positive | 0 | 0 | 0.65 | 2.68 | 0 | 0.16 |
| Method contravariance | 0 | 0.15 | 0 | 0 | 0 | 0.10 |
| Union write (TS100070) | 0 | 0.12 | 0 | 0 | 0 | 0.08 |
| `as never` (TS100071) | 0.16 | 0.15 | 0 | 0 | 0 | 0.13 |
| `catch (e: any)` (TS100072) | 0 | 0 | 0 | 0.67 | 0 | 0.03 |
| Generic spread conflict (TS100073) | 0 | 0 | 0 | 0 | 0 | 0 |
| Unclassified (zod, after the capacity failures) | 0.95 | 0 | 0 | 0 | 0 | 0.16 |
| **Sound gates, total** | **6.47** | **1.35** | **1.94** | **4.70** | **1.39** | **2.35** |
| Strict family forced on | 11.99 | 1.96 | 2.58 | 4.02 | 1.74 | 3.71 |
| **Everything** | **18.46** | **3.31** | **4.52** | **8.72** | **2.79** | **6.04** |

The generic spread gate fired zero times in 38,229 lines, including two
generics-heavy libraries; the plan pulled it into Phase 1 because it
answers two cited issue numbers, and here it has neither cost nor benefit.
The `catch (e: any)` and `as never` gates together produced 6 diagnostics
and are the cheapest true positives in the set.

---

## 5. False positives, and the rule change each one asks for

77 of 90 sound-gate diagnostics are false positives, in a small number of
causes. This is the part that should change the design.

### 5.1 Array and tuple invariance ignores the `.d.ts` trust boundary

Witness, `probe/liba.d.ts` and `probe/a1.ts`:

```ts
// liba.d.ts
export declare function take(xs: (string | number)[]): void;
// a1.ts
const ss: string[] = ["a"];
take(ss);
```
```
a1.ts(23,6): error TS2345: Argument of type 'string[]' is not assignable to parameter of type '(string | number)[]'.
```

Plan §A decision 1 says a gate applies only when the target declaration is
outside a `.d.ts`. `take`'s parameter is in a `.d.ts`, so the gate should
be inert.

The cause is explicit in the code. `relater.go:1326` reads
`c.soundGateApplies(c.currentNode)`, and the comment above it calls this
deliberate: gated on "the declaration presently being checked", not on
`Array`'s own declaration. Every other gate uses the target declaration.
`relater.go:1574` uses `target.declaration` for method contravariance and
behaves correctly: in `probe/m1.ts` a `.d.ts`-declared `Handler.handle` is
accepted and a locally declared `MyHandler.handle` is rejected. This one
choice causes the fastify, redux and zx false positives and 10 of hono's.

**Refinement.** Key the array and tuple gate on the target type's
declaration, like every other gate. If the plan wants invariance for
library array parameters too, §A decision 1 has to be rewritten, and the
false-positive cost measured here is the price.

### 5.2 `Array.isArray` narrowing breaks

Witness, `probe/n1.ts`:

```ts
declare const a: string | string[];
export function fa(): string {
  if (Array.isArray(a)) { return a.join(",") }
  return a.split(",")[0] ?? ""
}
declare function isArr(x: unknown): x is unknown[];
declare const c: string | string[];
export function fc(): string { return isArr(c) ? c[0]! : c }
```
```
n1.ts(5,12): error TS2339: Property 'split' does not exist on type 'string | string[]'.
n1.ts(17,58): error TS2322: Type 'string | string[]' is not assignable to type 'string'.
```

Clean under `--strict`. The negative branch of an array type guard no
longer removes the array member, because filtering a union by a predicate
target uses the assignable relation, and `string[]` is no longer related to
`any[]` or `unknown[]` once arrays are invariant. A hand-written
`x is unknown[]` guard fails the same way. This is the largest
false-positive class in application and framework code: 14 of hono's 35,
from 58 `Array.isArray` calls in 32 files. The `T | T[]` option-parameter
idiom is everywhere in the ecosystem.

**Refinement.** Union filtering in a type guard must not use the
sound-invariant relation. Narrowing asks whether a value can be of a type,
which is a question about the value, not about a write position. Use the
ordinary relation in `getNarrowedType` and the `narrowType*` family, and
keep invariance for value flow only.

### 5.3 No fresh or evolving array exemption

| Shape | Witness | Real example |
|---|---|---|
| `.map()` or `await` result bound once | `probe/a1.ts:7` | `notificationsSlice.ts:112`, `users-repository.ts:32` |
| Evolving `const xs = []`, `push`, returned once | `probe/a1.ts:13` | `zx core.ts:743` |
| Array literal inside a fresh object literal | not isolated | `zx core.ts:889`, 3 diagnostics |

A bare array literal assigned directly to a wider annotated type **is**
accepted, because contextual typing gives it the wide element type up
front. Everything one step removed from that is rejected.

**Refinement.** Extend the fresh-literal exemption from properties to array
positions, and define freshness by alias count rather than syntax: an array
whose producing expression has exactly one binding, and which is not stored
into a longer-lived location before the widening, can be widened. §D4
already promises this for evolving arrays and it is not implemented.

### 5.4 Checker capacity collapse on recursive generics

zod's 34 capacity diagnostics, 1386 seconds and 209 GB all come from
removing the array and tuple covariance fast path (`relater.go:1317-1322`)
without replacing it with anything cheaper.
`getSoundInvariantArrayVariances` also allocates on every call and is not
memoised, unlike `getVariancesWorker`, which caches in `varianceLinks`.

**Refinement.** Two small changes. Cache the invariant variance table per
arity the way the covariant one is cached. Then add a cheap pre-check
before the structural fallback: if the two element types are mutually
assignable the arrays are related, so there is no need to compare `concat`,
`pop`, `slice` and `reduce` structurally in both directions. That
pre-check is also where a usable message belongs (5.11).

### 5.5 False positives cascade

Three root causes produced six extra errors: the rejected `configureStore`
call in redux (4 extra), the silently changed `Awaited` type in fastify (1),
and a lost `Array.isArray` narrowing in hono (1, a TS7006). Cascades are 6
of the 90, and in redux 4 of 7. The adoption cost of a false positive is
not one line. No rule change; a reason to hold the false-positive rate very
low, and to report distinct root causes rather than raw diagnostic counts
in any migration tooling.

### 5.6 Sound mode silently changes inferred types

The fastify case (3.3) is not a rejection. I reproduced conditional-type
branch flipping directly, `probe/c1.ts`:

```ts
type IsWide<T> = T extends (string | number)[] ? "yes" : "no";
declare const a: IsWide<string[]>;
const a1: "yes" = a;                                     // line 3
type IsAnimals<T> = T extends Animal[] ? "yes" : "no";   // Dog extends Animal
declare const b: IsAnimals<Dog[]>;
const b1: "yes" = b;                                     // line 9
type IsH<T> = T extends { handle(a: Animal): void } ? "yes" : "no";
declare const d: IsH<{ handle(d: Dog): void }>;
const d1: "yes" = d;                                     // line 18
```
```
c1.ts(3,7): error TS2322: Type '"no"' is not assignable to type '"yes"'.
c1.ts(9,7): error TS2322: Type '"no"' is not assignable to type '"yes"'.
c1.ts(18,7): error TS2322: Type '"no"' is not assignable to type '"yes"'.
```

All three answer `"yes"` on the baseline. Array element widening, subtype
array elements and method parameters all flip.

**Refinement.** Conditional type `extends` clauses must use the ordinary
relation. A conditional type asks a classification question, not a
write-safety question. This is the same fix as 5.2 and probably the same
code path.

### 5.7 The answer depends on which file resolved it first

Worse than 5.6. Two programs whose user code is identical get different
types depending on whether a declaration file happened to instantiate the
same conditional first. `probe/libe.d.ts` declares `IsWide` only.
`probe/libf.d.ts` declares `IsWide` **and**
`declare const forced: IsWide<string[]>`. User code in both cases is
`const direct: IsWide<string[]> = "no"`.

| Program | Result |
|---|---|
| `u2.ts` with `libe.d.ts`, no pre-instantiation | accepted, so the answer is `"no"` |
| `u3.ts` with `libf.d.ts`, pre-instantiated there | `u3.ts(2,7): error TS2322: Type '"no"' is not assignable to type '"yes"'`, so the answer is `"yes"` |

Instantiated types are cached by type identity and the gate reads
`c.currentNode`, so whichever context resolves the instantiation first wins
for the whole program. Adding an unrelated declaration to a `.d.ts` can
change a user program's types.

**Refinement.** No memoised type computation may read `c.currentNode`, which
is the strongest argument for keying the gate on the target declaration.

### 5.8 `exactOptionalPropertyTypes` is forced early and outside the boundary

It is 142 of 231 diagnostics, 3.7 per 1000 lines, and the plan schedules it
as Phase 2 item 3. It also ignores the trust boundary completely, because
it is a compiler option and not a gate. Most of its diagnostics target
library-declared optional properties:

```
src/plugins/app/tasks/tasks-repository.ts(56,11): error TS2769: No overload matches this call.
    Type '{ column: string; order: "asc" | "desc" | undefined; }' is not assignable to type 'Readonly<{ column: ...; order?: string; nulls?: string; }>' with 'exactOptionalPropertyTypes: true'.
```

knex declares `order?: string`, knex checks `if (order)` at runtime, and
nothing can misbehave. The same pattern covers the five `mswjs/data`
diagnostics in the redux app and three of zx's five. It also produces
messages that do not name the real problem. For
`stringify({ header: true, columns: undefined })` it reports
`index.ts(322,9): error TS2769: No overload matches this call. Object
literal may only specify known properties, and 'header' does not exist in
type 'unknown[]'`. Dropping `columns: undefined` fixes it, and the message
says nothing about that.

**Refinement.** Either apply the trust-boundary rule to
`exactOptionalPropertyTypes` when `--sound` forces it, so a
`.d.ts`-declared `p?: T` still accepts `p: T | undefined`, or keep it out
of Phase 1 as the plan says. Forcing it now hides the sound gates: it is 61
percent of all new diagnostics on this sample.

### 5.9 Tuple invariance never fires

A gap, not a false positive. Plan §I Phase 1 item 4 is "Mutable array/tuple
invariance". The tuple half does nothing. `probe/a3.ts` is accepted by
`--sound` with no diagnostics:

```ts
const d: [Dog, Dog] = [{ name: "a", bark() {} }, { name: "b", bark() {} }];
const a: [Animal, Animal] = d;
a[0] = { name: "cat" };
d[0].bark();                       // TypeError at runtime
```

A `[string, string]` widened to `[string | number, string | number]` and
then written through crashes the same way and is also accepted.

`getSoundInvariantArrayVariances` handles tuple arity, so the intent is
there. The tuple relation must not reach `getVariances`; tuples are
compared element by element elsewhere in `structuredTypeRelatedTo`.

### 5.10 The `Map`, `Set` and `Record` holes stay open

`probe/mp.ts` is accepted by `--sound` with no diagnostics:

```ts
const md = new Map<string, Dog>([["r", { name: "rex", bark() {} }]]);
const ma: Map<string, Animal> = md;
ma.set("c", { name: "cat" });
md.get("c")!.bark();               // TypeError at runtime
```

The same holds for `Set.add` and for a mutable `Record` index write.
`Promise`, `Map`, `Set`, `ReadonlyArray`, `Iterable` and `Record` are all
unaffected, because their declarations are in `lib.d.ts`. That is what §A
decision 1 asks for, and it is why hono and the redux app compile at all.
The result is incoherent: `Array` is invariant, with the false positives of
5.1 to 5.3, while `Map` and `Set`, which have the same write hole, are
untouched. On this sample the array gate found zero true positives and 17
false ones.

### 5.11 The messages never mention arrays or sound mode

Every array invariance diagnostic is reported through `concat`, `slice` or
`pop`:

```
src/utils/html.ts(82,25): error TS2345: Argument of type 'string[]' is not assignable to parameter of type 'StringBuffer'.
  Types of property 'concat' are incompatible.
    Type '{ (...items: ConcatArray<string>[]): string[]; ... }' is not assignable to type '{ (...items: ConcatArray<string | Promise<string>>[]): ... }'.
      Types of parameters 'items' and 'items' are incompatible.
        Type 'ConcatArray<string | Promise<string>>' is not assignable to type 'ConcatArray<string>'.
          The types returned by 'slice(...).pop()' are incompatible between these types.
```

Six nested lines, and not one says "arrays are invariant under sound mode;
the element types must match exactly". The plan gives the union write its
own message (TS100070) for exactly this reason. Array invariance needs the
same treatment, and 5.4's element pre-check is where to emit it.

### 5.12 Two more, for completeness

`--sound` is not a superset of the options it forces: zx
`src/goods.ts(129,9)` is reported by `--exactOptionalPropertyTypes` alone
and not by `--sound`, so any migration story saying "sound only adds
errors" is wrong as stated. And the setup blockers from section 1 count:
`npm install` fails on hono and needs `--legacy-peer-deps`, and two of the
five projects cannot use their own `tsconfig.json` with this build at all.
Any adoption estimate has to include those edits.

---

## 6. Phase 2 and Phase 3 estimates

Counted by grep and reading, not by running. Cast sites are counted as
lines, with comment lines and `import`/`export ... as` excluded.

| Metric | zod 6,338 | hono 25,979 | fastify 1,550 | redux 1,491 | zx 2,871 |
|---|---|---|---|---|---|
| Cast sites (`as T`) | 135 | 441 | 3 | 8 | 30 |
| Cast sites per 1000 | 21.3 | 17.0 | 1.9 | 5.4 | 10.4 |
| of which `as any` | 77 | 72 | 0 | 0 | 3 |
| of which `as unknown` | 3 | 38 | 0 | 0 | 1 |
| of which `as never` | 2 | 4 | 0 | 0 | 0 |
| `!` non-null operator | 0 | 18 | 0 | 15 | 14 |
| `!` per 1000 | 0 | 0.7 | 0 | 10.1 | 4.9 |
| `x!: T` definite assignment | 4 | 9 | 0 | 0 | 9 |
| Explicit `any` tokens | 277 | 559 | 1 | 5 | 75 |
| `any` per 1000 | 43.7 | 21.5 | 0.6 | 3.4 | 26.1 |
| `catch` blocks | 6 | 68 | 4 | 4 | 12 |
| `throw` sites | 17 | 150 | 3 | 3 | 27 |
| Declared type predicates | 4 | 11 | 1 | 0 | 0 |
| `asserts` signatures | 1 | 0 | 0 | 0 | 0 |
| `Object.assign` | 0 | 4 | 0 | 0 | 6 |
| `Object.keys`/`values`/`entries` | 2 | 46 | 0 | 3 | 5 |
| Object literals containing a spread | 17 | 26 | 2 | 4 | 2 |
| Annotated object-literal bindings | 7 | 30 | 1 | 2 | 3 |
| `readonly` keyword | 22 | 33 | 0 | 4 | 2 |
| `satisfies` | 0 | 13 | 0 | 0 | 0 |
| `@ts-ignore` / `@ts-expect-error` | 0 | 21 | 0 | 0 | 0 |
| `Array.isArray` | 2 | 58 | 0 | 0 | 3 |

### 6.1 `as T` assignable-only (§E2, Phase 2 item 6)

Cast rates run 1.9 to 21.3 per 1000 lines, and library code is 3 to 10
times denser than application code, matching study 02's split. I
classified all 8 redux casts and all 30 zx casts by reading them:

| Class | redux | zx | What §E2 does |
|---|---|---|---|
| Unchecked downcast from `unknown`, `any` or a union | 6 | 12 | Rejected. Needs a runtime check or `unsafeCast`. |
| Inference gap | 1 | 8 | Rejected. Some are fixed by Phase 2's spread and excess-property work. |
| `as any` escape | 0 | 3 | Rejected by §E1 as well |
| Downcast after a runtime check | 1 | 4 | Rejected. The checker cannot see the check. |
| Deliberate double cast (`as unknown as T`) | 0 | 1 | Already an explicit escape |
| Upcast (widening) | 0 | 0 | Accepted |

Not one of the 38 casts I read is an upcast, so §E2 rejects effectively all
of them. Two consequences the plan should face. The most common single
shape is `(await request.json()) as Post`, six times in 1,491 lines of the
redux app alone; under §E2 each becomes a validator or an `unsafeCast`. And
the standard `catch` idiom breaks, because `catch (e) { (e as Error).message }`
casts `unknown` to `Error` and `unknown` is not assignable to `Error`. zx
does this twice in `core.ts`, and every codebase does it. §E2 needs a
carve-out for narrowing a `catch` variable, or §G has to land in the same
release.

Share I judge needs a code change rather than an annotation: about 80
percent of cast sites in application code, and close to 100 percent in
library code, where `as any` is 57 percent of zod's casts and 16 percent of
hono's.

### 6.2 `any` to `unknown` (§E1, Phase 2 item 10)

0.6 to 43.7 explicit `any` tokens per 1000 lines. fastify/demo and the
redux app are nearly `any`-free, at 1 and 5 tokens; zod has 277 and hono
559. zod's are concentrated in one idiom, `(this as any)._error` and
`return ZodOptional.create(this, this._def) as any`, repeated across every
schema method. These are not sloppiness. They exist because the return type
cannot be expressed, so replacing them with `unknown` does not compile and
each becomes `unsafeCast`. I estimate more than 90 percent of zod's `any`
uses and about 60 percent of hono's need real signature work, not a
mechanical rewrite.

### 6.3 `!` removal (§B7, Phase 2 item 7)

10.1 per 1000 in the React app, 4.9 in zx, 0.7 in hono, 0 in zod and
fastify, 47 sites in total. The React figure matches study 02's application
number better than its library number. Almost every React use is
`document.getElementById('root')!` or
`useAppSelector(selectCurrentUsername)!`, and both become one line with
`assertDefined`, so this rule is cheap. 11 of the 47 sites assert a call
result that way.

Separately, 22 sites across zod, hono and zx are `x!: T` definite
assignment assertions, a different construct that §B7 does not mention.
They promise initialization the checker cannot see, so they are unsound for
the same reason. zx has 9 in one class. The plan needs a decision.

### 6.4 Property invariance with a fresh-literal exemption (Increment 2)

Annotated object-literal bindings are rare: 7, 30, 1, 2 and 3. All are
fresh literals, so the exemption covers them. The risk is declaration
conformance, not literals. hono has 33 `readonly` keywords in 25,979 lines
and zod has 22 in 6,338; Redux Toolkit and React have almost none. Under
the Kotlin `val` rule a subtype may narrow a mutable property only by
redeclaring it `readonly`, so every `extends` or `implements` that narrows
a property needs an edit in the subtype. Council v2 measured zod at plus
257 for this. I could not measure it, because Increment 2 is not in this
binary and zod does not finish under `--sound` anyway.

One extra data point: `zx core.ts:889` shows the fresh-literal exemption
must be recursive. An array literal inside a fresh object literal is
rejected today.

### 6.5 Excess properties, generic spread, narrowing invalidation

Excess properties (§F4): 13 `satisfies` uses in hono and 0 elsewhere, 30
annotated object-literal bindings in hono, so small exposure here.
Generic spread (§F2): zero diagnostics across all five projects. Object
literals containing a spread are 17, 26, 2, 4 and 2. I read zod's 17 and
sampled hono's. None spreads a value whose type is a bare type parameter,
which is what §F2 requires; zod's four `{ ...arg, coerce: true }` sites
from `types.ts:5245` spread a concrete parameter type, so the gate stays
inert. `Object.assign` appears 10 times, 6 of them in zx, one of which is
the inference-gap cast
`Object.assign(p, {...}) as (typeof globbyModule)['globby'] & typeof globbyModule`
that Phase 2 item 1 is meant to remove.

Narrowing invalidation (§D2): not measurable by grep with any confidence.
What I can say is that the prototype already breaks narrowing by accident
(5.2), 14 times in hono, so the interaction between §D2 and the guard
machinery needs a real measurement before it ships.

### 6.6 Typed throws (§G, Phase 3)

`catch` blocks and `throw` sites: 6 and 17 in zod, 68 and 150 in hono, 4
and 3 in fastify/demo, 4 and 3 in the redux app, 12 and 27 in zx.

hono is the interesting case: 150 throw sites, 68 catch blocks, 0
`catch (e: any)`, so it already uses `unknown` catch variables. Under §G2
each throw site contributes to an inferred throws set that propagates
through hono's heavily higher-order middleware chain. Every middleware
takes a function, so §G3's throws-polymorphism is not optional here;
without it every handler's throws set collapses to `unknown`. hono needs
the most Phase 3 work of these five, and is where `throws` inference has
the most to prove.

---

## 7. What "realistic" means

Time to a green `--sound` build, with today's binary plus the 5.1 to 5.4
fixes:

| Project | Today | After 5.1 to 5.4 | What remains |
|---|---|---|---|
| fastify/demo | Not possible | One day | All 3 gate diagnostics are false positives. Only the strict-family ones remain: three `undefined` removals and one real bug at `index.ts:170`. |
| redux app | Not possible | One day | 7 gate diagnostics become 1, the `catch (e: any)`, a two-line fix. The 5 `mswjs/data` `exactOptionalPropertyTypes` errors need the 5.8 decision or 5 small edits. |
| zx | Not possible | Two to three days | 4 gate diagnostics, all fresh or evolving arrays, one line each. The 5 strict-family ones need real thought about `TSpawnCtx` optionality. Phase 2 is separate: 30 casts, 14 `!`, 9 definite assignments, 75 `any`. |
| hono | Not possible | Two to four weeks | 11 gate diagnostics remain. The 4 contravariance ones need the `EventProcessor` hierarchy redesigned as a discriminated union. The 3 union writes need the response builders restructured. The 4 `as never` become `unsafeCast`. Then 441 casts and 559 `any` tokens for Phase 2. |
| zod | Not possible at any effort | Unknown | 5.4 must be fixed first. Until the checker finishes there is nothing to work from. Even then, zod keeps its type-level program in `types.ts`, where §E1 and §E2 hit 77 `as any` casts that exist because the types cannot be expressed. |

What would change these numbers, in order of value:

1. Fix 5.4. Without it a generics-heavy library cannot be compiled, so the
   rule set cannot be evaluated on the code that needs it most.
2. Fix 5.2 and 5.6 together by keeping narrowing and conditional types on
   the ordinary relation. Removes 14 of 90, and stops silent type changes.
3. Fix 5.1 by keying the array gate on the target declaration. Removes 17
   more and makes the gate consistent with §A and with every other gate.
4. Fix 5.3 with a recursive, alias-count-based fresh exemption. Removes the
   remaining array diagnostics in zx and the redux app.
5. Decide 5.8. Either give `exactOptionalPropertyTypes` the trust boundary
   or take it out of Phase 1. It is 61 percent of what a team sees today.
6. Fix 5.9. Tuple invariance is in the plan, is in the code, and does
   nothing. Two runtime-crashing programs compile clean.

After 1 to 5 the projected rate for the four measurable projects is about
0.4 sound-gate diagnostics per 1000 lines, of which I judge roughly 0.3 to
be true positives. That is adoptable in a day for an application and a few
weeks for a framework. Today's 2.4 per 1000 with 86 percent false positives
is not.

---

## 8. Questions for the designer

1. `relater.go:1320-1326` gates array invariance on `c.currentNode`, with a
   comment saying this is deliberate so the lib's own declaration
   conformance keeps working. Every other gate uses the target declaration.
   Was the cost understood, that user code then cannot pass its own array
   to any library-declared array parameter? 17 of 90 diagnostics here come
   from it.

2. A memoised type computation reads `c.currentNode`, so the same user
   program gets different types depending on which file instantiated a
   conditional type first (5.7). Is any gate allowed to read per-statement
   state, or should that be an invariant of the design?

3. Should narrowing and conditional-type `extends` clauses use the sound
   relation at all? Both ask a classification question, not a write-safety
   question. Making them use the ordinary relation removes the largest
   false-positive class and stops the silent inference changes.

4. The array gate found 0 true positives and 17 false positives here, while
   `Map<string, Dog>` to `Map<string, Animal>` plus `set` plus `get` still
   compiles and crashes (5.10). Is array invariance worth keeping in
   Phase 1 on this evidence, and if it is, what closes the `Map`, `Set` and
   `Record` holes?

5. `--sound` already forces `exactOptionalPropertyTypes`, which the plan
   schedules for Phase 2, and it produces 61 percent of all new
   diagnostics, mostly against `.d.ts`-declared optional properties.
   Should the trust boundary cover it, or should it leave the forced set
   until Phase 2?

6. §E2 rejects `catch (e) { (e as Error).message }`, because `unknown` is
   not assignable to `Error`. This appears in every codebase. Is there a
   carve-out, or does §E2 wait for §G?

7. 22 `x!: T` definite assignment assertions appear in this sample, and
   §B7 covers only the postfix `!` operator. They are unsound for the same
   reason. In or out?

8. Phase 1's generic spread gate fired zero times in 38,229 lines,
   including two generics-heavy libraries, while array invariance fired 17
   times with a 100 percent false-positive rate. Should Phase 1 be re-cut
   by measured value rather than by implementation cost?

9. Array invariance reports through `ConcatArray` and `slice(...).pop()`,
   six nested lines that never mention arrays or sound mode. The union
   write gate gets its own message for exactly this reason. Will array
   invariance get one, and can 5.4's element pre-check emit it?

10. `--sound` loses a diagnostic that `--exactOptionalPropertyTypes` alone
    reports (5.12). Should "sound is a superset of the options it forces"
    be a tested invariant?

---

## 9. Reproducing this

Project commands are in each part of section 3. Probes live in
`dogfood/probe`, which has no `tsconfig.json`, so flags go inline:
`a1.ts`, `m1.ts` and `u2.ts u3.ts` need
`--module esnext --moduleResolution bundler`, while `a3.ts`, `mp.ts`,
`n1.ts` and `c1.ts` need only `--target es2022`. `a3.ts` and `mp.ts` should
report nothing, which is the gap they witness. Raw output is in
`dogfood/out/` as `<project>-base.txt`, `-sound.txt` and `-eopt.txt`.

Two traps. zsh does not word-split unquoted parameters, so flags held in a
shell variable arrive as one argument and the compiler answers TS5023 in
0.02 seconds. And a directory with a `tsconfig.json` refuses command-line
file arguments with TS5112 unless `--ignoreConfig` is passed. Both produce
fast, empty, wrong results.
