# sound-tour

A tour of every rule sound mode enforces today (Phase 1 of the design), one
section per rule.

- `index.ts` — each rule's section shows the SOUND-COMPLIANT way to write
  the pattern it would otherwise reject. The file type-checks clean under
  sound mode and runs at runtime, printing one line per section.
- `rejected.ts` — the same patterns, written the UNSOUND way. Each offending
  line carries a trailing `// sound-error: TS<code>` comment and a one-line
  comment on the runtime failure sound mode prevents. This file is excluded
  from `tsconfig.json` and checked only through `tsconfig.rejected.json`.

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
npm run run              # node --experimental-strip-types index.ts
```

`npm run check` exits 0 with no output: `index.ts` is sound-compliant.

`npm run check:rejected` is expected to fail, exiting 2 with exactly these
diagnostics:

```
rejected.ts(37,5): error TS2322: Type '(d: Dog) => void' is not assignable to type '(a: Animal) => void'.
rejected.ts(52,13): error TS2345: Argument of type 'Dog[]' is not assignable to parameter of type 'Animal[]'.
rejected.ts(70,5): error TS100070: Sound mode: type '"oops"' cannot be written to property 'value' through a union type; the member property types are 'string', 'number' and a write must satisfy all of them.
rejected.ts(80,15): error TS100071: Sound mode: 'never' is not a valid type assertion target.
rejected.ts(99,15): error TS100072: Sound mode: a catch clause variable cannot be annotated 'any'; use 'unknown' instead.
rejected.ts(114,5): error TS2322: Type 'Omit<T, "value"> & { value: string; }' is not assignable to type 'T'.
rejected.ts(125,5): error TS100073: Sound mode: property 'x' has conflicting types 'number' and 'string' in this object spread.
```

`rejected.ts` compiled a second time with `"sound": false` (same compiler,
same file) reports zero diagnostics — every one of the seven errors above
comes from sound mode, not from an ordinary type mistake.

`npm run run` prints one line per section of `index.ts`, ending with
`found: Rex says woof`.

## Phase 1 versus the full design

The design document (`.workplace/docs/sound-plan-v5.md`) defines 23 rules,
S1 through S23. This tour, and sound mode as built today, cover only Phase
1: the strict family forced on, method-syntax contravariance (S4), array
invariance (S3), the union-write intersection rule (part of S13, TS100070),
the `never`-cast and `catch (e: any)` bans (both part of S1, TS100071 and
TS100072), and the generic-spread overwrite rule (S10, TS100073). The other
eighteen rules — typed exceptions, Promise rejection tracking, initialization
order, overload checking, and the rest — are designed but not implemented;
they compile and run under today's sound mode exactly as they would without
it.
