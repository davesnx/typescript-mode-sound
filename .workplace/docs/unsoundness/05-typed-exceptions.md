# Typed Exceptions

Scope: TypeScript's `throw`/`catch`, `throws` clauses, and error-set typing.
Part of the unsoundness council. Companion to [[ts-features-soundness]]
(F88, catch is `unknown`) and [[research-hm-sound]] (§5, why refinement
types are out of scope for this compiler).

## Summary

- TypeScript exceptions are untyped by design. Any code can `throw` any
  value. The `catch` variable is `unknown` under `strict`, which is sound,
  but nothing before the `catch` is checked at all.
- Microsoft declined a `throws` clause twice: issue #13219 (279 comments,
  closed "Not Planned") and issue #23060 (closed as a duplicate). The
  stated reasoning follows Anders Hejlsberg's own 2003 critique of Java
  checked exceptions, which he designed C# to avoid and which he later
  led TypeScript's design away from too.
- Every other typed language has already answered this question. Java
  checked it and is the field's cautionary tale. C#, Kotlin, and OCaml
  made exceptions fully unchecked. Rust, Go, Gleam, Roc, and Elm return
  `Result`-shaped values instead. Zig infers an error set per function.
  Swift added narrow, optional `throws(E)` in 2024, with an explicit
  warning against overusing it.
- Two designs add types to `throw`/`catch` without breaking JavaScript:
  (A) Zig-style inferred `throws T` with typed `catch (e: T)`; (B) push
  recoverable errors out of exceptions into `Result<T, E>` and reserve
  `throw` for panics.
- Recommendation: (A) as the sound-mode feature, inferred by default,
  annotated only at declared boundaries. Offer `Result<T, E>` as a
  library type, same as today, not a second language mechanism.
- The hard part is not `throw`/`catch`. It is `Array.prototype.map` and
  every other higher-order function in `lib.d.ts`. Without
  throws-polymorphism, sound mode reproduces the exact "checked
  exceptions plus lambdas" failure that got Java's version rejected.
- Verified with a built compiler: `catch (e)` is `unknown` under
  `strict` (sound); `catch (e: Error)` is a compile error today (TS1196);
  `Promise.reject(x).catch(e => ...)` types `e` as `any` (unsound);
  `JSON.parse`, `decodeURIComponent`, and `BigInt` carry no throws
  information at all in the bundled libraries.

## 1. Current state and TypeScript's recorded decisions

### 1.1 What the compiler does today (verified)

Built `tsc` from this repo's Go port and ran each file with
`--noEmit --strict`.

| Probe | Code under test | Compiler output | What it shows |
|---|---|---|---|
| p1-catch-type.ts | `catch (e) { e.message }` | `TS18046: 'e' is of type 'unknown'` | `catch` defaults to `unknown` under `strict`. Sound. |
| p2-catch-narrow.ts | narrow `e instanceof Error` inside an `if`, then use `e.message` after the `if` | `TS18046` on the line **after** the `if` | Narrowing is scoped to the branch. Once outside it, `e` reverts to `unknown`. Correct, scoped flow typing. |
| p3-catch-annotate.ts | `catch (e: Error) { ... }` | `TS1196: Catch clause variable type annotation must be 'any' or 'unknown' if specified` | TypeScript already refuses a user-written `catch` type today. This is the compiler choosing soundness over convenience, unusually. |
| p4-promise-reject.ts | `Promise.reject("a string").catch(e => e.toUpperCase())` | 0 errors | `.catch`'s parameter is `any` (see 1.3). No check that the rejection is a string, an `Error`, or anything else. Unsound. |
| p5-async-throw.ts | `async function` throws `TypeError`, caller `await`s in `try`/`catch` | 0 errors, `e` is `unknown` | `await` gives no special treatment; same blanket `unknown` as a synchronous throw. |
| p6-jsonparse.ts | `JSON.parse("{not valid json")` | 0 errors, result is `any` | Malformed input throws `SyntaxError` at runtime. Nothing here says so. |
| p7-parseint-bigint.ts | `Number.parseInt("abc")` (never throws, returns `NaN`) vs. `BigInt("abc")` (throws `SyntaxError`) | 0 errors on both | The two calls look identical to the type checker. One can crash the program, one cannot. |
| p8-finally-rethrow.ts | `throw` inside `try` with a `finally`; `catch (e) { throw e }` | 0 errors | Rethrow of an `unknown` value is accepted, because `throw` accepts any expression type. |
| p9-generator.ts | `it.throw(new Error("injected"))` on a generator | 0 errors | The value injected into a generator's `catch` is unchecked `any`. |
| p10-classes-instanceof.ts | `class MyError extends Error`, with `Object.setPrototypeOf`, narrowed by `instanceof` | 0 errors, `e.code` accessible after narrowing | `instanceof` narrowing on custom `Error` subclasses works correctly today, given the standard workaround (see 1.4). |
| p11-throw-any.ts | `throw "string"`, `throw 42`, `throw undefined`, `throw {custom:1}` | 0 errors on all four | `throw` accepts any expression type, unconditionally. This is a JavaScript runtime fact, not a checker gap the type system chooses to leave open. |
| p13-map-callback.ts | `arr.map(x => { if (x<0) throw new RangeError(...); return x*2 })` | 0 errors, result typed `number[]` | The possibility of throwing is invisible in `map`'s result type. |
| p14-decodeuri.ts | `decodeURIComponent("%")` (malformed escape throws `URIError` at runtime) | 0 errors | No throws information in `lib.es5.d.ts` for this call. |

`useUnknownInCatchVariables: false` reproduces the pre-4.4 behavior:
`catch (e) { e.message }` compiles with 0 errors, because `e` reverts to
`any`. Confirmed by rerunning p1 with that flag off.

### 1.2 Where the unsoundness lives

Mapping the task's four named cases onto what the probes show:

| Case | Where it lives | Status |
|---|---|---|
| A catch handler assumes an error type | Every `catch (e) { (e as MyError).code }` cast in real code | Not caught by the checker; `as` is a trust boundary the checker cannot see through (same class of gap as F1/F75 in [[ts-features-soundness]]). |
| `Promise.reject(x)` of a non-`Error` value | p4 | Confirmed: `.then`/`.catch`'s rejection parameter is `reason: any` in `lib.es5.d.ts`, hard-coded (line ~1542, 1555, 1562). No type carries what a promise actually rejects with. |
| `JSON.parse` throwing `SyntaxError` uncaught | p6 | Confirmed: `JSON.parse` has a `@throws {SyntaxError}` **JSDoc comment**, but JSDoc `@throws` is prose, never checked by the compiler. |
| `Number.parseInt` never throws vs. `BigInt()` throws | p7 | Confirmed: identical signatures from the checker's point of view. |

### 1.3 The library evidence

Direct reads of `tsc/internal/bundled/libs/`:

- Only **10** `@throws` JSDoc tags exist across all **109** bundled
  `.d.ts` files: `Symbol.toPrimitive` (`TypeError`), base64
  encode/decode in `lib.esnext.typedarrays.d.ts` (`SyntaxError`, x2),
  `Intl` formatters (`TypeError` x2, `RangeError` x2), and
  `JSON.parse`/`stringify` (`SyntaxError`, `TypeError` x2). None of
  these are compiler-checked; they are comments.
- `lib.es5.d.ts` and `lib.dom.d.ts` alone contain roughly **4,262**
  function/method signatures (566 + 3,696). The `@throws` count above is
  effectively zero against that base.
- `Promise`'s rejection channel is `any` by construction:
  `catch<TResult = never>(onrejected?: ((reason: any) => ...))`
  and the executor's `reject: (reason?: any) => void`, both in
  `lib.es5.d.ts`.
- `DOMException extends Error` (`lib.dom.d.ts:11315`) — the one DOM
  error type is already a nominal `Error` subclass, so `instanceof`
  narrowing already works for it once it is thrown; the gap is that no
  DOM method's signature says it throws one.
- Searching the whole Go checker for a `throws` token returns nothing.
  There is no partial or experimental support to build on; this is a
  clean-slate feature.

### 1.4 Error subclassing and `instanceof` pitfalls

Extending `Error` in a class body and narrowing with `instanceof` works
correctly today (p10) — provided the class body calls
`Object.setPrototypeOf(this, MyError.prototype)`, or the compile target
is ES2015 or later. Targeting ES5 or ES3 silently breaks the prototype
chain, so `e instanceof MyError` returns `false` even for a value the
code itself just threw. This is a compiled-output correctness bug, not a
type-checker soundness gap, and it is well documented by the TypeScript
team itself (issues
[#12058](https://github.com/microsoft/TypeScript/issues/12058),
[#14868](https://github.com/microsoft/TypeScript/issues/14868),
[#42389](https://github.com/microsoft/TypeScript/issues/42389),
[#49587](https://github.com/microsoft/TypeScript/issues/49587),
[#49399](https://github.com/microsoft/TypeScript/issues/49399)). A
second, separate pitfall — `instanceof` across realms (an `Error` thrown
in one iframe or worker, caught in another) — is a JavaScript runtime
fact no compiler can fix; see open question 8.

### 1.5 The recorded decisions

- **[Issue #13219](https://github.com/microsoft/TypeScript/issues/13219),
  "Suggestion: throws clause and typed catch clause"** (Nitzan Tomer).
  Proposed syntax: `function fn() throws string`,
  `function fn(...) throws string | number`,
  `function fn(): Promise<string> throws MyError`, and
  `catch (e: string | Error)`. 279 comments. Closed and locked with the
  label **"Declined"**. Community summaries of the thread (the issue's
  own comment history is not fully renderable outside the GitHub UI)
  converge on the same reasoning as Hejlsberg's 2003 argument (§2.1):
  checked-exception lists on real code balloon, manually maintaining
  `throws` clauses is drudgery that gets skipped or falsified, and every
  later JVM language (Kotlin, Scala, Groovy, Clojure) rejected the same
  feature after watching Java use it. Ryan Cavanaugh, who closed and
  locked the thread, opened a successor,
  **[#56365](https://github.com/microsoft/TypeScript/issues/56365),
  "Talk about Exceptions Here"** (opened 2023-11-10, labeled
  "Discussion"), specifically so continuing discussion would not bury
  the original thread's conclusion.
- **[Issue #20024](https://github.com/microsoft/TypeScript/issues/20024),
  "Allow type annotation on catch clause variable"**. Still open,
  labeled "Awaiting More Feedback". The objection matches what p3
  reproduces directly: any value can be thrown in JavaScript, so
  `catch (e: Error)` would be an unchecked assertion, not a checked
  fact. TypeScript already enforces this at the syntax level (TS1196),
  which makes `catch` the one place in the language where TypeScript is
  currently *stricter* than convenience would allow, not looser.
- **[Issue #23060](https://github.com/microsoft/TypeScript/issues/23060),
  "Suggestion: Checked & Unchecked Exceptions"** (Benny Neugebauer).
  Proposed driving warnings from `@throws` JSDoc tags, aimed at
  Node.js's unhandled-promise-rejection crash. Closed as a duplicate of
  #13219.
- **[Issue #57943](https://github.com/microsoft/TypeScript/issues/57943),
  "A Pragmatic, Not-Really-Typed Errors Proposal"** (Ethan Resnick).
  Open, "In Discussion". Proposes an `ErrType` per function, inferred by
  control flow, always including a top `UnknownError` member so the
  scheme stays sound and gradual rather than becoming Java's closed
  list. This is close to the design recommended in §4 below; it is
  evidence that a Zig-shaped, inference-first design is where informed
  community proposals have already converged, independent of this
  report.
- **TypeScript 4.4, `useUnknownInCatchVariables`** (shipped, on by
  default under `strict`). Changed the catch variable's default type
  from `any` to `unknown`. This is the one piece of typed-exception
  design TypeScript actually shipped, and it is the direct precedent
  for treating "additive, opt-out, strict-only" as a viable migration
  shape (§5) rather than a hypothetical one.

## 2. How other systems do it

| Design | Languages | Verdict |
|---|---|---|
| (i) Unchecked exceptions, `Result` by convention | C#, Kotlin, OCaml, Go (no exceptions at all), ReScript, Haskell `IO` | Dominant. Everything that once had checked exceptions and could drop them, did. |
| (ii) Checked exceptions, declared | Java; the "recoverable" half of Midori | Java is the field's cautionary tale. Midori kept the idea but paired it with a hard bugs/errors split (§2.7). |
| (iii) Inferred throws/error sets | Zig; Roc (structurally, via open tag unions) | No manual list to fall out of date. The direction this report recommends. |
| (iv) Effect types, polymorphic | Koka, Effekt, Unison ("abilities"), Scala 3 `CanThrow` (capability-restricted), OCaml 5 (runtime mechanism, no static effect typing yet) | Most general, correctly solves throws-polymorphism for free, but the heaviest machinery of the five. |
| (v) Typed async rejection | Swift `throws(E)` on `async` functions; Rust `Result`-returning futures | TypeScript's `Promise<T>` has no analogue today; see rule 9. |

### 2.1 Java and Anders Hejlsberg's verdict

Java's rule: a method that can throw a checked exception (any
`Throwable` that is not a `RuntimeException` or `Error`) must either
catch it or declare it in a `throws` clause; the compiler enforces this
at every call site. `RuntimeException` and `Error` are unchecked and
need no declaration.

Anders Hejlsberg — who designed C# and later led TypeScript — gave the
canonical critique in a 2003 interview,
["The Trouble with Checked Exceptions"](https://www.artima.com/articles/the-trouble-with-checked-exceptions):

- **Versioning.** "It is a breaking change for me to add [a new
  exception] to the throws clause of that method, because existing
  caller[s] of that method will almost certainly not handle that
  exception."
- **Scale.** "Each subsystem throws four to ten exceptions... You end up
  having to declare 40 exceptions that you might throw. And once you
  aggregate that with another subsystem you've got 80 exceptions in your
  throws clause. It just balloons out of control."
- **The workarounds people actually write.** "They either say, 'throws
  Exception,' everywhere; or... 'try, da da da da da, catch curly
  curly.'" And: "checked exceptions become such an irritation that
  people completely circumvent the feature," which "actually degraded
  the quality of the system in the large."
- **C#'s answer.** C# "is basically silent on the checked exceptions
  issue": "If you don't have anything right to say... you'd better just
  be completely silent and neutral."

This is not an outside opinion for this report. The same person shaped
both languages TypeScript sits between.

### 2.2 C#

Fully unchecked, by explicit design (§2.1). Exceptions are documented
with `<exception>` XML doc comments, never verified by the compiler.

### 2.3 Kotlin

Dropped checked exceptions entirely. `@Throws` is an annotation for JVM
interop only — it emits a bytecode `throws` attribute so Java callers
see one — and "has no point... for pure Kotlin projects." Every
JVM-hosted language that came after Java (Kotlin, Scala, Groovy,
Clojure) made the same choice.

### 2.4 Swift: `throws`, `try`, `rethrows`, and typed throws (SE-0413)

Untyped `throws` existed first: any thrown value conforms to the open
`Error` protocol, and `catch` receives `any Error`.
[SE-0413](https://github.com/swiftlang/swift-evolution/blob/main/proposals/0413-typed-throws.md),
shipped in Swift 6, adds `throws(E)`:

- `func f() throws(E) -> T`. `throws(Never)` is the same as
  non-throwing; `throws(any Error)` is the same as plain `throws`.
- Inside a `do` block where every call throws the same concrete `E`
  (ignoring `Never`-throwing calls), the implicit `catch` variable is
  inferred as `E`, not `any Error`.
- Subtyping is **covariant**: a function that throws only a subtype of
  `E` can stand in wherever a function throwing `E` is expected; a
  non-throwing function (`Never`) is a subtype of every throwing
  function type. Same direction as return-type covariance.
- `rethrows` is generalized mechanically: the standard library's
  `Sequence.map` becomes
  `func map<U, E: Error>(_ body: (Element) throws(E) -> U) throws(E) -> [U]`
  — the callback's error type flows straight through `map`'s own throws
  type. This is the concrete, shipping answer to "the Java lambda
  problem" (§3, §5).
- The proposal explicitly warns against overuse: "resist the temptation
  to use typed throws because there is only a single kind of error that
  the implementation can throw," because widening a thrown type later
  is source-breaking for any caller that wrote an exhaustive `catch`
  switch on it. Untyped `throws` is deliberately vague so an
  implementation can change its errors without breaking callers. A
  further motivation is that `any Error` is an existential box with
  real heap/size cost, which matters in embedded Swift.

### 2.5 Rust

`Result<T, E>` is the only channel for recoverable failure. The `?`
operator short-circuits an `Err` out of the current function, converting
the error type through the `From` trait so a callee's error type does
not have to match the caller's exactly. `Box<dyn Error>` (or the
`anyhow` crate's `anyhow::Error`) is used at the edge of a program where
enumerating every possible error type by hand is not worth it; the
`thiserror` crate derives small, concrete, enumerable error enums for
libraries that do want callers to match on specific cases. `panic!`
(and `.unwrap()` on `None`/`Err`) is the separate, unchecked channel for
"this is a bug," and is not part of any function's declared type — the
same bugs/errors split Midori made explicit (§2.7).

### 2.6 Zig

`!T` is an error union: either an error or a `T`. An error set is either
written explicitly (`error{NotFound, Timeout}`) or, if the function
signature omits one, **inferred**: the compiler collects every error
that can reach a `return` in that function's body, including errors
that flow up from every function it calls, transitively.
[`anyerror`](https://zig.guide/language-basics/errors/) is the global,
universal error set — a deliberate top type, whose own documentation
says to avoid it. `try expr` desugars to `expr catch |err| return err`
(propagate); `catch |err| switch (err) {...}` or a plain `catch` handles
or provides a default. There is no stack unwinding and no hidden control
flow — every fallible call is marked at the call site, and the compiler
forces some handling of every member of the error set.

### 2.7 Midori: bugs vs. recoverable errors

Joe Duffy's
["The Error Model"](https://joeduffyblog.com/2016/02/07/the-error-model/)
describes Midori's two-pronged split: a **bug** (an assertion failure, an
out-of-bounds index, a null dereference) causes immediate, uncatchable
process **abandonment** — Midori's term for fail-fast — with no
user-code recovery path at all. A **recoverable error** (a file not
found, a network timeout) gets a statically checked, exception-like
mechanism, entirely separate machinery from abandonment. The central
lesson, echoed in later cross-language surveys such as matklad's
["The Second Error Model Convergence"](https://matklad.github.io/2025/12/29/second-error-model-convergence.html),
is that most languages — including Java and JavaScript — put bugs and
recoverable errors through the same mechanism, and that conflation, more
than checked-vs-unchecked, is the actual root problem.

### 2.8 OCaml

Exceptions are an ordinary, open, extensible variant
(`exception Foo of string`) and are fully unchecked; nothing in the type
system tracks which exceptions a function can raise. Idiomatic modern
OCaml (Jane Street's `Or_error.t`, MirageOS's use of `result` and
polymorphic variants) reserves real `exception` for "this should not
happen" bugs and uses `result` — or an open polymorphic-variant union
like `[> `NotFound | `Timeout]`, which composes across functions without
a shared named type — for ordinary, expected failure. This is a direct,
shipped precedent for the bugs/errors split in §2.7.

### 2.9 Haskell

Pure code uses `Either e a` and the `ExceptT e m a` monad transformer for
fully typed, checked errors. `IO` code separately has
`Control.Exception`, built on an open, extensible `Exception` typeclass
hierarchy — effectively unchecked, the same shape as Java's runtime
exceptions — and `IO` actions can also receive **asynchronous**
exceptions thrown from another thread (`throwTo`), which can land
between any two instructions. That possibility is why the practical
guidance (the `safe-exceptions` package) is defensive `bracket`/`finally`
patterns rather than a fully checked `IO` exception type: once
asynchronous exceptions exist, a closed, checked list stops being
achievable.

### 2.10 Scala 3: `CanThrow` capabilities

Experimental, behind `import language.experimental.saferExceptions`.
Effects are modeled as implicit capabilities:
`def f(): Int throws Exception` desugars to
`def f()(using CanThrow[Exception]): Int`. A `throw` of a checked
exception type is legal only where a matching `CanThrow[E]` capability is
in scope. The check is entirely static, zero runtime cost, and is
explicitly designed as a gradual, opt-in path from Scala's otherwise
fully unchecked exceptions — one function at a time, not a whole-program
switch.

### 2.11 Effect handlers: Koka, Effekt, Unison, OCaml 5

Koka types every effect a function can perform as a row —
`<exn, div, st>` for "may throw, may diverge, may touch mutable
state" — with row-polymorphism so a function can be generic over "some
other effects the caller supplies," which is exactly what a
higher-order function like `map` needs (§3, §5): the row variable
carries the callback's effects straight through `map`'s own type, for
free, for every effect, not only throwing. Unison calls the same idea
"abilities" and states the same guarantee: "a function can't secretly
throw an exception... without an ability requirement appearing in the
function signature." Effekt is a research language built around the
same model. OCaml 5 (2022) added effect handlers as a **runtime**
mechanism without yet adding a matching **static effect-typing**
discipline to the type checker — effects are usable, but the type
checker does not yet track which ones a function performs, which is the
open research problem this whole family of designs still has.

### 2.12 No-exception languages: Elm, Gleam, Roc, and ReScript's convention

Elm has no runtime exceptions in code users write at all; absence is
`Maybe`, failure is `Result`, and "No Runtime Exceptions" is a stated
design goal. Gleam is the same: no exceptions, `Result(value, error)` is
the only failure channel, and the compiler's ordinary pattern-match
exhaustiveness check does the enforcement work Java tried to get from
`throws`. Roc has no `try`/`catch`; a function's inferred return type is
a tag union, and calling something new that can fail inside a function
body automatically widens that function's inferred error tags — this is
(iii), inferred error sets, done structurally with open tag unions
instead of Zig's named error sets. ReScript inherits OCaml's unchecked
`exception`, but its standard library convention reserves a `...Exn`
name suffix for the rare function that actually throws, and otherwise
expects `option`/`result` — enforced by naming convention and community
norm, not by the type checker.

## 3. What fits TypeScript/JavaScript

- **The runtime can throw anything.** `throw x` accepts any expression
  type in JavaScript (confirmed, p11); a sound design must type
  `throw x` for `x: T` as "this function's throws type includes `T`,"
  for any `T`, not restrict `throw` to `Error` subtypes the way that
  would contradict real, working JavaScript.
- **Host and third-party code throws types the checker cannot see
  into.** `DOMException`, `TypeError`, `RangeError`, `URIError` from the
  DOM and `lib.es5.d.ts`, and anything from an untyped npm package,
  arrive with no throws information today (§1.3). A `.d.ts` signature
  with no `throws` clause is the overwhelming majority case and needs a
  sound default, not silence.
- **`await` surfaces a rejection through the same `catch` machinery as a
  synchronous throw** (confirmed, p5): a throws-typing scheme must treat
  a rejected `Promise<T, E>`, once awaited inside a `try`, exactly like a
  direct `throw` of `E`.
- **Higher-order functions need throws-polymorphism** — a throws type
  parameter, not a fixed clause — or every callback-taking API in
  `lib.d.ts` (`map`, `filter`, `sort`'s comparator, `addEventListener`,
  `Array.prototype.forEach`, `RegExp.prototype.replace` with a function
  replacer, Node stream transforms) becomes exactly the Java "lambdas
  vs. checked exceptions" complaint (§2.1, §5).
- **Stack unwinding is not optional.** TypeScript is a syntax superset
  of JavaScript; `throw`/`try`/`catch` are runtime features the checker
  can annotate but cannot remove or replace with a `Result` convention
  as the only path, without abandoning every existing library that
  already throws.
- **Performance is not the constraint here.** A static throws-set check,
  like Scala's `CanThrow`, is compile-time only; it changes nothing about
  emitted code or runtime representation.
- **Interop with untyped code needs an explicit default**, not silence:
  an unannotated `.d.ts` call's throws type must be `unknown` (Zig's
  `anyerror` role), never the empty set — assuming "throws nothing" for
  an unannotated function is exactly the kind of silent unsoundness
  `useUnknownInCatchVariables` already rejected once, for the catch side
  of the same problem.

## 4. The opposite trade-off for sound mode

### (A) `throws T` + typed `catch`, inferred, with throws-polymorphism — recommended

Add an optional `throws T` clause to function types; infer it
(Zig-style) wherever it is missing; make `catch (e: T)` legal when the
`try` block's throws type is assignable to `T`; add a throws type
parameter to generic higher-order functions.

- **Fits.** Same shape as the one piece of typed-exception design
  TypeScript already shipped (`useUnknownInCatchVariables`): additive,
  strict-only, opt-out, and it does not change what already-untouched
  code type-checks to.
- **Precedent.** The inference half is Zig's, already shipping. The
  declared-clause half, the covariant subtyping rule, and the
  throws-polymorphism answer for higher-order functions are Swift's,
  already shipping (SE-0413).
- **Cost.** New syntax (`throws`, typed `catch`). A new whole-program-ish
  inference pass, though one that reuses the same call-graph machinery
  return-type inference already needs. A large, one-time authoring cost
  for `lib.d.ts` (§5).

### (B) No exceptions in typed code; `throw` only for `never`-returning panics

Recoverable errors become `Result<T, E>` values; `throw` is reserved for
unrecoverable panics. A `try expr` sugar would be needed for ergonomic
propagation, since TypeScript has no `?` operator today.

- **Fits** the pattern Gleam, Elm, and Roc already prove works, and adds
  no new checker machinery for exceptions themselves — `Result` is an
  ordinary tagged union, already expressible in current TypeScript.
- **Does not fit** the existing ecosystem. Every `.d.ts` in
  DefinitelyTyped and every `try`/`catch` already written would need
  rewriting to keep working under this scheme — the same "most code
  affected" rating [[ts-features-soundness]] gives F9/F11 for its
  structural-to-nominal change, but here applied to every throwing
  function in the language, not just object literals. `try expr` is new
  surface syntax with no existing partial analogue in JavaScript (unlike
  Rust's `?` or Zig's `try`, both native to their languages from day
  one).
- **Verdict.** Reject as the primary mechanism. Keep available exactly
  as it is today: an ordinary library type (`neverthrow`, `ts-results`)
  for code that opts in, unconnected to the type checker's `throw`
  handling.

### (C) Effect rows (Koka/Effekt/Unison-style)

`function f(): number / {Throws<E>}`, generalizing to every effect, not
only throwing.

- **Correct in theory.** Throws-polymorphism, and every other effect,
  falls out for free; four shipping or research languages (§2.11) prove
  the model works.
- **Too heavy for this compiler.** Requires delimited continuations or
  an equivalent mechanism well beyond the HM-plus-nominal-records scope
  [[research-hm-sound]] sets for this project. No mainstream language has
  retrofitted this onto an existing, large, untyped codebase the way
  this project needs to retrofit onto JavaScript; OCaml 5 itself shipped
  the runtime half without the static-typing half, which is telling.
- **Verdict.** Reject for this compiler. Revisit only if (A) proves
  insufficient for some later effect TypeScript wants to track (for
  example, cancellation) — a decision for a future task, not this one.

## 5. Effects: lib.d.ts, migration, and the Java lambda problem

- **The Java lambda problem applied to real APIs.** `map`, `filter`,
  `reduce`, `forEach`, `sort`'s comparator, `Promise.all`/`race`/`any`,
  `Map`/`Set.forEach`, `RegExp.prototype.replace` with a function
  replacer, `addEventListener`, and Node stream `pipe`/`transform`
  callbacks all need the throws-polymorphism from §4(A), not a single
  fixed clause. Without it, sound mode reproduces Hejlsberg's exact
  complaint — convoluted signatures — at every higher-order function in
  the standard library, not just at `map` (confirmed by p13:
  `arr.map(...)` today carries zero throws information for exactly this
  reason).
- **Annotation cost, with real numbers.** Only 10 `@throws` JSDoc
  comments exist across 109 bundled `.d.ts` files today, and none of
  them are checked (§1.3). `lib.es5.d.ts` and `lib.dom.d.ts` alone hold
  roughly 4,262 function/method signatures. Turning §4(A)'s `throws`
  clause into something worth having on ambient declarations means
  authoring real annotations for a large share of those 4,262: DOM APIs
  (`DOMException`, already nominally an `Error` subclass —
  `lib.dom.d.ts:11315`), `JSON.parse`/`stringify` (`SyntaxError`/
  `TypeError`), `decodeURIComponent`/`encodeURIComponent`/`decodeURI`
  (`URIError`, confirmed by p14 to carry no throws signal today),
  `BigInt(string)` (`SyntaxError`, confirmed by p7 to be
  indistinguishable today from the never-throwing `Number.parseInt`),
  `new URL(string)` (`TypeError`), and every DOM method whose MDN entry
  documents a `DOMException` name. Budget this as its own multi-release
  effort, not a one-time patch.
- **Migration.** Because inference (§4 rule set, rule 4 below) is the
  default and an explicit clause is optional, existing code — including
  the entire current DefinitelyTyped ecosystem — keeps compiling under
  sound mode unchanged. Same shape as `useUnknownInCatchVariables`
  shipping as an additive default without breaking untouched code.
  Exported/public API surfaces are where an explicit `throws` clause
  earns its cost, and adoption there should be an eslint-style
  recommendation, not a compiler mandate — mandating it everywhere is
  the Java mistake (§2.1).
- **Code that catches and ignores everything** (`catch {}`, or
  `catch (e) {}` with only a log line) keeps compiling exactly as today.
  Sound mode adds information; it does not forbid swallowing errors,
  matching every non-Java language surveyed in §2.
- **`.d.ts` untyped-throws poisoning is deliberate**, and it is Zig's own
  answer: one call into an unannotated signature taints the whole
  enclosing function's inferred throws type to `unknown` (§6, rule 8),
  the same role Zig's `anyerror` plays. The alternative — silently
  assuming an untyped call throws nothing — is unsound, and it is the
  same mistake `useUnknownInCatchVariables` already corrected once on
  the catch side.

## 6. Interactions with the rest of sound mode

- **`any`/`as` bans.** `catch` narrowing already uses `instanceof`/
  `typeof` control-flow narrowing (confirmed sound, p10), not `any` or
  `as`. This proposal adds no new escape hatch; the `unknown` default
  for unannotated calls (§5) is the same kind of controlled trust
  boundary [[ts-features-soundness]] already uses for F75 (`.d.ts` trust)
  and F88 (`JSON.parse`), not a new category of gap.
- **Inference.** Throws-set inference is one more pass alongside
  return-type inference, over the same call graph, with the same
  fixed-point handling for recursive functions that return-type
  inference already needs. It is not a separate solver.
- **Nominal types.** Error classes are already nominal via `instanceof`
  (confirmed sound in p10, modulo the ES5-target prototype-chain pitfall,
  §1.4) and stay nominal under sound mode's F11/F24 rules. A throws type
  is simply a (possibly union) nominal type, with no new identity rule
  required.
- **Variance.** Throws types are covariant (§4(A), matching Java, Swift,
  and Rust's `?`/`From` conversion direction), joining return types on
  the covariant side of function subtyping, while parameter types remain
  contravariant — consistent with the variance rules
  [[ts-features-soundness]] already catalogues elsewhere (its F82 note on
  getter/setter divergence is the same kind of directional rule).

## Proposed rules for sound mode

1. **Syntax.** A function type may carry `throws T` after its parameter
   list: `function f(x: number): string throws RangeError`. Applies to
   function declarations, arrow functions, methods, and constructors.
2. **Typed `catch`.** `catch (e: T)` is legal (reversing today's TS1196)
   exactly when the enclosing `try` block's throws type — the union of
   the throws types of everything called or thrown inside it — is
   assignable to `T`.
   - *Accept:* `function parseAge(s: string): number throws RangeError { const n = Number(s); if (n < 0) throw new RangeError("negative"); return n; }`
     then `try { parseAge("x"); } catch (e: RangeError) { console.log(e.message); }`.
   - *Reject:* the same `try`, but `catch (e: TypeError) { ... }` — the
     checker rejects it, because `parseAge`'s throws type (`RangeError`)
     is not assignable to `TypeError`. Today's TypeScript accepts this
     silently, because `catch` typing does not exist.
3. **Untyped `catch`.** A bare `catch (e)` types `e` as the `try` block's
   inferred throws type, not a blanket `unknown`. `unknown` stays
   available as an explicit, manual override: `catch (e: unknown)`.
4. **Inference.** A function with no `throws` clause gets one inferred:
   the union of every type reachable at a `throw` in its body, plus the
   throws type of every function it calls, transitively — the same
   call-graph and fixed-point approach return-type inference already
   uses for recursive functions.
5. **Throws-polymorphism.** A generic function type may bind a throws
   type parameter, exactly as Swift's
   `map<U, E: Error>(body: (Element) throws(E) -> U) throws(E) -> [U]`
   does. `lib.d.ts`'s `Array.prototype.map` becomes
   `map<U, E>(fn: (v: T, i: number, arr: T[]) => U /* throws E */): U[] /* throws E */`,
   so `map`'s own throws type is always exactly its callback's, with no
   manual update needed when a different callback is passed.
   - *Accept:* `arr.map(x => { if (x < 0) throw new RangeError("neg"); return x * 2; })`
     — the resulting expression's inferred throws type is `RangeError`,
     with no annotation at the call site.
6. **Variance.** Throws types are covariant: a function that throws only
   a subtype of `T` is a subtype of a function that throws `T`; a
   non-throwing function (throws type `never`) is a subtype of every
   throwing function type. Parameter types remain contravariant.
7. **Exhaustiveness is advisory, not mandatory.** A `try` block whose
   inferred throws type is a closed, concrete union may warn — a lint,
   not a type error — if its `catch` body's `instanceof` chain does not
   cover every member. An uncaught declared error is never a hard
   compile error the way an unhandled Java checked exception is: rule 8
   already guarantees most real throws types include an `unknown`
   member, so "closed and fully exhaustive" is the rare case, not the
   default one, and forcing it everywhere is exactly Java's mistake
   (§2.1).
8. **Untyped-boundary default.** Any call the checker cannot see into —
   an unannotated `.d.ts` signature, a call through `any`, a dynamic
   `obj[key]` access — has throws type `unknown`, never `never`.
   `unknown` is absorbing: one such call inside a function body makes
   that function's own inferred throws type `unknown` too, until the
   function is explicitly re-annotated with a narrower `throws T` clause
   the author is willing to vouch for by hand. That hand-authored
   clause is the only point where a human claim, rather than inference,
   enters the throws type — the same kind of explicit trust boundary
   [[ts-features-soundness]] uses for F75 and F88.
   - *Reject (until re-annotated):* a function that calls one
     unannotated `.d.ts` import has inferred throws type `unknown`, so
     `catch (e: RangeError)` on a call to it is rejected. Today's
     TypeScript would accept this silently if the code instead used a
     type assertion.
9. **`Promise<T, E = unknown>`.** A second, defaulted type parameter, so
   existing `Promise<T>` code keeps compiling unchanged.
   `async function f(): Promise<T, E>` means `f`'s own throws type is
   `E`. `await`ing a `Promise<T, E>` inside a `try` contributes `E` to
   that block's throws type exactly like a direct `throw` (rule 2).
   `p.catch((e: E) => ...)` replaces today's hard-coded
   `reason: any` in `lib.es5.d.ts`'s `.then`/`.catch` (confirmed at
   §1.3).
10. **`instanceof` narrowing is unchanged.** It remains the mechanism for
    narrowing a wide (union or `unknown`) throws type inside a `catch`,
    exactly as it works today (confirmed sound, p10); nominal `Error`
    subclassing (F11/F24 in [[ts-features-soundness]]) is unaffected.

## Cost table

| Feature | Sound today? | Sound-mode rule | Required machinery | Ecosystem impact |
|---|---|---|---|---|
| Bare `catch (e)` | Yes (`unknown`, TS 4.4+) | Rule 3: narrow to the inferred throws type instead of blanket `unknown` | Throws-set inference (rule 4) | Low. Strictly more precise than today; nothing that compiles today stops compiling. |
| User-typed `catch (e: T)` | No — rejected (TS1196) | Rule 2: legal when the try block's throws type is assignable to `T` | Throws-set inference and checking | Medium. New capability; existing code using `as MyError` casts inside `catch` can migrate to it but is not forced to. |
| `throws T` clause on declarations | Does not exist | Rule 1 | Parser/syntax addition | Low to start (optional), High if adopted across `lib.d.ts` (see below). |
| Throws-set inference for unannotated functions | Does not exist | Rule 4 | Call-graph analysis, fixed-point for recursion (reuses return-type inference machinery) | Low. Runs automatically; no author action required. |
| Throws-polymorphism on higher-order functions | Does not exist | Rule 5 | Generic type parameter bound to a throws position | High, concentrated in `lib.d.ts`: every generic callback-taking API needs it once, or it defaults to `unknown` forever (still sound, just uninformative). |
| `Promise<T, E>` | Does not exist (`reason: any` today) | Rule 9 | Second, defaulted type parameter on a load-bearing global type | High. Touches the most-used generic type in the language; interacts with declaration merging (open question 10). |
| `lib.d.ts`/DOM throws annotations | ~10 JSDoc comments, uninformative, unchecked | Rules 1, 8 | Manual authoring per API | High. Roughly 4,262 signatures in `lib.es5.d.ts` + `lib.dom.d.ts` alone are candidates; this is the single largest cost in the proposal. |
| Exhaustive `catch` checking | Does not exist | Rule 7, lint-level only | Reuses discriminated-union exhaustiveness machinery | Low. Advisory, not a hard error; opt-in the way `noFallthroughCasesInSwitch` is. |

## Open questions for the designer

1. Should `throws` be mandatory on exported/public declarations, or
   always optional, documentation until an eslint rule enforces it?
2. If `tsc` emits inferred throws clauses into generated `.d.ts` files,
   does every internal refactor that changes what a function's body
   calls become an automatic, unreviewed public API break — the exact
   versioning complaint Hejlsberg made about hand-written `throws`
   clauses (§2.1), just automated instead of manual?
3. Rule 3 changes what a bare `catch (e)` infers to. Is there a real
   silent-behavior-change risk for code that currently relies on
   `unknown` forcing an explicit narrowing step before any property
   access?
4. What is the actual migration plan for the roughly 4,262 `lib.d.ts`
   signatures: one large authoring pass, a per-API community RFC
   process, or leaving most of them at `unknown` indefinitely?
5. Should throws-polymorphism (rule 5) be retrofitted onto every generic
   higher-order function in `lib.d.ts` and the DOM (`forEach`,
   `addEventListener`, `MutationObserver` callbacks, `Promise`
   combinators), or only `Array`/`Promise`, leaving the rest at
   `unknown`?
6. Is rule 7's lint-only stance on exhaustiveness final, or should a
   narrow, explicitly opted-in subset of "closed" throws types become a
   hard error, closer to Java?
7. `finally` blocks can themselves throw, replacing whatever the `try`
   or `catch` was already propagating — an existing, confusing runtime
   rule. Does the `finally` block's own inferred throws type get unioned
   into the enclosing function's throws type on top of the `try`/`catch`
   contribution, or does it need its own rule?
8. Cross-realm `instanceof` failure (an `Error` thrown in one iframe or
   worker, caught in another) is a runtime gap this proposal cannot fix
   with types. Is documenting it enough, or does sound mode want a
   runtime-checked discriminant (for example, a required `name` field)
   as a companion to nominal `instanceof` for error classes specifically?
9. Effect rows (§2.11, §4(C)) generalize this feature to every effect,
   not only throwing. Is throws-polymorphism a deliberate, permanent
   scope limit for this compiler, or a stepping stone — and if the
   latter, should rule 1's syntax be chosen so it does not foreclose a
   later effect system?
10. Adding a second, defaulted type parameter to `Promise` (rule 9)
    touches the most heavily used generic type in the language. Does
    this collide with user code that already augments or re-declares
    `Promise` through declaration merging (F12 in
    [[ts-features-soundness]]), and is a default-parameter addition to
    a global type actually as source-compatible as rule 9 assumes?

## References

- [microsoft/TypeScript #13219, "Suggestion: throws clause and typed catch clause"](https://github.com/microsoft/TypeScript/issues/13219)
- [microsoft/TypeScript #56365, "Talk about Exceptions Here"](https://github.com/microsoft/TypeScript/issues/56365)
- [microsoft/TypeScript #20024, "Allow type annotation on catch clause variable"](https://github.com/microsoft/TypeScript/issues/20024)
- [microsoft/TypeScript #23060, "Suggestion: Checked & Unchecked Exceptions"](https://github.com/microsoft/TypeScript/issues/23060)
- [microsoft/TypeScript #57943, "A Pragmatic, Not-Really-Typed Errors Proposal"](https://github.com/microsoft/TypeScript/issues/57943)
- [microsoft/TypeScript #12058, #14868, #42389, #49587, #49399 — ES5-target `Error` subclassing / `instanceof`](https://github.com/microsoft/TypeScript/issues/12058)
- [TypeScript 4.4 release notes — `useUnknownInCatchVariables`](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-4.html)
- [TSConfig reference — `useUnknownInCatchVariables`](https://www.typescriptlang.org/tsconfig/useUnknownInCatchVariables.html)
- [Hejlsberg, "The Trouble with Checked Exceptions" (Artima, 2003)](https://www.artima.com/articles/the-trouble-with-checked-exceptions)
- [Swift Evolution SE-0413, "Typed throws"](https://github.com/swiftlang/swift-evolution/blob/main/proposals/0413-typed-throws.md)
- [Swift Forums, SE-0413 acceptance](https://forums.swift.org/t/accepted-se-0413-typed-throws/69099)
- [Zig language reference / guide — errors](https://zig.guide/language-basics/errors/)
- [Kotlin docs — exceptions and `@Throws`](https://kotlinlang.org/docs/exceptions.html)
- [Scala 3 docs — `CanThrow` capabilities](https://docs.scala-lang.org/scala3/reference/experimental/canthrow.html)
- [Leijen, "Koka: Programming with Row-Polymorphic Effect Types" (arXiv 1406.2061)](https://arxiv.org/abs/1406.2061)
- [Unison docs — error handling with abilities](https://www.unison-lang.org/docs/fundamentals/abilities/error-handling/)
- [Duffy, "The Error Model" (Midori, 2016)](https://joeduffyblog.com/2016/02/07/the-error-model/)
- [matklad, "The Second Error Model Convergence" (2025)](https://matklad.github.io/2025/12/29/second-error-model-convergence.html)
- [typesanitizer, "An epic treatise on error models for systems programming languages"](https://typesanitizer.com/blog/errors.html)
- [OCaml docs — error handling](https://ocaml.org/docs/error-handling)
- [Jane Street blog — "How to fail: introducing Or_error.t"](https://blog.janestreet.com/how-to-fail-introducing-or-error-dot-t/)
- [Hackage — `Control.Exception`](https://hackage.haskell.org/package/base/docs/Control-Exception.html)
- [Elm guide — error handling](https://guide.elm-lang.org/error_handling/)
- [ReScript manual — exceptions](https://v11.rescript-lang.org/docs/manual/v11.0.0/exception)
- [Gleam language tour — results](https://tour.gleam.run/data-types/results/)
- [Roc tutorial](https://www.roc-lang.org/tutorial)
- [neverthrow (TypeScript `Result` library)](https://github.com/supermacro/neverthrow)
- This repo, `.workplace/docs/ts-features-soundness.md` (F88, catch
  `unknown`; F11/F24, nominal records; F82, variance)
- This repo, `.workplace/docs/research-hm-sound.md` (§5, why F*/refinement
  types are out of scope)
