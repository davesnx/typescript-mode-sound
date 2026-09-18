# Effect under sound mode

Four small [Effect](https://effect.website) programs that type-check with `"sound": true`.
Effect is generics-heavy and ships all of its types in `.d.ts` files, so it tests two things at
once: whether the sound gates fire on the code you write, and whether the trust boundary keeps
them off the library you consume.

| File | Shows |
| --- | --- |
| `src/tagged-errors.ts` | `Effect.gen` with two `Data.TaggedError` classes in the error channel, recovered with `Effect.catchTag` |
| `src/pipe-retry.ts` | `pipe` with `Effect.map` / `Effect.flatMap`, and `Effect.retry` on an exponential `Schedule` capped by `Schedule.recurs` |
| `src/schema-decode.ts` | `Schema.decodeUnknown` turning unknown JSON into typed values, with no cast anywhere |
| `src/service-layer.ts` | A `Context.Tag` service built by `Layer.effect` over a `Ref` counter |
| `src/main.ts` | Runs all four with `Effect.runPromise` and prints the results |

## Build and run

```sh
# from the repository root, build the compiler into built/local/tsc
npm run build

# in this directory
npm install
npm run check   # ../../built/local/tsc -p tsconfig.json
npm run run     # node --experimental-strip-types src/main.ts
```

`npm run run` prints:

```
tagged-errors
  found Ada
  no user with id 404
  gave up after 50ms
pipe-retry
  recovered on attempt 3, score 30
  gave up after attempt 6
schema-decode
  2 tasks, 1 done, first is "write"
  rejected: ParseError
service-layer
  add 2 -> 2
  add 5 -> 7
  read -> 7
```

## What sound mode changed

Only one gate fired on the four examples as first written: `catch (error: any)` in the JSON
parsing helper of `src/schema-decode.ts`.

```
src/schema-decode.ts(23,19): error TS100072: Sound mode: a catch clause variable cannot be
annotated 'any'; use 'unknown' instead.
```

The fix was `catch (error: unknown)` plus `String(error)` instead of `error.message`. Nothing
else in the four programs needed restructuring, and no Effect API forced a pattern the gates
reject.

That result is quiet enough to be worth checking, so the same code was probed with four
Effect-shaped patterns that sound mode should reject. All four are accepted with `--sound false`
and rejected with it on, which confirms the gates reach ordinary Effect code and are not simply
switched off by the presence of a large `.d.ts` dependency.

1. **Method syntax is contravariant.** An interface member written as `handle(event: {kind: string}): Effect.Effect<void>`
   can no longer be satisfied by an implementation taking `{kind: "click"}`. Both the arrow form
   and the method form of the implementation are rejected with TS2322, because the gate looks at
   the target declaration and that interface lives in this source tree. Writing the member as a
   function-typed property instead changes nothing under sound mode, which is the point: the two
   forms now behave the same. The `Counter` interface in `src/service-layer.ts` keeps method
   syntax and passes, because its implementation matches the declared parameter types exactly.
2. **Mutable arrays are invariant.** `const widened: (number | string)[] = numbers` on a
   `number[]` is TS2322. Read-only parameters take `readonly T[]`, which is what the examples use
   and also what `Schema.Array` already produces.
3. **Generic spread is `Omit`-typed.** `function f<T extends {retries: number}>(c: T): T { return {...c, retries: "none"}; }`
   now has the spread typed `Omit<T, "retries"> & {retries: string}`, which is not assignable back
   to `T`, so it is TS2322. Under plain strict TypeScript the conflicting key silently became
   `never` and the function compiled.
4. **Writes through a union must satisfy every member.** Updating a tagged-union state inside
   `Ref.update` without narrowing first is TS100070. Narrowing on the tag first is accepted.

Effect's own declarations are unaffected. With `--skipLibCheck false`, so that every one of
Effect's `.d.ts` files is checked, the project still reports zero diagnostics under sound mode.
The library uses method syntax and generic spreads throughout; the trust boundary keeps the gates
off them, as designed.

### One gap worth naming

Sound mode forces `exactOptionalPropertyTypes` but does **not** force `noUncheckedIndexedAccess`.
Both were checked directly against this compiler. So `tasks[0].title` on a `readonly Task[]` of
unknown length still compiles, and still crashes at runtime on an empty array.
`src/schema-decode.ts` uses `tasks[0]?.title ?? "(empty)"` instead, by choice rather than because
the compiler demanded it.

## Measured

`tsc` 7.1.0-dev, `effect` 3.22.2, Node 22.22.3, Linux x86-64. Wall time and peak resident set
from `/usr/bin/time -v`, reported as the median; `--sound false` is passed on the command line
over the same `tsconfig.json`.

Default configuration, `skipLibCheck: true`, four runs each:

| | sound on | sound off |
| --- | --- | --- |
| Wall time | 0.14 s | 0.14 s |
| Peak RSS | 24.7 MB | 24.6 MB |
| Diagnostics | 0 | 0 |

With `--skipLibCheck false`, so Effect's declarations are checked too, three runs each:

| | sound on | sound off |
| --- | --- | --- |
| Wall time | 0.30 s | 0.30 s |
| Peak RSS | 118.8 MB | 122.9 MB |
| Diagnostics | 0 | 0 |

Sound mode costs nothing measurable here, in either configuration. Do not read that as a
benchmark: the four source files total 168 lines, and peak resident set varied by up to 8 MB
between repeats of the same command, which is wider than the gap between the two modes. The
useful finding is the absence of a pathological case, not the numbers themselves.

No capacity diagnostics appeared in any run. `TS2589` (excessively deep instantiation) and
`TS2859` were both absent, and stderr contained no `fatal error` or `panic:`.
