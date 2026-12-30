# TypeScript Sound Mode

**What if TypeScript had a stricter mode than `strict`?**

TypeScript Sound Mode is an experimental fork of [TypeScript](https://github.com/microsoft/TypeScript). Its `--sound` flag catches bugs that `--strict` misses and accepts some safe code that `--strict` rejects.

This code passes `--strict` and crashes on the last line:

```ts
const counter = { value: 1 };
const alias: { value: number | string } = counter;

alias.value = "one";
counter.value.toFixed(); // TypeError: counter.value.toFixed is not a function
```

Both names refer to the same object. Writing `"one"` through `alias` changes `counter.value`, but TypeScript still treats it as a number.

`--sound` rejects the assignment to `alias` on line 2. If you only need to read the value, use `{ readonly value: number | string }`. Now the assignment is safe and the compiler rejects the write on line 4.

## What changes?

`--sound` enables all `strict` checks. Here's how the two modes handle the linked examples:

| Example | `--strict` | `--sound` |
| --- | --- | --- |
| [Give a writable property a wider type](examples/sound-tour/checks.md#writable-properties) | Allows the assignment | Rejects the assignment |
| [Pass a `number[]` to a function that adds strings](examples/sound-tour/checks.md#mutable-arrays) | Allows the call | Rejects the call |
| [Leave a case out of a `switch`](examples/sound-tour/checks.md#missing-switch-cases) | Compiles | Names the missing case |
| [Declare what a function can throw](examples/sound-tour/checks.md#thrown-errors) | No `throws` clause | Checks `throws E` |
| [Describe how a Promise can fail](examples/sound-tour/checks.md#typed-errors-and-promise-rejections) | `Promise<T>` | `Promise<T, E>` |
| [Check a nested tag](examples/sound-tour/checks.md#narrowing-on-a-nested-tag) | Keeps both possible types | Narrows the whole object |
| [Filter with a function that has two returns](examples/sound-tour/checks.md#type-guards-with-multiple-returns) | Keeps the mixed array type | Infers `string[]` |

[Try it](#try-it) · [Explore all 24 examples and fixes](examples/sound-tour/checks.md)

### Typed errors and Promise rejections

`Promise<number>` tells you what you get on success. What can go wrong, and who handles it?

```ts
declare function fetchConfig(): Promise<string, "offline"> throws never;
declare function parsePort(text: string): number throws "invalid port";

async function loadPort(): Promise<number, "offline" | "invalid port"> {
  return parsePort(await fetchConfig());
}

loadPort(); // TS100079: nobody handles the rejection
```

`throws never` means the call to `fetchConfig()` can't throw synchronously. The Promise it returns can still reject with `"offline"`. If it succeeds, `parsePort()` can throw `"invalid port"`. Either failure rejects the Promise returned by `loadPort()`.

Replace the last line with `loadPort().catch(() => 8080)` to supply a default port. If you use `try` and `catch`, [see why `return await` matters](examples/sound-tour/checks.md#returning-a-promise-inside-try).

### More precise inference

Here the status tells you what kind of value you have, even though it's nested inside `meta`:

```ts
type Result =
  | { meta: { status: "ok" }; value: number }
  | { meta: { status: "error" }; value: string };

function format(result: Result) {
  if (result.meta.status === "ok") return result.value.toFixed();
  return result.value.toUpperCase();
}
```

With `--strict`, both calls fail to type-check because `result.value` is still `string | number`. With `--sound`, the compiler knows it's a number in the first branch and a string in the second. You can keep the data shape your API gives you.

## Try it

Build the fork with [Go 1.27 or later](https://go.dev/dl/). The `typescript` package on npm doesn't include `--sound`.

```sh
git clone --depth 1 https://github.com/davesnx/typescript-mode-sound.git
cd typescript-mode-sound
go build -o built/local/tsc ./tsc/cmd/tsc
```

Check the [same file](examples/sound-tour/rejected.ts) in both modes:

```sh
./built/local/tsc -p examples/sound-tour/tsconfig.rejected.json --sound false
./built/local/tsc -p examples/sound-tour/tsconfig.rejected.json --sound
```

The first command passes silently with `strict` enabled. The second reports **21 errors**. Each `// expected:` comment marks an error and gives its code.

Compare the [working versions](examples/sound-tour/index.ts). This command should pass silently:

```sh
./built/local/tsc -p examples/sound-tour
```

To check your own project without emitting JavaScript, run this from the fork's root:

```sh
./built/local/tsc --sound --noEmit -p /path/to/your/tsconfig.json
```

You can also set `"sound": true` under `compilerOptions` when you use this fork's `tsc`.

## Why soundness?

When the compiler says a value is a number, can you rely on it being a number when the code runs? In the opening example, the answer depends on who else can write to the object.

This fork explores how far TypeScript can go toward keeping that promise while preserving familiar JavaScript patterns. For example, a function that takes `Animal[]` can put a cat into an array of dogs. A function that takes `readonly Animal[]` can still [read every dog's name](examples/sound-tour/index.ts#L60-L64) without copying the array.

## Example projects

- [Sound tour](examples/sound-tour/index.ts): run the working examples with `npm --prefix examples/sound-tour run run` from the repository root using Node.js with type stripping.
- [React todo app](examples/react-todo/src/state/todos.ts): follow a reducer that updates a read-only list of todos.
- [Effect](examples/effect/src/tagged-errors.ts): see how a user lookup handles a missing user and a timeout separately.

To check the [React app](examples/react-todo/) or [Effect examples](examples/effect/), run `npm ci` and then `npm run check` in that project's directory.

## Compatibility and limits

**Dependencies.** A declaration file can hide a mutation. In the tour, [`registry.admit(dogs)`](examples/sound-tour/index.ts#L278-L284) passes because [`vendor.d.ts`](examples/sound-tour/vendor.d.ts#L9-L11) declares the `Animal[]` parameter. The compiler uses TypeScript's usual argument checks for that call. Compare [the same kind of call with a local declaration](examples/sound-tour/rejected.ts#L47-L53).

**Typed errors.** `throws E` and `Promise<T, E>` require this fork with `--sound`. If you omit `E` from `Promise<T, E>`, the rejection type defaults to `unknown`. When you emit `.d.ts` files, the compiler saves the extra types in `@sound` comments. Standard TypeScript sees `Promise<T>` and ignores the comments. Keep them so other `--sound` projects can check the same error types.

## Related work

In [Concrete Types for TypeScript](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ECOOP.2015.76) (ECOOP 2015, [PDF](https://drops.dagstuhl.de/storage/00lipics/lipics-vol037-ecoop2015/LIPIcs.ECOOP.2015.76/LIPIcs.ECOOP.2015.76.pdf)), Gregor Richards, Francesco Zappa Nardelli and Jan Vitek describe [StrongScript](https://web.archive.org/web/20250420162926/https://plg.uwaterloo.ca/~dynjs/strongscript/). It lets you mark a type as concrete so the runtime can check values against it. This fork runs its extra checks at compile time with `--sound`.

## Contributing

Examples of missed errors, safe code that `--sound` rejects and compiler crashes are especially helpful. GitHub Issues is disabled for this fork. If you [open a pull request](https://github.com/davesnx/typescript-mode-sound/pulls), include a small example, your `tsconfig.json`, the fork's commit (`git rev-parse HEAD`) and what happens with `--sound` and `--sound false`.

**License:** [Apache 2.0](LICENSE.txt) · [Third-party notices](NOTICE.txt)
