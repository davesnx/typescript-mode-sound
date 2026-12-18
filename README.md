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

`--sound` also checks [whether a property is still safe to use after a function call](#narrowing-after-a-function-call) and [who handles thrown errors and rejected Promises](#typed-errors-and-promise-rejections).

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

The first command passes with `strict` enabled. The second reports 13 errors. The [tour](examples/sound-tour/) pairs each error with [code that passes](examples/sound-tour/index.ts).

To check your own project without emitting JavaScript, run this from the fork's root:

```sh
./built/local/tsc --sound --noEmit -p /path/to/your/tsconfig.json
```

You can also set `"sound": true` under `compilerOptions` if you use this fork's `tsc`.

## Writes through aliases and unions

`--sound` turns on the `strict` family of checks and rejects unsafe writes through aliases. The opening example works with arrays too. Passing a `Dog[]` to a function that takes `Animal[]` lets it push a `Cat` into the caller's array. If the function only reads the array, give it a `readonly Animal[]`.

A write through a union can break the link between a tag and its value:

```ts
type Result = { ok: true; value: number } | { ok: false; value: string };

function reset(result: Result) {
  result.value = 0; // What if result.ok is false?
}
```

`--strict` accepts the write. Now a caller can check `!result.ok`, call `result.value.toUpperCase()`, and find a number. `--sound` requires the write to be valid for both cases. Here, `if (result.ok) result.value = 0` is safe.

## Narrowing after a function call

How long does a check like `if (user.name)` hold? A function can change the property before you use it:

```ts
type User = { name?: string };

function clearName(user: User) {
  delete user.name;
}

function greet(user: User) {
  if (user.name) {
    clearName(user);
    return user.name.toUpperCase();
  }
}
```

`--strict` accepts `greet`. With `--sound`, the compiler sees that `clearName` deletes `name` and flags the call to `toUpperCase()`. If you want the original name, save it in a local variable before the call. If you want the current name, check it after the call.

## Typed errors and Promise rejections

`Promise<number>` tells you what you get on success. What can go wrong, and who handles it?

With `--sound`, `throws E` describes errors a function can throw when you call it. `Promise<T, E>` describes a Promise that fulfills with `T` or rejects with `E`. If you leave out `E`, the rejection type defaults to `unknown`.

```ts
declare function fetchConfig(): Promise<string, "offline"> throws never;
declare function parsePort(text: string): number throws "invalid port";

async function loadPort(): Promise<number, "offline" | "invalid port"> {
  return parsePort(await fetchConfig());
}

loadPort(); // TS100079: nobody handles the rejection
```

`throws never` means calling `fetchConfig()` can't throw synchronously. Its Promise can still reject with `"offline"`. If the request succeeds, `parsePort` can throw `"invalid port"`. Inside `loadPort`, either failure rejects the returned Promise.

`--sound` flags both `loadPort()` and `void loadPort()` because neither handles the rejection. You can return the Promise to your caller or handle the failure yourself. For example, replace the last line with:

```ts
async function portOrDefault(): Promise<number, never> {
  try {
    return await loadPort();
  } catch {
    return 8080;
  }
}
```

**Why `return await`?** If `loadPort()` rejects, `await` throws inside the `try` and the `catch` supplies the default port. Change it to `return loadPort()` and the rejection goes straight to the caller. `--sound` flags that change because `portOrDefault` declares that its Promise can never reject.

`.catch()` returns another Promise. If the handler throws, the caller still has a rejection to handle:

```ts
loadPort().catch(() => 8080); // OK: the handler returns a number
loadPort().catch(() => { throw "fallback failed"; }); // TS100079
```

This syntax requires the fork's compiler with `--sound`. When you emit declarations, the compiler stores the extra types in `@sound` comments in `.d.ts` files. Standard TypeScript sees `Promise<T>` and ignores those comments. Keep the comments if you want other `--sound` projects to check the same contracts.

## Other checks

- **Method parameters.** If an interface says `adopt(animal: Animal)`, an implementation that only accepts dogs could crash when a caller passes a cat.
- **Generic types.** The compiler checks `in` and `out` annotations. For example, `interface Sink<out T> { put(value: T): void }` declares `T` as an output but takes it as an input. The compiler also [checks the resulting property types](examples/sound-tour/rejected.ts#L209-L215) when a conditional type depends on `T`.
- **Object spreads.** In `{ ...obj, id: 1 }`, the new `id` replaces the old one. A generic function can't promise to return the original type `T` if `obj.id` could have been a string. The compiler also flags conflicting properties in `{ ...{ id: "a" }, ...{ id: 1 } }`.
- **Optional properties.** In your `.ts` files, `name?: string` allows an absent key. To allow `name: undefined` too, write `name?: string | undefined`.
- **Assertions and catch clauses.** The compiler rejects `as never` and `catch (err: any)`. Leave the catch variable unannotated to infer the error type. If the compiler can't determine what might be thrown, it uses `unknown`.
- **Overloads.** If `convert(string)` promises a string and `convert(number)` promises a number, an implementation that always returns `42` breaks the first overload.
- **Initialization order.** A callback can read a `const` before its declaration runs if the function receiving the callback calls it immediately.

Passing these checks doesn't guarantee a program is sound. For example, calls to functions declared in `.d.ts` files still use TypeScript's usual argument checks. See [the trust boundary](examples/README.md#the-trust-boundary) for details.

## In development

The build in [Try it](#try-it) doesn't include these changes yet:

- **Exhaustive switches.** If you add `"done"` to `"idle" | "running"`, the compiler would flag switches that still handle only the original two cases, even in `void` functions. A `default` covers the remaining cases. The compiler would also flag duplicate cases.
- **Nested tags and type guards.** If `result.meta.status` distinguishes success from failure, checking it would narrow `result` itself. Given a helper `isSuccess` that returns `true` for success and `false` for failure, `results.filter(isSuccess)` could infer an array of successes even when the helper uses separate `return` statements.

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

## Report an issue

GitHub Issues is currently disabled for this fork. Once it's enabled, please [open an issue here](https://github.com/davesnx/typescript-mode-sound/issues) for missed errors, safe code that `--sound` rejects, or compiler crashes.

Include a small example, your `tsconfig.json`, the fork's commit (`git rev-parse HEAD`), and what happens with `--sound` and `--sound false`.

## License

[Apache 2.0](LICENSE.txt) · [Third-party notices](NOTICE.txt)
