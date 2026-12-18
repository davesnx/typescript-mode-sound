# Sound mode tour

Run [index.ts](index.ts) to see the working examples. Then check
[rejected.ts](rejected.ts) twice. With `strict` alone it passes. With
`--sound` the compiler reports 21 errors, each marked `// expected: TS…`.

## Run the tour

Build the fork's compiler from the repository root:

```sh
go build -o built/local/tsc ./tsc/cmd/tsc
cd examples/sound-tour
```

Use Node.js with type stripping enabled. No package installation is required.

```sh
npm run check            # Check index.ts with --sound
npm run run              # Run index.ts in Node.js
npm run check:baseline   # Check rejected.ts with --sound false
npm run check:rejected   # Check rejected.ts with --sound (expected exit 2)
```

Both `check` and `check:baseline` exit 0. Only
[tsconfig.rejected.json](tsconfig.rejected.json) includes `rejected.ts`.
Both configurations include [vendor.d.ts](vendor.d.ts) to illustrate the
[declaration boundary](../README.md#the-trust-boundary).

## Follow a shelter application

The last part of `npm run run` prints:

```text
Luna says woof
WAITING FOR A HOME
gate: wait (1 read)
applicant: ADA
kennel: NORTH 7
WELCOME
reserved
waitlist (full)
```

1. **[Check a placement](index.ts#L302-L320).** `isAdopted` switches on
   `placement.meta.status`. From its two returns the compiler infers a type
   guard. `announce` can call `bark()` on a dog or `toUpperCase()` on a
   waiting message. [Repeating a case](rejected.ts#L217-L224) leaves
   `"waiting"` uncovered and produces two diagnostics.
2. **[Read the gate once](index.ts#L322-L337).** The getter returns `"closed"`
   on the first read and `"open"` on the next. Saving `state` makes both
   cases test the same value. Remove `const state = gate.state` and use
   `gate.state` in both cases: the function can fall through (TS2366).
   `switch (gate.state)` reads once too, but [returning `gate.state` inside
   a case](rejected.ts#L226-L239) reads it again.
3. **[Save the applicant's name](index.ts#L339-L351).** `clearName` deletes
   the property. The earlier check still protects the saved string.
   [Reading the property afterward](rejected.ts#L241-L251) would call
   `toUpperCase()` on `undefined`.
4. **[Normalize a kennel ID](index.ts#L353-L359).** The overloads preserve
   strings and numbers. [Returning `0` for a string](rejected.ts#L253-L258)
   would break `normalize(" north ").toUpperCase()`.
5. **[Print a welcome message](index.ts#L361-L366).** Creating the closure
   before `welcome` is safe. [Calling it before initialization](rejected.ts#L260-L265)
   throws a `ReferenceError` because `runNow` calls it immediately.
6. **[Reserve a space](index.ts#L368-L385).** `checkSpace` can throw `"full"`.
   `reserve` is async, so that error rejects its `Promise<string, "full">`.
   `reserveOrWait` uses `return await` inside `try` to catch the rejection
   and return a waitlist message. [Discarding the Promise with `void`](rejected.ts#L272-L275)
   leaves the rejection unhandled.

The runnable file uses `/** @throws {"full"} */` so Node can strip the types.
With the fork's compiler, you can also write the contract directly:

```ts
function checkSpace(available: boolean): string throws "full" {
    if (!available) throw "full";
    return "reserved";
}
```

To try this, replace `checkSpace` and its annotation in `index.ts`, then run
`npm run check`. Restore the annotation before running the tour in Node,
whose type stripper doesn't parse `throws`.
See [typed errors and Promise rejections](../../README.md#typed-errors-and-promise-rejections)
for the difference between `return` and `return await`.

## Expected diagnostics

Sites are `line,column` in [rejected.ts](rejected.ts).

| Site   | Code      | Reason                                                              |
| ------ | --------- | ------------------------------------------------------------------- |
| 37,5   | TS2322    | A method-syntax parameter is narrower than the interface declares.    |
| 53,13  | TS2345    | A `Dog[]` argument reaches an `Animal[]` parameter declared here.     |
| 71,7   | TS2322    | Array elements must be identical, not assignable in both directions.  |
| 86,7   | TS2322    | The writable property `pet` must be identical, not covariant.         |
| 105,7  | TS2322    | The same failure one level in. The chain stops at the verdict.        |
| 123,5  | TS100070  | A union write must satisfy every member's property type.              |
| 133,15 | TS100071  | `as never` is not a valid assertion target.                           |
| 152,15 | TS100072  | A catch clause variable cannot be annotated `any`.                    |
| 167,5  | TS2322    | A generic spread is an overwrite, so the result is not `T`.           |
| 178,5  | TS100073  | Two concrete spread operands give `x` conflicting types.              |
| 191,7  | TS2375    | An explicit `undefined` reaches an optional property declared here.   |
| 199,16 | TS2636    | `out T` is contradicted by a method that takes `T`.                   |
| 215,7  | TS2322    | A conditional check clause is unmeasurable, so structure decides.     |
| 218,13 | TS100083  | The switch omits `"waiting"`.                                       |
| 221,14 | TS100084  | The second `"adopted"` case duplicates the first.                   |
| 237,13 | TS2322    | The getter can return `"open"` on the next read.                    |
| 250,12 | TS100076  | `clearName` deleted the property that the guard checked.             |
| 256,33 | TS100077  | The string overload returns a number.                                |
| 264,1  | TS100080  | `runNow` reads `welcome` before initialization.                      |
| 269,21 | TS100078  | `checkSpace` throws `"full"` despite `@throws {never}`.             |
| 275,1  | TS100079  | `void reserve()` discards a rejecting Promise.                      |

Sites 71, 86, 105 and 215 report `TS2322`, and site 53 reports `TS2345`. The
sound reason is the last line of each chain: `TS100075` for an array element,
`TS100074` for a property. A reason code names the message and ends the
chain. It does not replace the reported code.
