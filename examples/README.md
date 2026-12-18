# Sound mode examples

Three small projects that type-check with the `sound` compiler option of
this fork. Each has its own `README.md`, `package.json` and `tsconfig.json`
with `"sound": true`.

| Directory | What it shows |
|---|---|
| [sound-tour](sound-tour/) | Run the accepted examples, then compare 21 marked diagnostics with the same file under `--sound false`. No dependencies. |
| `effect/` | A Node project using the Effect library: typed errors, schedules, `Schema` decoding of unknown input, services. |
| `react-todo/` | A Vite + React 19 todo application: readonly props and state, a discriminated-union reducer, a checked decoder for stored JSON. |

## Build the compiler once

```sh
go build -o built/local/tsc ./tsc/cmd/tsc
```

`npx hereby build` from the repository root produces the same binary. Each
example's `check` script runs `../../built/local/tsc -p tsconfig.json`.

## What the option enforces today

- The strict family is forced on.
- A switch over a finite set of values can report missing cases (TS100083)
  and duplicate cases (TS100084). A nested tag can narrow the enclosing
  object, including through an inferred type guard with multiple returns.
  The [getter example](sound-tour/index.ts#L322-L337) shows why a switch
  sometimes needs a saved value.
- A call that deletes a property can invalidate a previous check (TS100076).
  The compiler also checks return values against individual overloads
  (TS100077) and detects callbacks that read a binding too early (TS100080).
- A synchronous `throws E` or typed `@throws` annotation limits the errors
  that can escape (TS100078). `Promise<T, E>` describes a rejection of
  type `E`. Discarding a known rejecting Promise can trigger TS100079.
  See [typed errors and Promise rejections](../README.md#typed-errors-and-promise-rejections).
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

The stricter checks on writable properties, arrays and method parameters
apply when a value flows into a target declared in your `.ts` sources.
For example, the tour passes `Dog[]` to `VendorRegistry.admit(Animal[])`
because [vendor.d.ts](sound-tour/vendor.d.ts) declares the parameter.
Moving that signature into `index.ts` changes the result.

The compiler can still read `@sound` comments in `.d.ts` files for throws,
rejections, property writes and callback timing. Without those contracts,
it may miss effects inside a dependency. The bundled `Promise` declarations
also expose the rejection type when `--sound` is on.

## Reason codes

TS100074 and TS100075 name the reason at the end of a diagnostic chain, not
the reported error. An array failure reports TS2322 or TS2345 and ends with
the TS100075 text; a property failure reports TS2322 and ends with the
TS100074 text. A reason ends the chain: nested failures are not walked a
second time.

The full 23-rule design is a separate document; these examples exercise the
part that runs.
