# Review: soundness, correctness, and feasibility of S16-S23

Scope: the eight new rule groups in revision 2 of the user's sound-mode design
(`SOUND_MODE_DESIGN.md`, S16-S23), the coverage table's 69 sources, the new
front-matter text, and whether revision 2 applied the seven changes v4.1
proposed to revision 1. Read-only review. All code claims below were run
against the real tools in this checkout: `node_modules/.bin/tsc` (version
7.0.2, this repo's bundled compiler) and `node --experimental-strip-types`
(Node v22.22.3). Test files live under this session's scratchpad, not in the
repository.

## 1. Summary table

| Rule | Premises checked | Sound as written? | Feasible? | Recommendation |
|---|---|---|---|---|
| S16 typed throws | Yes — `throws` syntax rejected today (new syntax, correctly labeled); stack-overflow-in-narrow-catch hazard confirmed | Sound in intent; two named gaps (lib.d.ts scope, runtime-profile default) | Yes — matches our own v3.10 §H design closely | Adopt with change |
| S17 `Promise<T,E>` | Yes — `return p` vs `return await p` difference confirmed; `finally` abandoning a Promise confirmed (produces an `unhandledRejection`) | Sound as scoped (local tracking only, explicit reject-on-transfer fallback) | Yes, but relies on an undefined "ownership/handling contract" primitive shared with S15/S18/S19 | Adopt with change |
| S18 initialization before observation | Yes — TDZ-closure crash confirmed; `this`-under-construction crash confirmed (private-field brand check) | Sound in intent; the closure/TDZ half has no stated algorithm and echoes an issue upstream declined as "too complex" | Partially — the `this`/module-cycle half is buildable; the general closure half is not scoped to anything tractable | Adopt with change |
| S19 merged class members | Yes — merge-without-initialization crash confirmed | Sound as written | Yes, but "installed members" evidence is left undefined | Adopt with change |
| S20 types paired with runtime module | N/A (resolution behavior, not a type-check example) — cross-checked against the source issue | Sound, matches `arethetypeswrong`'s own algorithm | Yes — near-identical to our own M50 design | Adopt |
| S21 enums and `Flags<E>` | Yes, extensively — see §3.6 | Sound as written once one text gap is closed (see below) | Yes — converges independently with our own I.1/I.2/G28 | Adopt |
| S22 numeric refinements | Reasoned, not runnable (no such types exist today) | Sound as scoped; correctly handles `-0`; correctly defaults to `number` when a proof fails | Yes, cheap — reuses S2's predicate machinery, no new solver | Adopt |
| S23 proxies | Yes — the design's own example confirmed; a transparent-proxy private-field crash confirmed too | Sound as written | Yes — a genuinely new contribution beyond anything in our own ledgers | Adopt |

Bottom line: all eight rules are sound as *design intent*, and every one either
matches or exceeds what our own designs already cover for the same territory.
Two rules (S16, S18) name real, unaddressed gaps big enough to change the
build plan. None of the eight is unsound as written; S14 (revision-1 text,
checked as part of the seven-changes task below) turned out to be sounder than
our own v4.1 review gave it credit for — see §5.

## 2. What was verified, and how

All `// reject`/`// accept` examples in S16-S23 that use plain TypeScript
(not `ts-proposal` syntax) were run against `tsc --strict` (plus
`--noUncheckedIndexedAccess` where relevant) and, where they exercise runtime
behavior, against Node. `ts-proposal` blocks (the `throws` clause, `Promise<T,
E>`, `Flags<E>`, the numeric refinement types) do not exist in current
TypeScript; those are reasoned about analytically and checked only for
syntax rejection (confirming they are genuinely new).

| # | File tested | What it checks | Result |
|---|---|---|---|
| 1 | `s16-throws-syntax.ts` | `function f(): number throws "x"` | `TS1144`/`TS1005` — confirmed new syntax, not parseable today |
| 2 | `s16-stackoverflow.js` | A deep recursion inside a function declared to throw only a string literal | Caught value is a real `RangeError` instance, not a string — confirms the "stack overflow must not silently become a value in a narrow catch type" hazard |
| 3 | `s17-return-vs-return-await.js` | `return p` vs `return await p` inside a `try` | `return p`: local `catch` never runs, rejection surfaces only to the outer caller. `return await p`: local `catch` runs. Matches S17 exactly |
| 4 | `s17-finally-lose.js` | `try { return load() } finally { return undefined }` | Function returns `undefined`; the abandoned Promise's rejection fires as an `unhandledRejection`. Matches S17's `lose()` example exactly |
| 5 | `s18-tdz.ts` / `.js` | `const read = () => value; read(); const value = "ready";` | `tsc --strict`: exit 0 (accepted). Node: first call throws `ReferenceError: Cannot access 'value' before initialization`; second call succeeds. Matches S18 exactly |
| 6 | `s18-this.ts` | Base constructor calls an overridden method reading a derived private field | `tsc --strict --target es2022`: exit 0 (accepted). Node: `TypeError: Cannot read private member #text from an object whose class did not declare it`. Matches S18; see §3.3 for the private-field nuance |
| 7 | `s19-merge.ts` | `interface Person{name:string} class Person{}` then `.name.toUpperCase()` | `tsc --strict`: exit 0. Node: `TypeError: Cannot read properties of undefined`. Matches S19 and ledger 01 C13 exactly |
| 8 | `s21-enum2.ts`, `s21-42080-exact.ts`, `s21-m40.ts` | Enum reverse lookup under `noUncheckedIndexedAccess`, three shapes | See §3.6 — result differs by shape, and this matters |
| 9 | `s23-proxy.ts` / `.js` | The design's own Proxy example | `tsc --strict`: exit 0 (accepted, no gate exists). Node: `TypeError: proxy.run is not a function` |
| 10 | `s23-proxy-private.js` | A fully transparent `new Proxy(box, {})` around a class with a private field | `TypeError: Cannot read private member #value...` even with **no traps at all** |
| 11 | `s14-example.ts` / `.js` | Revision-1's S14 `answer` example, called at a literal argument | `tsc --strict`: exit 0 for **both** the function body and `const bad: "yes" = answer("yes")`. Node: `answer("yes")` actually returns `"no"`. See §5 |

Every one of these confirms the design's stated premise. None of the S16-S23
examples rests on a false claim about current TypeScript or Node behavior.

## 3. Per-rule findings

### 3.1 S16 — typed throws

**What it gets right.** The shape (`throws T` clause, inference by default,
explicit annotation only requested on exports, covariant error types, a
`throws unknown`/`throws never` pair as top/bottom) is essentially the same
design our own v3.10 §H and study 05 already reached independently: Zig-style
inference, Swift-style covariant subtyping and throws-polymorphism, an
absorbing `unknown` default for untyped boundaries, lint-only exhaustiveness.
Independent convergence on the same design is a good sign, not a coincidence
to explain away.

The `finally` completion rule ("a normal `finally` preserves the pending
completion; a return or throw from `finally` replaces it") is exactly
JavaScript's own semantics, confirmed above (test 4). The
resource-exhaustion warning ("a stack overflow must not silently become a
value in a narrow catch type") is a real, confirmed hazard (test 2): a
function declared `throws "negative"` can still, at runtime, throw a
`RangeError`, which is not a string.

**The Java-lambda question, answered concretely.** `invoke<T, E>(work: () =>
T throws E): T throws E` is the right *mechanism* for throws-polymorphism,
and it is sufficient in principle for `Array.prototype.map` too — but only if
`map` is individually rewritten to
`map<U,E>(fn: (v:T,i,arr)=>U /* throws E */): U[] /* throws E */`. S16's text
never says this, and never names a cost. Our own study 05 already measured
this cost precisely: roughly 4,262 signatures across `lib.es5.d.ts` and
`lib.dom.d.ts`, against only 10 existing (unchecked) `@throws` JSDoc comments
today. Without the retrofit, S16's own "untyped-boundary default" rule
(`unknown`, absorbing) already makes an un-retrofitted `.map` sound — just
uninformative, poisoning the caller's inferred throws type to `unknown`. So
there is no soundness hole here, but the design reads as if `invoke<T,E>`
settles the higher-order-function question for the whole standard library
for free. It does not; it settles the mechanism, and the library-authoring
cost is separate, large, and unmentioned.

**Gap 1: no v1 library scope.** S16 never names which library functions get a
`throws` annotation first. Our own v3.10 (H.3 rule 6) already picked a
concrete, small v1 slice: `DOMException`-typed DOM methods, `JSON.parse`/
`stringify`, `decodeURIComponent`/family, `BigInt(string)`, `new URL(string)`.
Recommend adopting that list rather than leaving the scope unstated.

**Gap 2: `using`/`await using` is entirely absent.** This is the single
clearest gap in the whole document. TC39 stage-4, shipped in TypeScript 5.2.
A `using` declaration's disposal call happens at scope exit — including exit
by `throw` — and that disposal call is an ordinary function call that can
itself throw. Our own v3.10 §H.4 names this explicitly as "a language feature
already shipped... with a direct interaction with this section's own throws
model, absent from every draft so far," and gives a worked rule (the disposal
call is a same-scope throw site; `SuppressedError`'s `.error`/`.suppressed`
get typed from the two throws types already in hand). None of this appears
anywhere in S16 or S17. Given that revision 2 is specifically the revision
that *adds* typed exceptions, this omission should be closed before S16/S17
are called complete.

**Gap 3: the runtime-profile default is never stated for this specific
case.** The front-matter says a runtime profile "must either state [the
sufficient-stack-and-memory] assumption or include catchable resource errors
in its error types," but S16 itself never says what the checker does *by
default* when a profile is silent. The document's own general principle
("missing analysis produces `unknown` or an error, never `never`") should
resolve this — an unstated profile should make every throws type conservative
about resource errors — but the text never draws that connection explicitly
inside S16. See §4 for more on the runtime-profile concept itself.

**Recommendation: adopt with change.** Add a named v1 library scope, add the
`using`/`await using` rule (reuse v3.10 §H.4 verbatim, it already fits), and
state the runtime-profile default inside S16 rather than leaving it only in
the front matter.

### 3.2 S17 — `Promise<T, E>` and handling obligations

**What it gets right.** The `then`/`catch`/`finally` rejection-type table is
correct and matches native Promise semantics. The `return p` vs. `return
await p` distinction is confirmed exactly (test 3): a synchronous `catch`
around `return p` never runs even though `p` rejects; `return await p`'s
`catch` does run. The `finally` abandonment case (`lose()`) is confirmed
exactly (test 4): the function returns normally, and the abandoned Promise's
rejection becomes a real, observable `unhandledRejection`. `void p` being
rejected as a discharge mechanism is correct — `void` evaluates and discards
an expression's *value*, not the Promise's pending rejection.

**Is the handling obligation decidable locally?** The design already answers
this honestly, and correctly: no, not in general, and it does not claim
otherwise. "Initially track this obligation through local variables and all
control-flow paths. Transfer through storage, callbacks, or modules needs an
explicit ownership/handling contract; reject unresolved transfers." That is
the right, conservative scoping — reject anything it cannot prove, rather
than guess. The combinator table (`all`/`race`/`any`/`allSettled`) and the
iterator-failure caveat ("iterator failure can leave later, already-created
Promises unhandled... initially accept only checked collections and
protocols whose attachment behavior is proved") are consistent with that
same conservative stance.

**Gap: the array/alias case is not cross-referenced.** A `Promise<T,E>[]`
built locally, then passed to `Promise.all`, is exactly the kind of shared,
writable container S3 and S15 already have rules for (invariant writable
arrays; copy vs. shared array). S17 never says whether a `Promise<T,E>[]`
reference is subject to those rules — meaning a second alias to the same
array could, in principle, push an unhandled-rejection Promise into it after
the local "obligation satisfied" analysis already ran, escaping the very
local tracking S17 relies on. This is not a demonstrated runtime bug (it
requires the design's own array-invariance rule to actually be in force for
Promise arrays specifically, which S17 never states), but it is a real,
unaddressed interaction the text should name.

**Gap: `Promise` declaration merging is not mentioned.** Our own study 05
(open question 10) and v3.10 §H.2 both flag adding a second type parameter to
the global `Promise` type as "the riskiest single item in the whole plan...
interacts with declaration merging." S17 adds exactly this second type
parameter and never raises the risk. Recommend naming it as an open question,
not silently assuming it is free.

**A structural observation, not specific to S17.** S15 ("Ownership types
could express who may write... that choice is open"), S17 ("an explicit
ownership/handling contract"), S18 ("a verified construction-safe contract"),
and S19 ("trusted augmentation contracts") all lean on the same
not-yet-designed primitive — some notion of a checked, transferable
ownership or installation contract. The document never commits to what that
primitive actually is. If it turns out to be expensive or infeasible, four
rules lose their escape valve at once, not one. This is worth tracking as a
single cross-cutting risk rather than four separate open questions.

**Recommendation: adopt with change.** Cross-reference S3/S15 for
Promise-holding containers, name the `Promise`-merging risk as an explicit
open question (matching our own study 05), and either specify the shared
ownership/contract primitive once or explicitly flag it as the design's
single largest remaining unknown.

### 3.3 S18 — initialization before observation

**What it gets right, and what it does not.** The `this`-under-construction
rule ("treat `this` as under construction until the most-derived instance is
ready... open virtual calls must establish the readiness requirements of
every possible override; reject them when that cannot be shown") is the same
shape as our own ledger 01 / v3.10 §G.2 rule, generalized. One real
difference: ledger G.2's own fix is scoped to "a subclass **in the same
compilation**" — necessarily conservative, because an exported, extensible
base class can be subclassed by code the checker never sees. S18's text says
"reject them when that cannot be shown," which, read literally, means an
exported base class with a virtual call in its constructor can *never* be
shown safe against an unknown downstream override — a stricter, more sound
rule than our own, but also a more expensive one to adopt (our own "High"
frequency estimate for this hole was measured against the narrower,
same-compilation-only version of the rule). Worth adopting the stricter
version, but the adoption-cost estimate needs to be redone against it, not
carried over from the narrower rule.

**The closure/TDZ rule is the weakest point in S16-S23.** The design states a
goal — "track whether a binding, field, or receiver is ready separately from
its declared value type" — and gives one worked example: a three-line,
single-file, single-scope closure that reads a `const` before its
initializer runs. That example is real (test 5 confirms the runtime crash),
but it is also *exactly* the shape of GitHub issue #13219's sibling, #13320
("Catch dependencies of functions used before assignment"), which TypeScript
closed as **"Too Complex."** The reason it is too complex in general is that
whether `read()` executes before `value`'s initializer runs can depend on
arbitrary prior control flow — the closure can be exported, passed to another
module, called conditionally, or stored and invoked much later. S18's text
acknowledges this only obliquely ("reject unresolved initialization paths")
without saying what counts as "unresolved" or what approximation the checker
actually computes. This is a real, load-bearing gap: the rule as written is
a goal, not an algorithm, and the one example given does not demonstrate
that the general problem is tractable — it demonstrates the easy case.

Compare with S16, where the inference rule explicitly reuses "the same
call-graph and fixed-point approach return-type inference already needs" —
a concrete mechanism. S18's closure rule has no equivalent sentence anywhere
in the document.

**Module cycles** are a narrower, better-behaved version of the same
problem (module linking order is far more constrained than general control
flow), so "support cycles without premature reads; reject unresolved
initialization paths" is a more plausible claim there, even without a stated
algorithm.

**Decorator/nested-`super()` ordering — a precision correction, not a
soundness objection.** Reading GitHub issue #57212 directly: the reported
symptom is not silent data corruption, it is a hard runtime error ("Must call
super constructor in derived class before accessing 'this' or returning from
derived constructor"), because the emitted `__runInitializers` call lands
before the nested `super()` call rather than after it. S18's response
("initially reject decorated derived constructors with nested or conditional
`super()` until their transforms are verified") is still the right call
regardless of whether the failure is loud or silent — a compiler should not
ship code that reliably throws — but the design's framing implies a silent
correctness risk where the actual, verified risk is a loud one.

**Recommendation: adopt with change.** Keep the `this`-under-construction and
module-cycle text, and re-budget the frequency/cost estimate against the
stricter (any-possible-override) version of the rule. For the closure/TDZ
half, either scope it explicitly to a tractable subset (for example:
same-function-body only, no cross-module or cross-closure capture) or state
plainly that the general form is an open research question, the same one
TypeScript itself already declined to solve for the identical reason.

### 3.4 S19 — merged class members need implementations

Confirmed exactly (test 7, matching ledger 01 C13 and GitHub issue #48439's
own report). The rule text is short and correct: interface/interface merging
combines structural contracts safely; interface/class merging must be
checked against actual initialization, not assumed from the merge itself.

**Gap: "installed members" evidence is never defined.** The text offers two
options — "explicit members or trusted augmentation contracts" — without
choosing between them. Our own v3.10 §G.7 already made this choice: restrict
runtime augmentation to *trusted ambient declarations*, checker-side, because
the binder's per-file cache rules out a bind-time check. Recommend adopting
that answer directly rather than leaving both options open; it is the same
"ownership/handling contract" gap noted under S17, and here at least one
concrete answer already exists in our own material.

**Recommendation: adopt with change.** State the trust-tier answer from
v3.10 §G.7 as the mechanism for "installed members" evidence.

### 3.5 S20 — types paired with the selected runtime module

The design's rule — resolve the runtime branch, then resolve `types`
separately, then compare and report a mismatch — is, point for point, our
own M50 fix (ledger 04 §3.3), which is itself `arethetypeswrong`'s algorithm
moved into the compiler. Reading GitHub issue #50762 directly confirms the
coverage table's own caveat is accurate: the reporter never demonstrated an
actual runtime import failure, and in fact wrote that they expected one and
were "proven wrong in reality." The issue was closed "Won't Fix," with the
maintainers noting a fix "may cause more harm than good." S20's own text
("This addresses the resolution mismatch without claiming its source report
proved a runtime import failure") already states this correctly — no mismatch
to report here.

**One decision our own plan already made that S20 leaves open.** v3.10 §D.9
decided this should be a manifest flag plus a warning, not a hard build
error — "blocking the build on someone else's bug is correct for soundness in
principle and hostile in practice for adoption." S20 only says "a diagnostic
or an explicit untyped boundary," without picking a severity. Recommend
adopting the warning-not-error decision explicitly.

**Recommendation: adopt.** Matches our own design closely; adopt the
explicit warning-severity decision from v3.10.

### 3.6 S21 — enums, and `Flags<E>`

This rule required the most empirical digging, and the result is genuinely
informative for both documents.

**The "reject" example is confirmed still open today.** `function
unchecked(n: number): State { return n; }` compiles clean under
`tsc --strict` with no gate — matches ledger 03/v3.10 §I.1 exactly.

**The "accept" example is not new — it is already true today, for free.**
`const name: string = State[State.Idle]` (a literal, known enum member) was
tested three ways:

| Test | Index | `--strict` only | `--strict --noUncheckedIndexedAccess` |
|---|---|---|---|
| `s21-enum2.ts` line 12 | `State[State.Idle]` (literal member) | compiles, type `string` | **still compiles, still `string`** |
| `s21-enum2.ts` line 13 | `State[n]` (`n: number`, unrelated) | compiles, type `string` | **error: `string \| undefined` not assignable to `string`** |
| `s21-42080-exact.ts` | `Foo[Foo.A]`, the exact code from issue #42080 | compiles | **compiles, still `string`** |
| `s21-m40.ts` | `Color[n as Color]` (cast to the enum's own type) | compiles | **still compiles, still `string`** — this is the real gap |

**This means two things need correcting, in different directions.**

1. GitHub issue #42080 (filed against TypeScript 4.1, December 2020) reported
   that `Foo[Foo.A]` becomes `string | undefined` under
   `noUncheckedIndexedAccess`. That is no longer true against the compiler
   this project ships. TypeScript narrowed literal-member reverse lookups
   back to plain `string` at some point after the issue was filed. The
   coverage table's own note ("Evidence that checked indexed access does
   apply here, not evidence of an unchecked read") and the collection
   document's correction ("keep that claim out of future summaries") are
   both now stale for the literal-member case, and should be updated rather
   than repeated.
2. Our own ledger 04 M40 states "`noUncheckedIndexedAccess` does not apply"
   to the enum reverse read at all. That is also imprecise: it does apply,
   but only for a general `number` index — not for a value of the enum's
   *own* type obtained through an unchecked cast (`n as Color`), which is
   the actually dangerous, still-open case (confirmed by `s21-m40.ts`
   above), and the one M40's own witness program uses.

The design's own S21 text — "Keep general reverse lookups as `string |
undefined`, but prove presence for known emitted numeric members" — already
gets the *substance* right, once "general reverse lookups" is read to include
a value that reached the enum's own type through an unchecked cast, not just
a plain `number`. Recommend a small text repair naming that case explicitly,
so a reader does not conclude (as the current phrasing invites) that a
merely-`Color`-typed value is automatically "known."

**`Flags<E>` and the uint32 carrier.** This converges independently with our
own v3.10 §I.1/§I.2 and ledger 03 G28's `flags enum` proposal — same
rationale (a closed enum and an open bitflag type are different contracts),
same precedent cited independently by both documents (Rust's `bitflags!`,
C#'s `[Flags]`). The carrier text — "respect JavaScript's shift-count and
signed-conversion rules" — correctly anticipates that JavaScript's bitwise
operators are 32-bit *signed* (`~0 === -1`, not `0xFFFFFFFF`), so there is no
soundness gap in the uint32 claim as long as that sentence is honored during
implementation.

**A sequencing risk S21 never mentions.** v3.10 §I.1 names a concrete,
self-referential risk: shipping the numeric-range gate *before* the flags
carve-out would break this very compiler's own `TypeFlags`/`ModifierFlags`/
`NodeFlags`/`ObjectFlags` fields, which use exactly the bitflag idiom the
range gate would newly reject. S21 proposes both pieces but never states they
must land together. Recommend carrying that constraint over explicitly.

**Recommendation: adopt.** Independently convergent with our own I.1/I.2/G28;
adopt the same-change sequencing rule, and repair the reverse-map text to
name the cast-to-enum-type case explicitly.

### 3.7 S22 — numeric refinements

Nothing here exists in current TypeScript, so nothing was run; the following
is a soundness and cost analysis of the rule text itself.

**`-0` and literal interaction.** The text explicitly says "Integer-valued
refinements include `-0`; a separate nonzero proof is needed where zero
would be invalid." This is correct: `Number.isInteger(-0)` is `true`, and
`-0 === 0` is `true`, even though `Object.is(-0, 0)` is `false` and `1 / -0`
differs from `1 / 0`. Treating `-0` as a member of `Integer`/`SafeInteger`
while requiring a separate proof for "nonzero" is the right split.

**Arithmetic widening.** "Finite multiplication can overflow; integer
division can produce a fraction, infinity, or `NaN`; safe-integer addition
can become unsafe. Initially widen unproved results to `number` and require
validation." This is sound and internally consistent with the document's own
"missing analysis produces `unknown` or an error, never `never`" principle —
here the analogous safe default is "widen to `number`," not "assume the
refinement holds."

**Cost.** The design explicitly declines general numeric-range inference
("optional, not assumed") and scopes itself to checked predicates plus
literal-level proofs. That is the cheap, tractable slice: it is essentially
S2's predicate-verification machinery with named refinement types layered on
top, not a new solver. No soundness gap, and low implementation risk.

**What is missing.** No v1 library scope is named — unlike S16, which at
least has one precedent (in our own v3.10, not in this document) for which
library signatures get retyped first. `Number.parseFloat`/`parseInt`,
`Math.floor`/`ceil`/`round`/`trunc`, and `.length` on arrays and strings are
the obvious first candidates and should be named explicitly.

This rule addresses GitHub issue #28682 (still Open/In Discussion as of this
review), and does so with a genuinely useful, appropriately conservative
design — one our own plans never attempted.

**Recommendation: adopt.** Name a v1 library scope before implementation
starts; otherwise sound and cheap as written.

### 3.8 S23 — proxies

Confirmed on two fronts: the design's own literal example (test 9) and a
second, harder case the design's own text predicts but does not itself work
through (test 10).

**The design's own example.** `new Proxy(target, { get() { return 42 } })`
then `proxy.run()` — accepted today (no gate exists at all: `tsc --strict`
exits 0), and crashes at runtime exactly as claimed
(`TypeError: proxy.run is not a function`).

**The harder case: a fully transparent proxy still breaks private fields.**
S23 states, correctly, that "even a transparent proxy is not automatically
its target," specifically for private-field methods. Test 10 confirms this
in the strongest possible form: a `Proxy` with **no traps at all** (`new
Proxy(box, {})`) still throws `TypeError: Cannot read private member #value
from an object whose class did not declare it` when a private method is
called through it. This is a real, sharp, non-obvious JavaScript hazard —
the object identity check for private-field brands is not defeated by proxy
transparency — and the design states it correctly.

**Comparison with our own material.** Our own ledgers do not have a
dedicated Proxy-typing design; ledger 04 lists GitHub issue #20846 as an open
hole with "no current strict-version reproduction checked" and no proposed
fix in its own fix-design section. S23 is therefore a genuinely new
contribution, not a restatement of existing work.

**Implementation shape.** The natural fix is a Tier-A lib overlay change
(the same two-tier mechanism our own v3.10 §D.5 already uses elsewhere):
`ProxyConstructor`'s signature currently returns exactly the target's type
`T`, which is the unsoundness itself. Under S23 it would need to return an
opaque/unknown type by default, with a narrower, checked type available only
through a verified or trusted contract. S23's text does not spell out this
specific lib change, but nothing about it requires new checker machinery
beyond what the document's own lib-overlay pattern already provides
elsewhere.

**Recommendation: adopt.** Sound as written; state the concrete
`ProxyConstructor` lib-overlay change as the implementation mechanism.

## 4. Front-matter: runtime profile, and "never `never`"

Two new front-matter ideas accompany S16-S23.

**"Missing analysis produces `unknown` or an error, never `never`."** This is
a good, general principle, and it is honored consistently across all eight
rules checked in this review: S16's untyped-boundary default, S17's
conservative combinator/iterator handling, S18's "reject unresolved
initialization paths," S21's "general reverse lookups as `string |
undefined`," and S22's "widen unproved results to `number`" are all the same
shape of default. This generalizes our own v3.10/study-05 "absorbing
`unknown`, never the empty set" rule to every new domain revision 2 touches.
Worth crediting explicitly — it is applied uniformly, not just stated once
and forgotten.

**The runtime-profile concept is the least specified new idea in the
document.** It is introduced only in the front matter ("a runtime profile
must either state [the sufficient-stack-and-memory] assumption or include
catchable resource errors in its error types") and never defined anywhere
else — no syntax, no default value, no worked example, no home in the
"How the compiler should apply this" build steps. Contrast this with S20,
which gives a concrete `package.json` example for its own runtime-pairing
concept. Given that the runtime profile is the mechanism carrying the entire
resource-exhaustion soundness caveat for S16 (confirmed real and demonstrable
by test 2), leaving it this underspecified is a genuine gap, not a stylistic
one.

**Reintroducing typed exceptions does not engage with why v4.1 dropped
them.** v4.1 (the merged plan built on revision 1's own spine) removed typed
exceptions from its build phases for a stated, measured reason: "the forced
strict family already gives every catch variable type `unknown`, and only
13 of 285 catch clauses across eleven measured projects annotate a variable
at all today" — a cost-based deferral, not a soundness objection; v3.10's own
typed-exception design was kept as an appendix note precisely because
nothing else in the plan depends on it. Revision 2 re-adds the feature
without mentioning this measurement or rebutting it. There is a real, honest
counter-argument available — Zig- and Swift-style inference makes throws
types visible for free, so a low *manual annotation* rate today does not
predict a low *value* rate once the types show up without being hand-written
— but the document does not make that argument. Recommend either citing the
13/285 measurement and explaining why inference changes the calculus, or
acknowledging the adoption-cost risk directly rather than leaving it
unaddressed.

## 5. Did revision 2 apply v4.1's seven proposed changes?

None of the seven changes v4.1 proposed to revision 1 appear in revision 2's
S1-S15 text. Each was checked by direct comparison against the current
document.

| # | v4.1's proposal | Applied in revision 2? | Evidence |
|---|---|---|---|
| 1 | Replace the `.d.ts` sentence with the two-reducer version | **Not applied** | "How the compiler should apply this" still reads verbatim: "Declaring the target in a `.d.ts` file must not weaken them." No reducers, no measured-cost sentence |
| 2 | Add a Phase-2/exactness-escape paragraph after S9 | **Not applied** | S9 ends at "[Exact types][exact]" with no added paragraph |
| 3 | Add a cycle-breaker/annotation-escape paragraph after S12 | **Not applied** | S12's closing sentence ("report failure rather than assume compatibility or return `any`") is unchanged from revision 1; the proposed addition is absent |
| 4 | Decide methods-readonly | **Not applied** | S4 still reads: "Whether methods become readonly by default is undecided." |
| 5 | Replace S14's example with a conditional-type return | **Not applied — and this is the right outcome, see below** | The `Answers[K]` example is unchanged |
| 6 | Add a sentence to S5 about a readonly source never satisfying a mutable target | **Not applied** | S5's text after the opening sentence goes straight to the code example |
| 7 | Add a density-propagation sentence to S8 | **Not applied** | S8 ends at "every operation on it would need to preserve the absence of holes," with no added sentence |

**Change #5 deserves a closer look, because testing it changes the
conclusion.** v4.1 argued the original S14 example does not demonstrate a
hole: "`Answers[K]` for an unconstrained `K` resolves to `string` for every
`K`, and `\"no\"` satisfies that." That premise is correct as far as it goes
— but test 11 shows the conclusion drawn from it is wrong. Calling the exact,
unmodified function at a literal argument and checking the result against
the call-site-specific instantiated type demonstrates the hole directly,
with the example exactly as written:

```ts
function answer<K extends string>(key: K): Answers[K] {
  return "no";
}
const bad: "yes" = answer("yes"); // tsc --strict: no error
```

`tsc --strict` accepts this with no diagnostic, and at runtime
`answer("yes")` really does return `"no"`. So `bad` is statically believed to
be `"yes"` and is actually `"no"` — a genuine, demonstrated static/runtime
mismatch, using the original example's own signature, no rewrite needed.
v4.1's soundness critique of this example was itself mistaken. Revision 2
not applying change #5 is therefore correct, whether or not that was
deliberate — the original text held up under direct testing and does not
need repair.

**The other six not-applied changes remain live recommendations.** In
particular, change #1 (the `.d.ts` sentence) matters most: v4.1's own
measurement showed the *unqualified* version of that sentence breaks the
standard library's own conformance check and every class decorator in a real
project, and that the two named reducers bring the cost down from 1,075
unfixable diagnostics to 15 real ones across eleven projects. Revision 2
carries the unqualified sentence forward unchanged, with no acknowledgment
of that measurement.

## 6. Coverage table audit

27 of the 69 sources were read directly (GitHub HTML pages, `api.github.com`
being unreachable from this checkout), prioritizing every source tagged
S16-S23 (22 of 22) plus five more from S1-S15 for cross-check. All 27 were
checked against both the coverage table's "Response" column and the
collection document's own "What to collect"/"Status and limits" columns.

| Result | Count | Detail |
|---|---|---|
| Response matches what the issue actually reports | 26 of 27 | No mis-summary found: every "Request"/"Hole"/"Escape" classification in the collection document matched the fetched issue content, and every "Response" in the coverage table is an adequate design answer to it |
| Response technically adequate, but built on a now-stale premise | 1 of 27 (#42080) | See §3.6 — the issue's own reported symptom (December 2020, TypeScript 4.1) no longer reproduces against this project's compiler for the literal-member case; the coverage table's response is still adequate, but the collection document's supporting note needs updating, not just the ledger |
| Closing rationale double-checked (closed ≠ fixed) | 27 of 27 | Every closed issue's actual closing reason was confirmed directly: declined (#13219, #17440), duplicate (#23060, #26362, #62917), working as intended (#6283, #33481, #48439 unclear — see below), won't fix (#50762), too complex (#13320). None of these were miscategorized as "fixed" anywhere in either document |

One closing rationale could not be confirmed from the fetched page: #48439's
close reason was not visible in the fetched content (only that it is closed,
with no stated resolution label). The collection document already flags this
correctly: "Closed, no fix label... not evidence of a compiler fix." No
action needed; this is the collection document already being appropriately
cautious.

### Ledger holes absent from the 69-source collection

The task named several specific candidates. Checked against the collection
and against S1-S23's text directly:

| Ledger finding | In the 69 sources? | Covered by S1-S23's text anyway? |
|---|---|---|
| `using`/`await using`/`Symbol.dispose` interaction with throws (v3.10 §H.4) | No | **No** — absent from S16/S17 entirely (see §3.1, gap 2) |
| Detached `this` (ledger 01 C1, v3.10 §G.1) | No | No — this is an S4-adjacent concern, not one of S16-S23; out of this review's direct scope, but still an uncovered ledger finding overall |
| `Array.isArray` narrowing to `any[]`, erasing `readonly` (ledger 04 M16) | No | No — S8/S9's checked-indexing text does not address narrowing-time erasure from a library type predicate |
| A lying `Symbol.hasInstance` override (ledger 02 N3) | No | Partially — S9 covers the *structural-match-without-instanceof* direction (#33481, #34975) but not the reverse: a custom `Symbol.hasInstance` that claims `true` without a checked body. S2's predicate-checking principle could extend to this, but the text never says so |
| `!:` definite-assignment assertion on class fields (ledger 01 C2) | No | Covered only at the general-principle level (S1's "non-null `!`"), not by name |
| Generator `next(arg)`/`AsyncGenerator` `TReturn` (ledger 03 G27, "flagged, not claimed sound") | No | No |
| Template-literal/`+obj` coercion holes (ledger 01 G.6) | No | No |
| Tuple `sort()` changing positional types | Not separately, but folded into S3's own tuple example | **Yes** — S3 already has this exactly right |
| Async return of a thenable that is not a real Promise (ledger 04 M23) | No | **Yes, by mechanism** — S17's "Hidden then properties follow S9; ordinary structural object types do not prove non-thenability" covers this correctly even without a named source |
| Enum reverse map typed `string` instead of `string \| undefined` (ledger 04 M40) | Yes, via #42080 (see the correction in §3.6) | Yes, S21 covers the substance; the text needs the clarification in §3.6 |

The pattern: everything the task specifically flagged as a candidate ledger
gap **is, in fact, a real gap** except the two rows already handled
correctly by S17 and S3's existing text through general mechanism rather
than a named source. `using`/`await using` is the one with real weight,
because it interacts directly with the machinery S16/S17 are building, not
with a separate, independent feature.

## 7. Blockers

None that block reading or reviewing this design. Two items would block
*implementation* readiness specifically:

1. S18's closure/TDZ rule has no stated algorithm and its one worked example
   matches an upstream issue (#13320) already declined as too complex in
   general. This needs either a tractable scoping or an explicit "open
   research question" label before it can be budgeted as a build step.
2. The runtime-profile concept carries real soundness weight (confirmed by
   the stack-overflow test) but has no concrete specification anywhere in
   the document. It needs a syntax and a stated default before S16 can be
   called complete.

Everything else in S16-S23 is sound as written, and every rule either
matches or improves on the team's own existing designs for the same ground.

## References

GitHub issues read directly for this review (HTML pages via `github.com`,
not the API): #13219, #23060, #56365, #57943, #20024, #41016, #39680,
#17440, #6283, #13320, #27899, #62917, #56810, #57212, #7968, #44513,
#48439, #50762, #20846, #26362, #42080, #28682, #51336, #13347, #57783,
#9998, #33481 (all under `github.com/microsoft/TypeScript`).

Internal documents cited: `sound-plan-v3.md` (v3.10) §H (exceptions), §I
(enums), §G.1-§G.8 (classes), §D.9 (module resolution), §F.10 (thenables);
`sound-plan-v4.md` (front matter and "Changes proposed to the user's
design"); `unsoundness/05-typed-exceptions.md`; `ledger/01-classes-objects.md`
(C1-C21); `ledger/02-narrowing-flow.md` (N3); `ledger/03-type-operators-
generics.md` (G27, G28); `ledger/04-modules-runtime-interop.md` (M16, M23,
M40, M50); `user-design-v2/SOUND_MODE_DESIGN.md`; `user-design-v2/
TYPESCRIPT_UNSAFETY_SOURCES.md`.

Test files, this session's scratchpad,
`soundness-s16-s23/`: `s16-throws-syntax.ts`, `s16-stackoverflow.js`,
`s17-return-vs-return-await.js`, `s17-finally-lose.js`, `s18-tdz.ts`/`.js`,
`s18-this.ts`, `s19-merge.ts`, `s21-enum2.ts`, `s21-enum-unca.ts`,
`s21-42080-exact.ts`, `s21-m40.ts`, `s23-proxy.ts`/`.js`,
`s23-proxy-private.js`, `s14-example.ts`/`.js`.
