# Sound mode examples

Three small projects that type-check with the `sound` compiler option of
this fork. Each has its own `README.md`, `package.json` and `tsconfig.json`
with `"sound": true`.

| Directory | What it shows |
|---|---|
| `sound-tour/` | One section per implemented rule: the sound way to write each pattern (`index.ts`) and the rejected form with its expected diagnostic (`rejected.ts`). No dependencies. |
| `effect/` | A Node project using the Effect library: typed errors, schedules, `Schema` decoding of unknown input, services. |
| `react-todo/` | A Vite + React 19 todo application: readonly props and state, a discriminated-union reducer, a checked decoder for stored JSON. |

## Build the compiler once

```sh
cd tsc && go build -o ../built/local/tsc ./cmd/tsc
```

`npx hereby build` from the repository root produces the same binary. Each
example's `check` script runs `../../built/local/tsc -p tsconfig.json`.

## What the option enforces today

- The strict family is forced on.
- A method-syntax member is checked contravariantly, like a function
  property.
- A mutable array's element type must be identical to the target's. A
  readonly array stays covariant, so `Dog[]` still goes into
  `readonly Animal[]`. A fresh array literal is exempt.
- A writable property's type must be identical to the target's. Readonly
  properties, getters and methods stay covariant. A fresh object literal is
  exempt, and so is a literal returned from a function whose return type was
  inferred. `unknown` gets no pass; `any` does.
- A write through a union-typed reference must satisfy every member's
  property type (TS100070).
- `x as never` (TS100071) and `catch (e: any)` (TS100072) are rejected.
- Generic object spread is typed as an overwrite, with a conflict diagnostic
  for two concrete operands (TS100073).
- `exactOptionalPropertyTypes` is forced on for optional properties declared
  in your own `.ts` sources, and for `Partial<>` of them. A project that sets
  the option itself keeps the ordinary rule everywhere.
- For a generic declared in a `.ts` source, variance is read off the
  declaration's syntax. A wrong `out T` is rejected with TS2636. A type
  parameter in a conditional type's check clause is unmeasurable, so the
  comparison falls back to structure.

## The trust boundary

A gate fires only where a value flows into a target that your own `.ts`
sources declare: an assignment, an argument, a return, a property
initializer, a default. A call into a signature declared in a `.d.ts` file or
in the bundled lib keeps TypeScript's ordinary rules, because a program does
not choose how its dependencies were written. Declaration conformance is not
a value flow, so `interface B extends A` is unaffected, and `extends` inside
a conditional type is a classification question, not a write.

## Reason codes

TS100074 and TS100075 name the reason at the end of a diagnostic chain, not
the reported error. An array failure reports TS2322 or TS2345 and ends with
the TS100075 text; a property failure reports TS2322 and ends with the
TS100074 text. A reason ends the chain: nested failures are not walked a
second time.

The full 23-rule design is a separate document; these examples exercise the
part that runs.
