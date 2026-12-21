# Working toward full soundness

## The claim to prove

**Value safety:** In every execution of an accepted program under the assumptions below, each value that checked code observes has its type at that point of use. This is a proof target. An empty assumption report and successful replay alone cannot establish it.

### Accepted programs

For the first proof, take a `.ts` entry module and its transitive dependencies. Require a complete `--sound --target es2022 --module es2022` build with no skipped checks, suppressed errors or error diagnostics. Emitting JavaScript after an error does not count as acceptance. At runtime, each import of a checked module must load the unchanged JavaScript emitted for that module, including when loaded through `import()`.

The claim covers project `.ts` implementations. It excludes `.tsx`, `.mts`, `.cts` and JavaScript inputs, even with `checkJs`. A `.d.ts` describes an interface.

- **Closed program:** Check every runtime dependency from project source in the same build. Require an empty `Program.SoundAssumptions()` report. Only the default libraries and runtime behavior below remain trusted.
- **Program with external dependencies:** Name each external implementation and its contract, including the possible targets of imports the compiler cannot resolve statically. The claim covers the checked code only if every external implementation meets its contract.

### Values and failures

Start with inputs and a heap that satisfy their types. Every write must preserve the types promised through all live references. Reads, arguments, receivers, returns and promise fulfillments must satisfy their checked types, including any narrowing the checker still relies on. This holds for every finite prefix of an execution, including during module initialization, on reentrant calls, after `await` and during cleanup. Any value satisfies `unknown`. No value satisfies `never`.

An evaluation may take another step, suspend, finish with a value, throw or reject. It may run forever or stay pending. A thrown exception, including a `TypeError`, is allowed by this claim. A `string` read that produces `42` already violates it, even if the next operation throws or a handler recovers. A value observed in a typed `catch` must also match its type.

The error sets in `throws E` and `Promise<T, E>`, timely handling and resource disposal require separate proofs. For example, a read that returns `"closed"` instead of `"ok"` after disposal can violate a lifetime rule while still returning a `string`.

### Trusted behavior

Assume a conforming JavaScript runtime with sufficient stack and memory and intact built-ins. Exclude interference from shared memory, dynamically evaluated code and unmodeled changes to prototypes. Account for the following sources of trust. They can overlap.

| Source | What the proof relies on | How to test the assumption |
| --- | --- | --- |
| Default `lib.*.d.ts` files | Each built-in or host API used obeys its declared contract, including any restrictions on mutation and callback timing that the checker relies on. `SoundAssumptions()` skips these files. | Check `const x = Object.assign({}, { n: 1 })`. Read `x.n` with the standard implementation, then with a host replacement that returns `{ n: "bad" }`. |
| Each `/* @sound assume <specifier> */` import | The loaded implementation honors the imported contract. The marker lets the checker use an unverified declaration. It leaves the external dependency in the report. | For `read(): string`, swap only the provider's return from `"ok"` to `42`. Remove the marker and check that assigning this call to `string` fails. |
| Ambient declarations | The host supplies the declared values and behavior, including globals with no import. | Bind `declare function read(): string` to the same two implementations. The client type-checks with either host. |
| Every boundary [reported by `Program.SoundAssumptions()`](tsc/internal/compiler/sound.go) | Review skipped or non-project files, unresolved or external imports and dynamic imports with unknown targets. For each runtime edge, the loaded code must honor the contract used at that site. | Compare `import("./local.js")` resolving to checked `local.ts` with `import(name)`. The latter reports an unknown target. |

The report inventories the compiler's program. It can include a declaration file used only for types and cannot see everything the host loads. For each external call, account for writes through retained aliases and when callbacks can run, as well as the returned value. To reduce trust, check the producer or validate the exact value consumed and isolate shared mutable state. Reading a result as `unknown` alone leaves retained aliases intact.

## Regression cases

This module used to pass `--sound --target es2022 --module es2022` with an empty assumption report. Both `EmitChecked` and `ReplaySoundEmit` succeeded, yet `result` was the number `42`.

```ts
const a = Symbol.for("key");
const b = Symbol.for("key");
function read(pair: readonly [typeof a, string] | readonly [typeof b, number]): string {
    const [key, value] = pair;
    if (key === a) return value;
    return "miss";
}
export const result: string = read([b, 42] as const);
```

The [library declaration](tsc/internal/bundled/libs/lib.es2015.symbol.d.ts) correctly describes the registry. Both calls return the same symbol, so `key === a` can hold for either tuple. The [checker](tsc/internal/checker/checker.go) now reports TS2322 at `return value` because `value` can be a `number`.

Change the second key to `"other"` or use `Symbol("key")` for both calls. Each control passes and returns `"miss"`. The checker shares an identity for equal string literals in `Symbol.for` calls and uses `symbol` for dynamic keys, which may collide. Sound declarations preserve literal registry keys across package boundaries.

The [compiler tests](tsc/internal/compiler/sound_test.go) also pair each of these rejected programs with an accepted control.

| Rejected program | Why it fails | Safe control |
| --- | --- | --- |
| Invoke a callback that returns `text` as `string` before `var text: string = "ok"` runs in the enclosing function. | The hoisted binding can still hold `undefined` at the call (TS100080). | Initialize before the call or assign on both branches of an `if`. |
| Return a `number` parameter as `enum Flag { Off, On }` or increment a `Flag` past `On`. | `2` can escape a supposedly exhaustive check of both members. The checker rejects the return or the write (TS2322). | Do arithmetic on a `number`, then convert the result to one of the two members explicitly. |
| Pass a function returning `"oops"` through `object` to a parameter of type `object \| (() => number)`. Call it after `typeof x === "function"`. | The `object` alternative can hold a function with an unknown signature (TS2349). | Preserve the signature. For `string \| (() => number)`, only the second alternative can be a function. |
| Narrow an `unknown` value with `typeof f === "function"` and pass it `{ n: 1 }`. | `Function` has no parameter types, so the callee can write a string into `n` (TS100093). | Give `f` a function type, or pass only primitives. |
| Call `magic.go()` or `globalThis.magic.go()`, where an unchecked `@types` package declares the global `magic`. | Nothing checks that the global exists or matches its declaration (TS18046). | Import the value from a module and assume that import. |
| Narrow an imported `let` binding, call the exporting module's function that reassigns it, then read it. | An import is a live binding, so the call can replace the narrowed value (TS2339). | Copy the narrowed value into a local `const` before the call. |
| Call `read()` imported by name from an unchecked `.d.ts` that declares `read(): string`, while the package returns `42`. | The declaration is unproved, so a direct call is no safer than a namespace member (TS18046). | Add `/* @sound assume pkg */` before the import, or use a `/* @sound contract */` declaration. |
| Write `/* @sound assume ./re.js */` on an import from a project module that re-exports an unchecked package. | The comment names the project module, not the package it would trust (TS18046). | Assume the package where you import it. |
| Pass a `Generator<string, void, string>` where `Iterable<string>` is expected. | A consumer calls `next()` without a value, and the generator reads `undefined` as a `string` (TS2345). | Declare the sent type as `string \| undefined`. |

## Checking a package

Use `--sound` for both producers and consumers. The producer checks the implementation because the exported type alone cannot tell a consumer when a callback runs:

```ts
export function test() {
    function read(): string { return text; }
    function run(f: () => string = read.bind(undefined)) { return f(); }
    const result = run();
    const text = "ok";
    return result;
}
```

Creating the bound function is safe. Calling it before `text` initializes throws `ReferenceError`. The checker reports TS100080 at `run()`. Move `const text = "ok"` above `const result = run()` and the same call returns `"ok"`.

Build with `--sound --declaration`. The compiler writes `/* @sound contract */` at the start of the `.d.ts` file and records digests for the declaration, JavaScript and checked dependencies. The consumer reports TS100094 if the files no longer match. Matching digests establish consistency. They cannot identify which checks the producer ran or authenticate the producer.

When changing a check, rebuild dependencies from source before their consumers. To test [module validation](tsc/internal/compiler/sound.go), replace just the JavaScript in a warm build. Verify that the consumer rejects the mismatch and recovers when you restore the original file.

## Where the runtime can disagree

Keep a failing program and a safe version that differs in one detail. A change that rejects both can hide a regression just as easily as a change that accepts both.

| Question | Counterexample to try | Safe control |
| --- | --- | --- |
| Can another reference write the value? | Widen a writable `Array<T>` inside a `readonly` property and replace an element. | Expose `ReadonlyArray<T>` or copy the array. Test nested writable elements separately. |
| Is this still the value we checked? | Delete a dictionary entry through an alias after `Object.hasOwn`, or read a getter twice. | Save the value before mutation or check again immediately before use. |
| Which function runs, with which arguments? | Store `(s = "ok") => s.toUpperCase()` behind `() => string`, then pass it to code that supplies an index. | Forward exactly the intended arguments with a wrapper. A shorter signature alone cannot prove that extra arguments go unused. |
| When does the read happen? | Invoke a bound callback through `.apply`, omit a destructured argument, or enter an import cycle from the other module. | Initialize before invoking, supply the missing value, or defer the read. Inspect the emitted imports under both settings of `verbatimModuleSyntax`. |
| What happens on the failure path? | Return a rejecting promise from a `try` block or let a callback escape a resource's lifetime. | Await inside `try` when the local handler owns the failure. Observe cleanup order on success and failure. |
| Does a bound describe this collection? | Check an index against another array of the same length, or read a hole in a sparse array. | Keep the witness tied to the same stable value. Prove density separately from bounds. |

## Verify a change

Run these commands from the repository root with Go and Node.js available:

```sh
go test ./tsc/internal/compiler -count=1 -v -run '^TestSound(Guarantees|SeparateCompilation|Runtime)$'
go test ./tsc/internal/compiler -count=1 -run '^TestSound(Assumptions|CheckedEmit|PacketReplay|VectorReplay|RefinementReplay)$'
go test ./tsc/internal/testrunner -count=1 -run '^TestLocal$/^sound'
node --experimental-strip-types --test tools/scripts/sound-gates.test.mts
```

1. Add the pair to [the compiler tests](tsc/internal/compiler/sound_test.go). Reproduce the failure on the previous compiler. Assert the diagnostic code and location so an unrelated error cannot satisfy the negative test. Check the runtime result and any skipped tests.
2. Compare ordinary and sound builds. With `--noEmitOnError`, verify that a rejected build produces no new JavaScript in an empty output directory. For a package, test direct source, emitted declarations and the installed package. Change a transitive dependency while keeping the public type and timestamp unchanged.
3. Reverse file order and compare `--singleThreaded` with multiple checkers. Exercise fresh, incremental, project and watch builds. Restore the original input and repeat. A cached answer that depends on the previous comparison or the order of files is a bug.
4. Use the [corpus harness](.workplace/dogfood/README.md) on unchanged projects. Count repeated diagnostics and inspect the first failing expression before treating downstream errors as separate bugs. Test migrations in copies. Keep the frozen baseline and failed measurements when investigating timing noise.

## What remains unproved

The separate Go API [`EmitChecked` and `ReplaySoundEmit`](tsc/internal/compiler/soundemit.go) checks a restricted set of ES2022 modules. It requires an empty assumption report, accepts only supported operations and restricts imports to sibling modules such as `./parts.js` backed by `parts.ts`. Replay checks the emitted operations and the recorded refinement steps again. As the [registry regression](#regression-cases) illustrates, both checks can share a mistaken source judgment.

External Rocq models checked 37 statements about selected rules, their composition and concrete emission examples. Those models live outside the repository. The repository cannot independently replay them, and no theorem connects every Go checker path to the model or the full JavaScript runtime.

The next proof must show that each accepted operation preserves the types of live values across modules, including through aliases, callbacks and suspension. Keep compatibility and performance results separate from that proof. Passing examples cannot establish it, and a single accepted counterexample invalidates the corresponding guarantee.
