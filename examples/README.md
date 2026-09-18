# Sound mode examples

Three small projects that type-check with the `sound` compiler option of
this fork. Each has its own `README.md`, `package.json` and `tsconfig.json`
with `"sound": true`.

| Directory | What it shows |
|---|---|
| `sound-tour/` | One file per implemented rule: the sound way to write each pattern (`index.ts`) and the rejected form with its expected diagnostic (`rejected.ts`). No dependencies. |
| `effect/` | A Node project using the Effect library: typed errors, schedules, `Schema` decoding of unknown input, services. |
| `react-todo/` | A Vite + React 19 todo application: readonly props and state, a discriminated-union reducer, a checked decoder for stored JSON. |

## Build the compiler once

```sh
cd tsc && go build -o ../built/local/tsc ./cmd/tsc
```

`npx hereby build` from the repository root produces the same binary. Each
example's `check` script runs `../../built/local/tsc -p tsconfig.json`.

## What the option enforces today

Phase 1 of the design: the strict family is forced on; method-syntax members
are checked contravariantly; mutable arrays are invariant in their element
type; a write through a union-typed reference must satisfy every member
(TS100070); `x as never` (TS100071) and `catch (e: any)` (TS100072) are
rejected; generic object spread is typed as an overwrite, with a conflict
diagnostic (TS100073). Types declared in `.d.ts` files keep the standard
rules; the gates apply to declarations in your own sources. The full
23-rule design is a separate document; these examples exercise the part that
runs.
