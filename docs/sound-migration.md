# Making existing code sound

`--sound` reports code that `--strict` accepts but that can fail at runtime. On existing projects most reports are not compiler mistakes. They point at code that relies on an assumption the types never checked.

This guide covers the causes in the order that clears the most reports for the least work. The counts come from 14 open-source projects (Effect, Hono, Zod, class-validator, commander and others). Sound mode added 39,477 reports to them; the causes below explain about 80%.

| Cause | Reports | Fix applies |
| --- | --- | --- |
| [Dependencies without a sound contract](#dependencies-without-a-sound-contract) | 4,834 | once per import |
| [`any`](#any) | 7,060 | once per boundary |
| [Type assertions](#type-assertions) | 4,031 | once per boundary |
| [Index reads](#index-reads) | 9,089 | at each read |
| [Sparse arrays](#sparse-arrays) | 1,780 | at each iteration |
| [Callbacks that receive extra arguments](#callbacks-that-receive-extra-arguments) | 1,341 | at each callback |

To see your own mix, count the reports by code:

```sh
tsc -p . --noEmit --sound --pretty false | grep -o 'error TS[0-9]*' | sort | uniq -c | sort -rn
```

## Dependencies without a sound contract

```ts
import * as semver from "semver";
semver.valid("1.2.3"); // TS18046: 'semver' is of type 'unknown'.
```

A `.d.ts` file describes a package but does not prove it. Sound mode reads every value imported from an unchecked declaration or a JavaScript file as `unknown`, whatever the import form: named, default, namespace or `import x = require(...)`.

**Fix:** If the dependency is built with `--sound --declaration`, its `.d.ts` starts with `/* @sound contract */` and needs nothing more. Otherwise, state that you trust it, right before the import:

```ts
/* @sound assume semver */
import * as semver from "semver";
semver.valid("1.2.3");
```

The comment names the module specifier exactly as written, without quotes, and must be the last thing before the import. It applies to that import only. Each one is a trust boundary: review the package before adding it.

The comment trusts only declarations from the package it names, including the package's own files that it re-exports. A value that the package re-exports from another package stays `unknown`: import it from that package, and assume that import. Likewise, assuming one of your own modules does not trust what it re-exports from an unchecked package; assume the package where you import it.

The same holds for globals that an unchecked declaration file adds, such as `process`, `Buffer` and `require` from `@types/node`: sound mode reads them as `unknown` (TS18046). A comment cannot assume a global. Import the value from its module instead, and assume that import:

```ts
/* @sound assume node:process */
import process from "node:process";
const home = process.env.HOME;
```

Globals declared in the default lib, such as `console` with `lib.dom`, need nothing.

## `any`

```ts
function size(x: any): number {
  return x.length; // TS18046: 'x' is of type 'unknown'.
}
```

`any` switches off checking for every value it touches. Sound mode reads `any`, in annotations and in expressions such as `JSON.parse(text)` or `value as any`, as `unknown`.

**Fix:** Write `unknown` and check the value before use:

```ts
function size(x: unknown): number {
  return typeof x === "string" ? x.length : 0;
}
```

## Type assertions

```ts
interface Config { port: number }
function load(text: string): Config {
  return JSON.parse(text) as Config; // TS100085
}
```

`load('{"port":"80"}').port + 1` is `"801"`. Sound mode accepts an assertion only when the value already has the target type.

**Fix:** Check each field and build the value from what you checked:

```ts
interface Config { port: number }
function load(text: string): Config {
  const value: unknown = JSON.parse(text);
  if (typeof value === "object" && value !== null && "port" in value && typeof value.port === "number") {
    return { port: value.port };
  }
  throw new Error("invalid config");
}
```

A type predicate such as `(x: unknown): x is Config` reports TS100091 here: TypeScript's narrowing does not prove that `x` is a `Config`. Prefer a function that returns the checked value.

## Index reads

```ts
function first(xs: readonly string[]): string {
  return xs[0]; // TS2322: Type 'string | undefined' is not assignable to type 'string'.
}
```

`first([]).toUpperCase()` throws a `TypeError`. Sound mode always applies `noUncheckedIndexedAccess`: an index read may return `undefined`.

**Fix:** Handle the missing case where it happens:

```ts
function first(xs: readonly string[]): string {
  const x = xs[0];
  if (x === undefined) throw new Error("empty list");
  return x;
}
```

Use `xs[0] ?? fallback` when a default makes sense.

## Sparse arrays

```ts
function total(xs: readonly number[]): number {
  let n = 0;
  for (const x of xs) n += x; // TS18048: 'x' is possibly 'undefined'.
  return n;
}
```

An array can have holes: `total([1, , 3])` returns `NaN`. `for...of` and spreads visit holes as `undefined`. For the same reason, sound mode rejects a `T[]` where an `Iterable<T>` is expected.

**Fix:** Use a method that skips holes, or check each element:

```ts
function total(xs: readonly number[]): number {
  return xs.reduce((n, x) => n + x, 0);
}
```

`forEach`, `map`, `filter` and `reduce` skip holes. A function declaration can also require a dense argument:

```ts
function total(/* @sound requires dense */ xs: readonly number[]): number {
  let n = 0;
  for (const x of xs) n += x;
  return n;
}
const values = Object.freeze([1, 2, 3]);
total(values);
```

The parameter must be a `readonly` array. Callers must pass a `const` bound to a frozen array literal without holes or spreads, or a parameter with the same requirement. A copy such as `Object.freeze([...xs])` does not count.

## Callbacks that receive extra arguments

```ts
const nums = ["1", "2", "3"].map(parseInt); // TS2345
```

`map` passes the index as a second argument, and `parseInt` reads it as the radix: the result is `[1, NaN, NaN]`. Sound mode accepts a function with optional parameters as a callback only when it can see that the function ignores the extra arguments.

**Fix:** Pass exactly the arguments you mean:

```ts
const nums = ["1", "2", "3"].map((s) => parseInt(s));
```

The same rule rejects a callback whose required parameter the caller may omit: `(value, args: T | undefined) => …` where `(value, args?: T) => …` is expected. Mark the parameter optional, `args?: T`.

## Calls through `Function`

```ts
export function run(handler: unknown, req: { url: string }) {
  if (typeof handler === "function") handler(req); // TS100093
}
```

`typeof x === "function"` narrows `x` to `Function`, which has no parameter types. The function could store `req` or write a different type into it, and nothing checks that. Sound mode accepts a call through `Function` only when every argument is a primitive, which the callee cannot change.

**Fix:** Give the value a function type, or pass only primitives:

```ts
type Handler = (req: { readonly url: string }) => void;
export function run(handler: Handler, req: { url: string }) {
  handler(req);
}
```

## Live imports across calls

An import of `export let state` reads the current value each time. Suppose `state` is either `{ kind: "on"; value: string }` or `{ kind: "off" }`. A call to `reset()` can replace it with the second variant.

```ts
import { state, reset } from "./state.js";
if (state.kind === "on") {
  reset();
  state.value.length; // TS2339
}
```

**Fix:** If you need the original string, save it before the call. The same pattern works across `await` and `yield`.

```ts
if (state.kind === "on") {
  const value = state.value;
  reset();
  value.length;
}
```

If you need the current value, check `state.kind` again after the call. Saving just the old `kind` tells you nothing about the new `state`. Saving an object in a `const` keeps the reference stable, but other code can still change its properties.

## Known gaps

- A global that the default lib declares stays trusted with every declaration merged into it, including overloads an unchecked package adds, such as `setTimeout` from `@types/node` with `lib.dom`.

Report a case that the compiler rejects although it cannot fail at runtime as described in [Report an issue](../README.md#report-an-issue).
