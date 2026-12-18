# TypeScript Sound Mode

TypeScript Sound Mode is an experimental fork of [TypeScript](https://github.com/microsoft/TypeScript). It adds `--sound` to `tsc` to catch runtime errors that `--strict` lets through.

For example, this code passes `--strict` and crashes on the last line:

```ts
const counter = { value: 1 };
const alias: { value: number | string } = counter;

alias.value = "one";
counter.value.toFixed(); // TypeError: counter.value.toFixed is not a function
```

Both names refer to the same object. Writing through `alias` turns `counter.value` into a string, but TypeScript still treats it as a number.

`--sound` rejects the assignment to `alias` on line 2. If you only need to read the value, declare `alias` as `{ readonly value: number | string }`. The compiler then rejects the write on line 4.

[Try it](#try-it) or jump to [what `--sound` checks](#what---sound-checks), including [missing switch cases](#missing-switch-cases) and [typed errors and Promise rejections](#typed-errors-and-promise-rejections).

## Try it

Build the compiler from source with [Go 1.27 or later](https://go.dev/dl/). The `typescript` package on npm doesn't include this flag.

```sh
git clone --depth 1 https://github.com/davesnx/typescript-mode-sound.git
cd typescript-mode-sound
go build -o built/local/tsc ./tsc/cmd/tsc
./built/local/tsc -p examples/sound-tour
```

The last command should finish with no output. Now check the [rejected examples](examples/sound-tour/rejected.ts) twice:

```sh
./built/local/tsc -p examples/sound-tour/tsconfig.rejected.json --sound false
./built/local/tsc -p examples/sound-tour/tsconfig.rejected.json --sound
```

The first command passes with `strict` enabled. The second reports 21 errors. Each `// expected:` comment marks an error and gives its code. Compare the rejected examples with the [working versions](examples/sound-tour/index.ts).

To run the working examples with Node.js, use:

```sh
npm --prefix examples/sound-tour run run
```

To check the [Effect examples](examples/effect/) or the [React todo app](examples/react-todo/), run `npm ci` and then `npm run check` in that project's directory.

To check your own project without emitting JavaScript, run this from the fork's root:

```sh
./built/local/tsc --sound --noEmit -p /path/to/your/tsconfig.json
```

You can also set `"sound": true` under `compilerOptions` if you use this fork's `tsc`.

`--sound` enables all `strict` checks. It can still miss errors. For example, a dependency's declarations can hide a mutation or a callback that runs immediately. In the tour, `registry.admit(dogs)` passes because [`vendor.d.ts`](examples/sound-tour/vendor.d.ts) declares `admit`. The compiler uses TypeScript's usual argument checks for that call.

## What it flagged in real projects

Each example passed with `--sound false` and failed with `--sound`. These diagnostics point to assumptions worth reviewing. They don't establish that the projects have runtime bugs.

- [Zod 3.23.8](https://github.com/colinhacks/zod/blob/ca42965df46b2f7e2747db29c40a26bcb32a51d5/src/types.ts#L5301) exports `NEVER` as `INVALID as never`. The assertion gives a real object the type `never` (`TS100071`).
- In [Hono 4.13.8](https://github.com/honojs/hono/blob/098e11912ab244c5c33931de007f04dc8e3c2929/src/adapter/aws-lambda/handler.ts#L629-L641), `getProcessor` selects a processor based on the incoming Lambda event. Its return type says the processor can handle *any* Lambda event, even when the selected processor only accepts load balancer events (`TS2322`).
- The [Redux Essentials example app](https://github.com/reduxjs/redux-essentials-example-app/blob/ec4657debf4e516a88bb91839fcc894d735a5a2e/src/api/client.ts#L44-L45) catches `err: any` and reads `err.message` without checking what was thrown (`TS100072`).

### Unhandled rejections the compiler missed

We reproduced these failures in Node.js. The compiler didn't report them in our tests:

- **[Zod 3.23.8](https://github.com/colinhacks/zod/blob/ca42965df46b2f7e2747db29c40a26bcb32a51d5/src/types.ts#L225-L230).** With a rejecting async transform, `parse("ok", { async: true })` throws a synchronous error. The caller can catch it and still get an unhandled rejection from the transform. `await schema.parseAsync("ok")` lets the caller catch the original error.
- **[Hono 4.13.8](https://github.com/honojs/hono/blob/098e11912ab244c5c33931de007f04dc8e3c2929/src/jsx/dom/server.ts#L29-L34).** `renderToString` throws when a component returns a Promise. If the component rejects, the caller never gets that Promise to handle the failure.
- **Hono streaming.** Both [`stream`](https://github.com/honojs/hono/blob/098e11912ab244c5c33931de007f04dc8e3c2929/src/helper/streaming/stream.ts#L26-L44) and [`streamSSE`](https://github.com/honojs/hono/blob/098e11912ab244c5c33931de007f04dc8e3c2929/src/helper/streaming/sse.ts#L49-L100) call `onError` when the producer fails. If `onError` itself rejects, the response can still return HTTP 200 while Node reports an unhandled rejection.

## Related work

In [Concrete Types for TypeScript](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ECOOP.2015.76) (ECOOP 2015), Gregor Richards, Francesco Zappa Nardelli and Jan Vitek describe StrongScript. It lets you mark a type as concrete so the runtime can check values against it. This fork runs its extra checks at compile time with `--sound`.

## Report an issue

GitHub Issues is currently disabled for this fork. Once it's enabled, please [open an issue here](https://github.com/davesnx/typescript-mode-sound/issues) for missed errors, safe code that `--sound` rejects, or compiler crashes.

Include a small example, your `tsconfig.json`, the fork's commit (`git rev-parse HEAD`), and what happens with `--sound` and `--sound false`.

## What `--sound` checks

Try one example at a time. Save it as `example.ts` in the repository root and run `./built/local/tsc --sound --noEmit example.ts`. A `// TS…` comment marks the one error to expect. `// OK` means the example passes.

### Writable properties

```ts
const order = { item: { price: 10 } };
const cart: { item: { price: number | null } } = order; // TS2322
cart.item.price = null;
```

**Why:** `cart` and `order` share the same item. Writing `null` through `cart` would change `order.item.price` to `null`. Code that reads `order` still expects a number.

**Fix:** If a price can be `null`, declare `price: number | null` on `order` too.

### Mutable arrays

```ts
function addLabel(items: (number | string)[]) {
  items.push("total");
}
const counts = [1, 2];
addLabel(counts); // TS2345
```

**Why:** `counts` is a `number[]`. The function would put a string in it.

**Fix:** If the array should hold both types, declare `const counts: (number | string)[] = [1, 2]`. If a function only reads the array, give it a `readonly (number | string)[]`.

### Writes through unions

```ts
type Result = { ok: true; value: number } | { ok: false; value: string };

function reset(result: Result) {
  result.value = 0; // TS100070
}
```

**Why:** When `ok` is `false`, `value` must be a string. The assignment writes a number in both cases.

**Fix:** Check the tag first: `if (result.ok) result.value = 0`.

[Related TypeScript discussion: #33911](https://github.com/microsoft/TypeScript/issues/33911)

### Narrowing after a function call

```ts
type User = { name?: string };
function clearName(user: User) { delete user.name; }

function greet(user: User) {
  if (user.name) {
    clearName(user);
    return user.name.toUpperCase(); // TS100076
  }
}
```

**Why:** `user.name` was a string when the `if` ran. `clearName` deleted it. Calling `toUpperCase()` on `undefined` throws.

**Fix:** [Save the name before the call](examples/sound-tour/index.ts#L339-L351) if you want the original value. Check `user.name` again after the call if you want the current value.

### Optional properties

```ts
type Options = { label?: string };
const options: Options = { label: undefined }; // TS2375
```

**Why:** `label?` lets you leave the key out. Here the key exists, so its value must be a string.

**Fix:** Use `{}` to omit the key. To allow an explicit `undefined`, write `label?: string | undefined`.

### Conflicting properties in object spreads

```ts
const defaults = { port: 8080 };
const config = { ...defaults, ...{ port: "3000" } }; // TS100073
```

**Why:** Both objects have a `port`. The second spread replaces the number `8080` with the string `"3000"`.

**Fix:** Use `port: 3000` in the second object.

### Generic object spreads

```ts
function formatId<T extends { id: number }>(row: T): T {
  return { ...row, id: String(row.id) }; // TS2322
}
```

**Why:** The return type `T` tells the caller that `id` is still a number. `String(row.id)` makes it a string.

**Fix:** Remove `: T` after the closing `)`. The compiler then infers that the returned `id` is a string.

[Related TypeScript discussion: #50559](https://github.com/microsoft/TypeScript/issues/50559)

### Method parameters

```ts
interface Printer { print(value: string | number): void }
const printer: Printer = {
  print(value: string) { console.log(value.toUpperCase()); } // TS2322
};
printer.print(42);
```

**Why:** `Printer` allows `42`. The method calls `toUpperCase()`, which numbers don't have.

**Fix:** Accept `string | number` and call `String(value).toUpperCase()`.

[Related TypeScript discussion: #57783](https://github.com/microsoft/TypeScript/issues/57783)

### Overload return types

```ts
function convert(x: string): string;
function convert(x: number): number;
function convert(x: string | number): string | number {
  return 42; // TS100077
}
```

**Why:** The first overload says `convert("a")` returns a string. The implementation always returns a number.

**Fix:** Return `x` to satisfy both overloads.

[Related TypeScript discussion: #13225](https://github.com/microsoft/TypeScript/issues/13225)

### Initialization order

```ts
function runNow(fn: () => void) { fn(); }
runNow(() => console.log(port)); // TS100080
const port = 8080;
```

**Why:** `runNow` calls the function immediately. It reads `port` before `const port = 8080` runs.

**Fix:** Move `const port = 8080` above the call to `runNow`.

### Generic inputs and outputs

```ts
interface Sink<out T> { // TS2636
  put(value: T): void;
}
```

**Why:** `out T` declares `T` as an output. `put` uses `T` as an input.

**Fix:** Write `Sink<in T>` or leave the direction out and write `Sink<T>`.

### Conditional property types

```ts
interface Box<T> { value: T extends string ? number : boolean }
const box: Box<string> = { value: 1 };
const wider: Box<string | number> = box; // TS2322
wider.value = false;
```

**Why:** `box.value` must be a number. `wider.value` allows a number or a boolean. Writing `false` through `wider` would change `box.value` too.

**Fix:** Give `wider` its own object. Replace `= box` with `= { ...box }`.

### Assertions to `never`

```ts
const count: number = "42" as never; // TS100071
count.toFixed();
```

**Why:** `as never` lets `"42"` pass as a number. The value is still a string, so `toFixed()` throws.

**Fix:** Convert the string with `Number("42")`.

### Catch variables typed as `any`

```ts
try {
  throw "offline";
} catch (error: any) { // TS100072
  console.log(error.message);
}
```

**Why:** `any` allows `error.message` even though the thrown string has no `message` property.

**Fix:** Write `catch (error)` and log `error` directly. The compiler infers the thrown type when it can. Otherwise it uses `unknown`.

### Thrown errors

```ts
function parsePort(text: string): number throws never {
  if (text === "") throw "empty"; // TS100078
  return Number(text);
}
```

**Why:** `throws never` says the function can't throw. An empty string makes it throw `"empty"`.

**Fix:** Declare `throws "empty"` or return a default port for empty input.

### Catch types that miss an error

```ts
declare function read(): string throws "offline" | "timeout";
try {
  read();
} catch (error: "offline") { // TS100081
  console.log(error);
}
```

**Why:** `read()` can throw either string. The `catch` runs for both, but its type leaves out `"timeout"`.

**Fix:** Write `catch (error)` so the compiler infers `"offline" | "timeout"`.

### Typed errors and Promise rejections

In `Promise<T, E>`, `T` is the success type and `E` is the rejection type. If you omit `E`, it defaults to `unknown`.

```ts
declare function fetchConfig(): Promise<string, "offline"> throws never;
declare function parsePort(text: string): number throws "invalid port";

async function loadPort(): Promise<number, "offline" | "invalid port"> {
  return parsePort(await fetchConfig());
}
loadPort(); // TS100079
```

**Why:** `fetchConfig()` can reject with `"offline"`. `parsePort()` can throw `"invalid port"`. Either failure rejects the Promise from `loadPort()`. The last line ignores that Promise.

**Fix:** Handle the rejection with `loadPort().catch(() => 8080)` or return the Promise to your caller. `void loadPort()` still leaves the rejection unhandled.

### Returning a Promise inside `try`

```ts
declare function loadPort(): Promise<number, "offline"> throws never;

async function portOrDefault(): Promise<number, never> { // TS100079
  try {
    return loadPort();
  } catch {
    return 8080;
  }
}
```

**Why:** `Promise<number, never>` says the returned Promise can't reject. `return loadPort()` passes the rejection to the caller, so the local `catch` never runs.

**Fix:** Write `return await loadPort()`. Now a rejection throws inside the `try` and the `catch` returns `8080`. The [tour](examples/sound-tour/index.ts#L368-L385) uses the same pattern to handle a rejected reservation.

### Errors thrown inside `.catch()`

```ts
declare function loadPort(): Promise<number, "offline"> throws never;
loadPort().catch(() => { throw "fallback failed"; }); // TS100079
```

**Why:** `.catch()` returns a new Promise. Throwing inside the handler rejects that Promise with `"fallback failed"`. No one handles the new rejection.

**Fix:** Return a value from the handler, as in `loadPort().catch(() => 8080)`, or handle the new rejection.

### Missing switch cases

```ts
function logState(state: "on" | "off") {
  switch (state) { // TS100083
    case "on": console.log("Enabled"); break;
  }
}
```

**Why:** `state` can be `"off"`. When it is, the switch does nothing.

**Fix:** Add `case "off": console.log("Disabled"); break;`. A `default` also covers any remaining values.

### Duplicate switch cases

```ts
function label(n: number) {
  switch (n) {
    case 1: return "one";
    case 1: return "two"; // TS100084
    default: return "other";
  }
}
```

**Why:** Both cases test for `1`. The first returns immediately, so the second never runs. Passing `2` gives you `"other"`.

**Fix:** Change the second `case 1` to `case 2`.

### Reading a getter twice

```ts
let reads = 0;
const gate = {
  get state(): "open" | "closed" {
    return ++reads === 1 ? "closed" : "open";
  }
};

function closedGate(): "closed" | undefined {
  switch (gate.state) {
    case "open": return undefined;
    case "closed": return gate.state; // TS2322
  }
}
```

**Why:** On the first call, `switch` reads `"closed"`. The `return` reads the getter again and gets `"open"`, which the function's return type excludes.

**Fix:** Return `"closed"` in that case. If you need the original value in several places, [save it in a `const`](examples/sound-tour/index.ts#L322-L337) before the switch.

### Narrowing on a nested tag

```ts
type Result =
  | { meta: { status: "ok" }; value: number }
  | { meta: { status: "error" }; value: string };

function format(result: Result) {
  if (result.meta.status === "ok") return result.value.toFixed(); // OK
  return result.value.toUpperCase();
}
```

**Why:** Only the first kind of result has `status: "ok"`. Checking `result.meta.status` tells the compiler that `result.value` is a number there. After the first `return`, only the string case remains.

**Try:** Replace `toFixed()` with `toUpperCase()`. The compiler tells you that a number has no `toUpperCase()` method.

### Type guards with multiple returns

```ts
function isString(value: string | number) {
  if (typeof value === "number") return false;
  return true;
}
const words: string[] = [1, "two"].filter(isString); // OK
```

**Why:** `isString` returns `false` for every number and `true` for every string. The compiler infers a type guard from both returns. It knows `filter` keeps only strings. The [tour](examples/sound-tour/index.ts#L302-L320) shows the same check with a switch on a nested tag.

**Try:** Change `return true` to `return value.length > 0`. Now `false` can also mean an empty string. The compiler can no longer infer the same type guard.

---

`throws E` and `Promise<T, E>` require this fork with `--sound`. When you emit `.d.ts` files, the compiler saves the extra types in `@sound` comments. Standard TypeScript sees `Promise<T>` and ignores the comments. Keep them so other `--sound` projects can check the same error types.

**License:** [Apache 2.0](LICENSE.txt) · [Third-party notices](NOTICE.txt)
