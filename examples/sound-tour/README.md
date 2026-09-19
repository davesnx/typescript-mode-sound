# sound-tour

A tour of every rule sound mode enforces today, one section per rule.

- `index.ts` — each rule's section shows the SOUND-COMPLIANT way to write
  the pattern it would otherwise reject. The file type-checks clean under
  sound mode and runs at runtime, printing one line per section.
- `rejected.ts` — the same patterns, written the UNSOUND way. Each offending
  line carries a trailing `// expected: TS<code>` comment and a one-line
  comment on the runtime failure sound mode prevents. This file is excluded
  from `tsconfig.json` and checked only through `tsconfig.rejected.json`.
- `vendor.d.ts` — the declaration-file side of the trust boundary. Sound mode
  gates a value flow only when the target is declared in a `.ts` source.
  Both programs include this file.

## Build the compiler

From the repository root:

```sh
cd tsc && go build -o ../built/local/tsc ./cmd/tsc
```

or, equivalently:

```sh
npx hereby build
```

## Run the scripts

From this directory:

```sh
npm run check            # ../../built/local/tsc -p tsconfig.json
npm run check:rejected   # ../../built/local/tsc -p tsconfig.rejected.json
npm run check:baseline   # the same file with --sound false
npm run run              # node --experimental-strip-types index.ts
```

`npm run check` exits 0 with no output: `index.ts` is sound-compliant.

`npm run check:baseline` exits 0 with no output too. Every diagnostic below
comes from sound mode, not from an ordinary type mistake.

`npm run run` prints one line per section of `index.ts`, ending with
`found: Rex says woof`.

## Expected diagnostics

`npm run check:rejected` exits 2 with exactly these thirteen diagnostics.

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

Sites 71, 86, 105 and 215 report `TS2322`, and site 53 reports `TS2345`. The
sound reason is the last line of each chain: `TS100075` for an array element,
`TS100074` for a property. A reason code names the message and ends the
chain. It does not replace the reported code.

## What this tour covers

The design document (`.workplace/docs/sound-plan-v5.md`) defines 23 rules, S1
through S23. Sound mode as built today enforces:

- the strict family, forced on;
- method-syntax contravariance (S4);
- mutable array element identity (S3), with readonly arrays still covariant
  and fresh array literals exempt;
- mutable property identity (S3), with readonly properties, getters and
  methods still covariant, and fresh object literals exempt;
- the union-write intersection rule (part of S13, TS100070);
- the `never`-cast and `catch (e: any)` bans (both part of S1, TS100071 and
  TS100072);
- the generic-spread overwrite rule (S10, TS100073);
- `exactOptionalPropertyTypes`, scoped to properties declared in `.ts`
  sources;
- syntactic declaration-site variance for generics declared in `.ts` sources
  (S16).

The other rules — typed exceptions, Promise rejection tracking,
initialization order, overload checking, and the rest — are designed but not
implemented. They compile and run under today's sound mode exactly as they
would without it.
