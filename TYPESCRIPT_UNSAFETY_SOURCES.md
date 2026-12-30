# TypeScript unsafety: GitHub and Reddit sources

Collected: 2026-09-18
Purpose: collect the reports and discussions before choosing changes to the compiler.

This is a broad first pass, not an exhaustive index of the internet. It includes
the earlier sound-mode topics, typed exceptions, and additional cases found in
GitHub and Reddit searches. Related reports are grouped rather than counted as
independent bugs.

The collection contains **69 main GitHub entries, 3 linked implementation PRs,
and 11 Reddit discussions**, across 12 topics.

## How to read this collection

- **Hole:** the source describes a value or operation that contradicts its static
  type. This is the source's evidence, not a new reproduction here.
- **Escape:** unchecked assertions, `any`, or trusted declarations bypass checking.
- **Request:** a proposed safety or expressiveness feature. Its absence is not
  necessarily a type-soundness hole.
- **Report:** a reported defect that still needs investigation or reproduction.
- **Fixed:** an implementation PR was merged. That does not identify a released
  version unless one is stated.
- **Conservative:** the checker rejects or widens something safe. Useful context,
  but not evidence that it accepts unsafe code.

GitHub titles, states, labels, and relevant closing comments were checked against
the public API. Statuses below are a snapshot of the collection date. **Closed
does not mean fixed.** An issue can be closed as a duplicate, a design limitation,
or working as intended.

No compiler examples were run for this collection. Reported versions are retained
where useful. Unless a row says otherwise, the source does not establish behavior
under every current strictness flag.

Reddit entries use search excerpts. Direct requests returned page shells rather
than readable discussions. They are leads and community reports, not verified
compiler results or complete accounts of the comment threads.

## 1. Typed exceptions, catch variables, and Promise rejections

Three different questions recur: can a signature describe thrown values; must a
caller handle them; and does caught data enter as `any` or `unknown`?

Missing typed exceptions do not by themselves violate a value's static type.
Since TypeScript 4.4, `strict` enables `useUnknownInCatchVariables` unless it is
explicitly disabled. That makes an unannotated `catch` value `unknown`. It does
not describe which errors a function may throw or type Promise rejection values.

| Source | What to collect | Status and limits |
|---|---|---|
| [#13219 — Suggestion: `throws` clause and typed catch clause](https://github.com/microsoft/TypeScript/issues/13219) | **Request.** Function signatures that describe thrown values, with corresponding catch types. | Closed, Declined / not planned. The [maintainer's decision](https://github.com/microsoft/TypeScript/issues/13219#issuecomment-1515037604) distinguishes typed exceptions from mandatory checked exceptions and discusses declarations, callbacks, and propagation. |
| [#23060 — Suggestion: Checked & Unchecked Exceptions](https://github.com/microsoft/TypeScript/issues/23060) | **Request.** Exception-handling enforcement, including Promise rejection and proposed `@throws` declarations. | Closed as a duplicate of #13219, not implemented. Its Node.js rejection-warning examples are historical. |
| [#56365 — Talk about Exceptions Here](https://github.com/microsoft/TypeScript/issues/56365) | **Request/discussion.** Maintainer-created continuation of the exception discussion after #13219 was locked. | Open, Discussion. A discussion venue, not a new compiler guarantee. |
| [#57943 — A Pragmatic, Not-Really-Typed Errors Proposal](https://github.com/microsoft/TypeScript/issues/57943) | **Request.** Infer useful error information while retaining an unknown-error possibility and leaving function assignability unchanged. | Open, In Discussion. Different scope from exhaustive checked exceptions. |
| [#20024 — Allow type annotation on catch clause variable](https://github.com/microsoft/TypeScript/issues/20024) | **Request/escape.** Compares rejected `catch (err: Error)` with accepted Promise callback annotations. | Open, Awaiting More Feedback. Original report uses 2.6.1. Modern catch variables can be annotated `any` or `unknown`; a narrower annotation alone would not prove the thrown type. |
| [#41016 — Flag to type 'catch' variables as 'unknown'.](https://github.com/microsoft/TypeScript/issues/41016) | **Fixed improvement.** Require narrowing before using properties on a caught value. | Closed, Committed / Fix Available; TypeScript 4.4. [Implementation PR #41013](https://github.com/microsoft/TypeScript/pull/41013) adds the strict-family flag. Explicit `any` and Promise callbacks are separate cases. |
| [#39680 — Promise rejection type.](https://github.com/microsoft/TypeScript/issues/39680) | **Request.** A second Promise type parameter describing rejection values and propagating into `.catch`. | Open, Awaiting More Feedback. `Promise<T>` describes fulfillment; strict catch checking does not add a rejection parameter. |
| [#17440 — Suggestion: stricter type for promise rejection value/reason](https://github.com/microsoft/TypeScript/issues/17440) | **Escape/request.** `promise.catch(error => error.foo.bar)` receives unchecked property access through library `any`. | Closed, Declined. Filed against 2.4.1; the proposed `{}` is not the same as modern `unknown`. |
| [#6283 — Promise catch error parameter should not be of type any.](https://github.com/microsoft/TypeScript/issues/6283) | **Escape/request.** Early request for `Promise<R, E>` instead of annotating rejection callbacks individually. | Closed, Working as Intended. Linked directly by Reddit R1. |

Related Reddit discussions: R1 and R2.

## 2. Assertions, JSON, and library-provided `any`

`noImplicitAny` does not reject an `any` deliberately written into a library
declaration. A generic response type also does not validate a server response.

| Source | What to collect | Status and limits |
|---|---|---|
| [#26188 — Replace any by unknown in definition files](https://github.com/microsoft/TypeScript/issues/26188) | **Escape/request.** Safer declarations for APIs such as `JSON.parse` and `Array.isArray`. | Open, Awaiting More Feedback. Concerns declaration-provided `any`, including in strict projects. |
| [#60899 — Compiler option to switch lib .d.ts `any`s to `unknown`](https://github.com/microsoft/TypeScript/issues/60899) | **Escape/request.** An opt-in library profile for APIs including JSON parsing, response bodies, and Storage. | Open, Needs Proposal. Distinct from changing the default definitions in #26188. |
| [#52777 — [libdom] Allow Response / Request to be generics](https://github.com/microsoft/TypeScript/issues/52777) | **Request/escape.** `request.json()` returns `any`; authors want a declared body type. | Open, Awaiting More Feedback. A caller-selected generic or `as RequestBody` is still an unchecked claim unless data is validated. |
| [#28586 — Type assertions using Exact, Subset, Superset](https://github.com/microsoft/TypeScript/issues/28586) | **Escape/request.** Object assertions can hide missing required fields; asks for more precise assertion checks. | Open, In Discussion. Ordinary overlapping assertions remain permitted under strict checking. |

Related Reddit discussions: R5, R6, and R8.

## 3. Type predicates and built-in narrowing

| Source | What to collect | Status and limits |
|---|---|---|
| [#57436 — Type assertions & type predicates can have incorrect narrowing logic](https://github.com/microsoft/TypeScript/issues/57436) | **Escape.** An explicit `is` predicate or `asserts` function can claim a type without sufficient checks. | Closed, Working as Intended / not planned. Explicit predicate bodies are trusted. |
| [#57676 — Opt-in type checking of type safe type predicates](https://github.com/microsoft/TypeScript/issues/57676) | **Request.** Verify a predicate's true and false branches, including after a union gains a member. | Closed by the author in favor of inference work. This is not evidence that explicit predicates became checked. |
| [#26981 — Covariant assignability of type guard functions is unsound](https://github.com/microsoft/TypeScript/issues/26981) | **Hole.** An honest narrow predicate is assigned to a broader predicate type; its false result then excludes too much. | Open, Help Wanted / Committed, milestone Backlog. The labels do not establish a shipped fix. Original example targets historical master. |
| [#15048 — Suggestion: one-sided or fine-grained type guards](https://github.com/microsoft/TypeScript/issues/15048) | **Request.** Express tests that prove a type only when true, such as testing whether an unknown value is an integer. | Open, Awaiting More Feedback. A false integer check does not prove a value is not a number. |
| [PR #57465 — Infer type predicates from function bodies using control flow analysis](https://github.com/microsoft/TypeScript/pull/57465) | **Fixed improvement.** Infer predicates for eligible boolean-returning functions and filter callbacks. | Merged 2024-03-15; TypeScript 5.5. Explicit return annotations are excluded from inference, so this does not verify handwritten predicates. |
| [#17253 — Properties of instances of anonymous classes have type `<any>` after an instanceof guard.](https://github.com/microsoft/TypeScript/issues/17253) | **Hole.** Generic `instanceof` narrowing can introduce `any` into instance properties. | Open, Possible Improvement. Original report is 2.4.1; later comments give an `unknown` input, avoiding the original explicit-`any` premise. |

## 4. Mutable references, readonly, and variance

| Source | What to collect | Status and limits |
|---|---|---|
| [#51336 — Intersections and mutation together are unsound](https://github.com/microsoft/TypeScript/issues/51336) | **Hole.** A wider writable reference can change a property to a value incompatible with its narrower reference. | Closed; no fix established by closure. Discussion identifies mutable covariance as the cause, not intersection types alone. |
| [#13347 — Interface with readonly property is assignable to interface with mutable property](https://github.com/microsoft/TypeScript/issues/13347) | **Request: readonly enforcement.** Assignment recovers write permission from a readonly object type. The supplied example writes another string, not a value outside the property's type. | Open. This concerns reference permissions, not runtime freezing or the absence of other writable aliases. |
| [PR #58296 — New `--enforceReadonly` compiler option to enforce read-only semantics in type relations](https://github.com/microsoft/TypeScript/pull/58296) | **Request/prototype.** Enforce readonly across assignments, inheritance, and mapped types. | **Closed without merging**, verified through the PR API. Do not describe the option as shipped on the strength of this PR. |
| [#57783 — Option `strictMethodType`: `strictFunctionType` for method syntax.](https://github.com/microsoft/TypeScript/issues/57783) | **Request backed by a hole.** Remove method-parameter bivariance under a stricter option. | Closed; no implementation established. Discussion covers DOM compatibility and readonly collections that return mutable copies. |
| [#33911 — Assigning to common property (with different types) of a union type is incorrectly allowed](https://github.com/microsoft/TypeScript/issues/33911) | **Hole.** A field write can break the relationship between a union's discriminant and payload. | Closed, Design Limitation. A compiler error on a directly narrowed variable does not establish safety through wider aliases. |
| [#43462 — "Holey" behavior on differently-typed getter/setter properties](https://github.com/microsoft/TypeScript/issues/43462) | **Hole.** Compatibility checks a read type while allowing an implementation whose setter accepts less than the interface promises. | Open, In Discussion. Separate accessor types date from 4.3; `strictNullChecks` matters to the null/undefined example. |
| [#40316 — Tuple should be readonly by default](https://github.com/microsoft/TypeScript/issues/40316) | **Request backed by holes.** `sort` can change positional types and `splice` can change length while the tuple retains its type. | Open, Awaiting More Feedback. Original report uses 4.1-dev; applies to mutable tuples, not explicitly readonly ones. |
| [#62482 — Polymorphic this in parameter type allows transmuting one type to another type](https://github.com/microsoft/TypeScript/issues/62482) | **Related hole.** A child viewed as its parent accepts an incompatible sibling through `this`, corrupting a later property read. | Closed, not planned. Reporter uses 5.9.2 and `strictFunctionTypes`. Maintainer attributes it to aliased writes; group with property variance rather than inventing a separate cause. |

Related Reddit discussions: R3, R7, and R8.

## 5. Control flow, changing getters, and structural tests

| Source | What to collect | Status and limits |
|---|---|---|
| [#9998 — Trade-offs in Control Flow Analysis](https://github.com/microsoft/TypeScript/issues/9998) | **Hole/design discussion.** Calls may change narrowed object fields or closed-over variables; optimistic and pessimistic checking have different costs. | Open, Discussion. Primary maintainer account of mutation across calls and the limits of readonly-based assumptions. |
| [#56899 — Flow is improperly narrowing getter values](https://github.com/microsoft/TypeScript/issues/56899) | **Hole/trade-off.** A getter's value is narrowed as if repeated reads returned the same result. | Closed, Working as Intended. Playground uses 5.3.2; an actual failure requires the getter to return different values. |
| [#33481 — instanceof should not narrow in false branch; or structural assignment to class types should not be allowed](https://github.com/microsoft/TypeScript/issues/33481) | **Hole.** A plain object matches a class structurally but fails `instanceof`; the false branch then assumes another union member. | Closed, Working as Intended. TS 3.5.1 example includes definite-assignment assertions in the class declarations. |
| [#34975 — Unsound type inference with `in` operator on union](https://github.com/microsoft/TypeScript/issues/34975) | **Hole.** Extra properties on one structural union member make an `in` check select another member with additional missing properties. | Closed, Working as Intended. Original report uses 3.8-dev. Distinct from mutation after a guard. |
| [#13320 — Catch dependencies of functions used before assignment](https://github.com/microsoft/TypeScript/issues/13320) | **Runtime-safety request.** Call a closure before the `const` it reads is initialized. | Closed, Too Complex. The example throws `ReferenceError`; this is not evidence that a returned value has the wrong type. |

## 6. Missing array elements and dictionary keys

| Source | What to collect | Status and limits |
|---|---|---|
| [PR #39560 — --noUncheckedIndexedAccess](https://github.com/microsoft/TypeScript/pull/39560) | **Fixed improvement.** Add possible `undefined` to unchecked indexed reads. | Merged 2020-09-11; TypeScript 4.1. Its sparse-array discussion explicitly limits the guarantee. |
| [#42622 — `noUncheckedIndexedAccess`: not working as expected in "for...of" loops](https://github.com/microsoft/TypeScript/issues/42622) | **Hole/trade-off.** Iteration over sparse arrays can yield `undefined` while the element type remains `T`. | Closed, Working as Intended. Specifically concerns code with `noUncheckedIndexedAccess` enabled. |
| [#29698 — Relations based on variance markers do not take into account parameters used as key types.](https://github.com/microsoft/TypeScript/issues/29698) | **Hole.** A broad `Record<string, string>` is assignable to a record requiring a particular key, with inconsistent results across equivalent aliases. | Open, Bug / Variance Relationships. Original report uses 3.3. Canonical source for the next report. |
| [#62796 — `noUncheckedIndexedAccess` should forbid unsound `Record<string, string>` → `Record<"k", string>` coercion](https://github.com/microsoft/TypeScript/issues/62796) | **Related request/hole.** An empty dictionary becomes a record with required `k`, defeating a later required-property read. | Open, Awaiting More Feedback. Example uses 5.9.3 with the flag enabled; comments connect it to #29698. Not an independent unchecked-indexing fix. |

## 7. Object shape, spread, and reflection

| Source | What to collect | Status and limits |
|---|---|---|
| [#12936 — Exact Types](https://github.com/microsoft/TypeScript/issues/12936) | **Request.** Distinguish a complete object shape from a structural type that permits extra runtime properties. | Open, Awaiting More Feedback. Missing exact-type syntax is not itself proof that structural typing is unsound. |
| [#10727 — Add spread/rest higher-order types operator](https://github.com/microsoft/TypeScript/issues/10727) | **Request.** Represent generic spread/rest rather than approximating overwrite with intersection. | Open, Revisit. Main proposal linked by several generic spread reports. |
| [#50559 — Type safety lost with generic return type when object spread is used](https://github.com/microsoft/TypeScript/issues/50559) | **Hole.** A function promises `T` but overwrites a numeric property with a string through generic spread. | Closed; no fix established by closure. Discussion traces the intersection approximation back to the spread-type proposal. |
| [#9726 — Way of specifying non-enumerable properties](https://github.com/microsoft/TypeScript/issues/9726) | **Request backed by a hole.** Copying DOM objects can produce an object missing members its inferred type promises. | Open, Awaiting More Feedback. Original `Object.assign` example and later `DOMRect` spread report concern enumeration and inherited members, not only generic overwrite. |
| [#27273 — Object spread drops index signature](https://github.com/microsoft/TypeScript/issues/27273) | **Conservative original; later hole.** The initial report loses indexed access; later comments show incompatible spread values entering a record. | Open, In Discussion. Original 3.0.1 report and later 4.5 comment should not be treated as one identical failure. |
| [#38520 — Object.values and Object.entries are unsound and inconsistent with Object.keys.](https://github.com/microsoft/TypeScript/issues/38520) | **Request backed by a hole.** Hidden runtime properties can have values outside the statically visible value union. | Open, Awaiting More Feedback. `Object.keys(): string[]` is the conservative comparison, not an additional hole. |

## 8. Function parameters and overloads

| Source | What to collect | Status and limits |
|---|---|---|
| [#13043 — Type hole with compatibility between optional parameters/extra parameters](https://github.com/microsoft/TypeScript/issues/13043) | **Hole.** An optional-number function becomes a no-argument function, then a string-argument function. | Closed, Design Limitation. The two individually accepted assignments combine to admit an invalid call. |
| [#58552 — Inconsistency with Rest Parameter in Function Type](https://github.com/microsoft/TypeScript/issues/58552) | **Hole/trade-off.** A function requiring one string satisfies a rest-parameter type that permits zero arguments. | Closed, Working as Intended / not planned. Playground uses 5.4.5. |
| [#62447 — Unsafe assignment allowed from a function union to a function type with rest parameters](https://github.com/microsoft/TypeScript/issues/62447) | **Related hole.** A rest-parameter function can be called with no arguments despite the implementation requiring one. | Closed as a duplicate of #58552. The union is unnecessary to reproduce the underlying case. Playground uses 6.0-dev. |
| [#13225 — Exhaustive checking of overloaded function return types](https://github.com/microsoft/TypeScript/issues/13225) | **Hole/trade-off.** The implementation satisfies the combined return union but violates an individual overload's return promise. | Closed, Working as Intended. A string overload can return a number without the implementation check connecting that input to its output. |
| [#13235 — Checking for unsafe function overloads](https://github.com/microsoft/TypeScript/issues/13235) | **Request backed by a hole.** Overlapping input types promise incompatible results when a literal argument is viewed through a wider type. | Closed, Too Complex. Distinct from checking the body of one implementation. |
| [#50050 — Overloaded function with at least one generic overload can be assigned to any function with at least the same number of parameters](https://github.com/microsoft/TypeScript/issues/50050) | **Hole.** Generic overload comparison permits an incompatible function assignment, followed by a failing null argument. | Open, Needs Investigation. Example uses 4.7.4. Maintainer connects it to erased generic parameters and #26631. |
| [#26631 — Overriding generic method inconsistently errors](https://github.com/microsoft/TypeScript/issues/26631) | **Related hole.** Adding a repeated interface declaration changes whether an incompatible generic method override is accepted. | Open, Bug / Help Wanted. Original 3.1-dev case; canonical related source for #50050's comparison behavior. |

## 9. Generic constraints, conditional types, and recursion

| Source | What to collect | Status and limits |
|---|---|---|
| [#60700 — Invalid return value accepted by generic indexed access type with index signature](https://github.com/microsoft/TypeScript/issues/60700) | **Hole.** A generic `Returns[K]` result is checked too broadly and returns the wrong literal for a specific key. | Closed, Design Limitation; continued as #60703. Keep the generic return example, but group the wider cause. |
| [#60703 — Writes to indexed access of an index signature are not sufficiently constrained](https://github.com/microsoft/TypeScript/issues/60703) | **Hole/request.** Writing through a broad string index can violate a known property's narrower type. | Open, Experimentation Needed. Example pins 5.7.2; generics are not required for this form. |
| [#44572 — Check order dependence with mutually-recursive non-unary generics](https://github.com/microsoft/TypeScript/issues/44572) | **Hole/design limitation.** Earlier comparisons alter inferred variance and permit an incompatible later assignment. | Closed, Design Limitation. Variance annotations are discussed as a workaround, not proof that every recursive comparison is fixed. |
| [#63454 — `1 \| 2 \| 3` can be assigned to `1 \| 2` when using a recursive type](https://github.com/microsoft/TypeScript/issues/63454) | **Hole/design limitation.** Recursive mapped/conditional types accept incompatible nested leaves. | Closed, not planned / Design Limitation. Maintainer discusses termination detection; no fix. Do not repeat an automated comment's unsupported depth-limit explanation. |
| [#63677 — type parameter variance in generic call signature is incorrectly bivariant](https://github.com/microsoft/TypeScript/issues/63677) | **Hole.** Generic call signatures accept unsafe assignment directions involving a type parameter and an intersection. | Open, Bug / Variance Relationships. Playground uses 6.0.3. Distinct from the method-syntax exemption. |
| [#55733 — Certain conditional types allow unsound assignments](https://github.com/microsoft/TypeScript/issues/55733) | **Hole.** An unresolved recursive conditional/indexed-access type accepts a string through its broad constraint. | Open, Bug / Help Wanted. Reporter says all tried versions; no current strict-version reproduction here. |
| [#63666 — [5.9 regression] as const readonly tuple inferred as mutable through a nested generic call under a conditional-type circular constraint](https://github.com/microsoft/TypeScript/issues/63666) | **Report.** Nested inference strips readonly from a tuple, enabling mutation. | Open, Bug / Type Inference. Reported good in 5.8.3 and 5.9-dev through 2025-06-09; broken from 2025-06-10, including a 7.1-dev build. Loss of readonly is not evidence of runtime freezing or a demonstrated crash. |
| [#63708 — It is possible to violate generic constraints when distributing union types](https://github.com/microsoft/TypeScript/issues/63708) | **Fixed upstream.** Distribution narrows one type parameter without maintaining another parameter's constraint on it. | Closed, Possible Improvement. [PR #64237](https://github.com/microsoft/TypeScript/pull/64237) merged **2026-09-16**. Keep as a historical case; no released version was established in this collection. |

## 10. Class initialization and method receivers

| Source | What to collect | Status and limits |
|---|---|---|
| [#27899 — Enforce definite initialization of `static` members](https://github.com/microsoft/TypeScript/issues/27899) | **Request backed by a hole.** An uninitialized static field has a non-optional type; instance-field initialization checks do not cover it. | Open, Awaiting More Feedback. TS 3.2-dev report. Its multiplication example yields `NaN`, not the exception claimed in the report. |
| [#62917 — Passing `this` from a constructor before all fields are set introduces `undefined`s in some cases](https://github.com/microsoft/TypeScript/issues/62917) | **Related hole.** A constructor exposes `this` before a required field has been assigned. | Closed, Duplicate of the broader #9998 discussion. Adds a constructor-escape example; closure is not a fix. |
| [#56810 — emit an error when using #private fields in their "temporal dead zone"](https://github.com/microsoft/TypeScript/issues/56810) | **Runtime-safety request.** A base constructor calls an override before the derived private state exists. | Open, Awaiting More Feedback. Concerns initialization order; no current strict-mode reproduction performed. |
| [#57212 — Runtime error when a derived class has uninitialized decorated field and a constructor with nested super call](https://github.com/microsoft/TypeScript/issues/57212) | **Report.** Decorator initialization is reported to run before a nested `super()` call. | Open, Needs Investigation. TS 5.4-dev, standard decorators, ES2022, `useDefineForClassFields: true`; example contains `any`. This is an emit/runtime report, not established strict-checker unsoundness. |
| [#7968 — Flag for strict default function `this` types for call-site and assignability checking (`--strictThis`)](https://github.com/microsoft/TypeScript/issues/7968) | **Request.** Check the implicit receiver at calls and during function assignment. | Open, Awaiting More Feedback. A proposed flag, not a current guarantee of `strict` or `noImplicitThis`. |
| [#44513 — Check inferred `this` parameter against interface requirement `this: void`](https://github.com/microsoft/TypeScript/issues/44513) | **Request backed by a hole.** A method reads `this.x` while its interface permits receiver-free calls. | Open, Rescheduled. Example uses 4.3.2; specifically concerns inferred implementation receivers. |

## 11. Proxies, declaration merging, and module resolution

| Source | What to collect | Status and limits |
|---|---|---|
| [#20846 — Typescript can't infer types when using Proxy](https://github.com/microsoft/TypeScript/issues/20846) | **Hole/library typing.** A proxy trap returns a number for a target property whose exposed type remains a function. | Open, Bug / Help Wanted. Depends on Proxy declarations. No current strict-version reproduction checked. |
| [#48439 — Initialization not required for interface and class with same name](https://github.com/microsoft/TypeScript/issues/48439) | **Declaration-trust hole.** Interface/class merging adds a required instance property without adding or requiring runtime initialization. | Closed, no fix label. Author closed after an augmentation explanation; not evidence of a compiler fix. |
| [#50762 — package.json `exports` resolution uses fallback conditions, unlike Node](https://github.com/microsoft/TypeScript/issues/50762) | **Report: resolution mismatch.** TypeScript can continue to a `types` condition after failing to find declarations under a matched `import` condition. The runtime JavaScript may still load correctly. | Closed, Won't Fix / Breaking Change. Concerns `nodenext`. [PR #62483](https://github.com/microsoft/TypeScript/pull/62483) merged a narrower change for `null`; the broader behavior remains. The report does not demonstrate a runtime import failure. |

## 12. Enums and numeric refinements

These discussions need extra care: a surprising number is not necessarily outside
the declared `number` type.

| Source | What to collect | Status and limits |
|---|---|---|
| [#26362 — Reconsider assignability of number to enum type.](https://github.com/microsoft/TypeScript/issues/26362) | **Request.** Restrict general-number assignment to enum types; comments discuss bit-flag compatibility. | Closed, Duplicate. Historical source: do not generalize it into a claim that current TypeScript accepts every out-of-range numeric literal. |
| [#42080 — Type of reverse enum lookup is string \| undefined with noUncheckedIndexedAccess enabled](https://github.com/microsoft/TypeScript/issues/42080) | **Conservative behavior.** A known enum member's reverse lookup still includes `undefined`; asks for more precision. | Open, In Discussion. Evidence that checked indexed access does apply here, not evidence of an unchecked read. |
| [#28682 — Add a --strictNaNChecks option, and a NaN / integer / float type to avoid runtime NaN errors](https://github.com/microsoft/TypeScript/issues/28682) | **Request.** Numeric refinements that make callers handle results such as `parseFloat("string")`. | Open, In Discussion. `NaN` already belongs to `number`; this example does not contradict that static type. `strictNaNChecks` is proposed, not an available option. |

## Reddit discussions

**All 11 entries below are search-excerpt leads.** Full posts and comment threads
could not be read through direct requests. Dates come from search metadata. GitHub
links are listed only when the excerpts showed them. Excerpted code may omit type
arguments, so it is not copied here as a complete reproduction.

### R1. Promise rejection types

[Specifying type a promise rejects in defintions (d.ts)?](https://www.reddit.com/r/typescript/comments/j0b3tn/specifying_type_a_promise_rejects_in_defintions/) — r/typescript, 2020-09-26.

The question asks whether declarations can specify rejection types. Visible replies
link [#6283](https://github.com/microsoft/TypeScript/issues/6283#issuecomment-240804072)
and discuss wrappers or returned success/error objects. Useful technical lead;
catch-variable statements from 2020 need the later `unknown` change taken into account.

### R2. Typed throws and checked exceptions

[Why doesn't typescript have a throws type to annotate functions that can throw an error?](https://www.reddit.com/r/typescript/comments/uj9ws7/why_doesnt_typescript_have_a_throws_type_to/) — r/typescript, 2022-05-05.

The excerpt proposes a `throws` annotation and handling checks. Replies link
[#13219](https://github.com/microsoft/TypeScript/issues/13219), discuss Java checked
exceptions, and contrast thrown errors with returned error values. Technical lead
and developer experience; the upstream decision is the primary source for status.

### R3. The seven-source overview

[The Seven Sources of Unsoundness in TypeScript](https://www.reddit.com/r/programming/comments/ng7h6o/the_seven_sources_of_unsoundness_in_typescript/) — r/programming, 2021-05-19.

Discussion of Dan Vanderkam's article. A visible reply identifies variance as the
cause of an array example. Useful overview lead, not a complete view of the seven
examples or the discussion.

### R4. Strict mode is not every check

[Why TypeScript's “strict: true” isn't enough. Missing compiler flags for production code](https://www.reddit.com/r/programming/comments/1osxrxw/why_typescripts_strict_true_isnt_enough_missing/) — r/programming, 2025-11-09.

An excerpt reproduces part of a linked article about checks outside `strict`.
Useful configuration lead. Its count of “8 rules” must be tied to a compiler
version rather than repeated as a current fact.

### R5. An API bug attributed to `any`

[`any` caused a production bug for me — how are you handling API typing?](https://www.reddit.com/r/javascript/comments/1sdq1hv/any_caused_a_production_bug_for_me_how_are_you/) — r/javascript, 2026-04-06.

The author reports a production failure and asks about API response typing.
Excerpts discuss runtime validation and schema tools. The original failing code
is not visible. Treat this as developer experience, not verified causation.

### R6. Static types and runtime checks

[TypeScript checks types only on compile-time and not on runtime - How can I change that?](https://www.reddit.com/r/javascript/comments/c4rn55/typescript_checks_types_only_on_compiletime_and/) — r/javascript, 2019-06-24.

Replies discuss explicit validation, a handwritten predicate, and io-ts. Useful
for understanding confusion about erased types. A shown predicate is not thereby
verified; the thread predates several later strictness improvements.

### R7. Mutation through a generic setter

[Help: is this an instance of typescript being unsound? What to do if that's the case?](https://www.reddit.com/r/typescript/comments/117l2nt/help_is_this_an_instance_of_typescript_being/) — r/typescript, 2023-02-20.

Visible code and replies discuss `useSetter`, a vehicle union, and the difference
between reading a union of property types and writing a value safe for all
members. Concrete lead for the union-write and generic-indexed-access sections;
the complete example still needs retrieval before reproduction.

### R8. Whether unsoundness causes practical failures

[Has the unsoundness (will explain in the post) actually become a pitfall in practice?](https://www.reddit.com/r/typescript/comments/rthmt4/has_the_unsoundness_will_explain_in_the_post/) — r/typescript, 2022-01-01.

Visible replies distinguish deliberate assertions from accidental violations and
discuss indexing and object variance. One variance example is cut off. Useful
developer experience and discovery material, not a standalone compiler witness.

### R9. What establishes soundness

[How is soundness of complex type systems determined?](https://www.reddit.com/r/ProgrammingLanguages/comments/1ebs2uo/how_is_soundness_of_complex_type_systems/) — r/ProgrammingLanguages, 2024-07-25.

The question starts from the TypeScript unsoundness article. A reply introduces
progress and preservation. Useful PL-theory background; an informal Reddit
explanation is not a soundness proof.

### R10. TypeScript and type-theoretic models

[Reconciling type theory and Typescript type system](https://www.reddit.com/r/ProgrammingLanguages/comments/165w7sp/reconciling_type_theory_and_typescript_type_system/) — r/ProgrammingLanguages, 2023-08-31.

Replies debate types as sets of values, expression provenance, subtyping, and type
judgements. Background terminology and competing explanations, not one verified
runtime mismatch.

### R11. A historical Flow comparison

[Flow vs TypeScript: Type Systems for Javascript](https://www.reddit.com/r/programming/comments/4mgu0n/flow_vs_typescript_type_systems_for_javascript/) — r/programming, 2016-06-04.

A visible commenter says a TypeScript nightly already rejects the article's
nullability example. Other replies distinguish it from variance concerns. Useful
evidence of why old comparisons need versions; not evidence that Flow is fully sound.

## Related reports and corrections

- **Exceptions:** #23060 continues the #13219 request; #56365 is its discussion
  thread. #57943 has a narrower, intentionally incomplete error-information goal.
- **Promise errors:** #6283, #17440, and #39680 overlap but ask for different
  things: a rejection parameter, safer callback input, or both.
- **Predicates:** inferred predicates in PR #57465 do not verify explicit
  predicates in #57436 or fix predicate substitution in #26981.
- **Readonly:** #13347 is the core assignment issue. PR #58296 is closed and
  unmerged. The inference regression #63666 is a different path to losing readonly.
- **Generic overloads:** #50050 is connected to #26631; it remains open despite
  a maintainer describing it as essentially the same cause.
- **Rest arguments:** #62447 is a duplicate of #58552. Its union wrapper is not
  required for the failure.
- **Required dictionary keys:** #62796 is a recent form of #29698. Do not count
  them as two independently solved problems.
- **Generic indexed access:** #60700 moved to #60703; keep both examples under
  one source group.
- **Fresh upstream fix:** #63708 was fixed by PR #64237 on 2026-09-16. A merged
  change and a released compiler version are different facts.
- **Enum lookup:** #42080 contradicts an earlier local research note claiming
  `noUncheckedIndexedAccess` does not affect enum reverse lookups. Keep that claim
  out of future summaries unless new evidence establishes a different case.
- **Numbers:** `NaN` being a `number` is not a violation of its type. Numeric
  refinements belong with stronger feature requests, like typed exceptions.

## Search scope and remaining gaps

Discovery used the earlier feature-list sources and local studies, targeted
GitHub lookups, and the 60 most recently updated issues returned by:

```sh
gh search issues unsound --repo microsoft/TypeScript --limit 60 --sort updated
```

Additional searches covered thrown errors, rejection types, `any`, predicates,
initialization, receivers, proxies, enums, and module resolution. Reddit searches
covered r/typescript, r/javascript, r/programming, and r/ProgrammingLanguages,
including a 2026 query. Existing local notes were seeds, not verification.

Source access and current compiler behavior remain separate:

1. GitHub API access verified issue metadata and the statements summarized here.
   It did not reproduce the code.
2. Reddit provided indexed excerpts. Full-thread access is still missing.
3. Old reports need a fixed compiler version and explicit flags before they can
   support claims about today's strict mode.
4. This pass did not establish separate primary issues for every sibling-getter
   side-effect case or ambient `const enum` version-skew case.
5. Search results that only showed generic arguments as `Promise `, unrelated
   discussions, or incomplete contradictory advice were not used as evidence.

This document records sources only. It does not select fixes, set priorities, or
change the design proposal.

## Background references

- [TypeScript handbook: a note on soundness](https://www.typescriptlang.org/docs/handbook/type-compatibility.html#a-note-on-soundness)
- [TypeScript 4.4: unknown catch variables](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-4.html#defaulting-to-the-unknown-type-in-catch-variables---useunknownincatchvariables)
- [TypeScript 5.5: inferred predicates](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-5-5.html#inferred-type-predicates)
- [Effective TypeScript: the seven sources of unsoundness](https://effectivetypescript.com/2021/05/06/unsoundness/)
