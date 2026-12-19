# Working toward full soundness

Start with a program the compiler accepts and a runtime observation that contradicts its type. Keep that program and a safe version that differs in one detail. A change that rejects both can hide a regression just as easily as a change that accepts both.

## One checker, versioned package evidence

Use `--sound` for both producers and consumers. There is no version selector. Versions 1 and 2 identify what the producing compiler checked before it wrote a declaration. The source language is shared, and fixing a missed error can change the verdict on existing code.

For example, an earlier compiler accepted this function and emitted a version 1 declaration that agreed with its JavaScript:

```ts
export function test() {
    function read(): string { return text; }
    function run(f: () => string = read.bind(undefined)) { return f(); }
    const result = run();
    const text = "ok";
    return result;
}
```

Creating the bound function is safe. Calling it before `text` initializes throws `ReferenceError`. Move `const text = "ok"` above `const result = run()` and the same call returns `"ok"`. The declaration `test(): string` cannot distinguish those implementations.

The current checker reports TS100080 on the early call. A consumer reports TS100094 for a version 1 package, even when the old declaration and JavaScript match. Rebuild the dependency from source, then its dependents, using the same compiler with `--sound --declaration`. Ship the resulting `.d.ts` and JavaScript together. Editing a header cannot rerun a check.

When changing the format, follow `SoundContractHeader` from [compiler options](tsc/internal/core/compileroptions.go) through the printer and parser to [module validation](tsc/internal/compiler/sound.go). Test a safe old package too. Replace just its declaration in a warm build and restore the current one. The consumer must reject the old evidence and recover without a clean build. Matching file digests check consistency. They do not authenticate the producer.

## Where the runtime can disagree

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

Ordinary `--sound` checking can rely on external declarations. `Program.SoundAssumptions` identifies boundaries such as ambient implementations and unresolved runtime behavior. The separate Go API [`EmitChecked` and `ReplaySoundEmit`](tsc/internal/compiler/soundemit.go) checks a restricted set of ES2022 modules. It rejects unsupported transformations and outstanding assumptions. Replay can catch a changed operation in the output. An incorrect source judgment can still survive replay, as the early callback example did.

External Rocq models checked 37 statements about selected rules, their composition and concrete emission examples. Those models live outside the repository. The repository cannot independently replay them, and no theorem connects every Go checker path to the model or the full JavaScript runtime.

Full soundness remains open. The next proof needs a precise account of accepted programs, allowed failures and trusted runtime behavior. In particular, establish how aliasing, callback receivers, suspension and resource lifetimes interact across modules. Keep compatibility and performance results separate from that proof. Passing examples cannot establish it, and a single accepted counterexample invalidates the corresponding guarantee.
