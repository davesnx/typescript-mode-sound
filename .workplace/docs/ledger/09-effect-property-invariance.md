# 09 — Effect's 32 property-invariance diagnostics

Increment E3 makes a writable property of a target declared in sound-compiled
source invariant. On Effect v4.0.0-rc.116 (`packages/effect`, commit d62dd0d)
this adds 32 diagnostics. This ledger reads all 32 and gives a verdict for each.

**Answer.** 5 are true positives. 21 are false positives. 6 are cascades.
One rule is worth adding: exempt a property whose type is a function type with
an uninhabited parameter. It lifts 18 of the 32.

## 1. Method and correction

Binary: `scratchpad/parent-verify/tsc-incE2`,
sha256 `3d7aac06…`. Checkout copied to
`scratchpad/classify-effect/effect-probe` so that no other session's tree
changes. Every run: fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`,
`-p packages/effect/tsconfig.json --noEmit --sound`.

The 32 come from E3 alone. `compare.ts parent-incE1 parent-incE3` gives the
same 32; E2 adds none to Effect and removes 3 from hono.

The brief said 11 in `Stream.ts`. The count is 7. The spread is `Stream.ts` 7,
`AtomRegistry.ts` 7, `internal/effect.ts` 3, and 15 over eleven other files.

## 2. What actually fires

The rule reports through `propertyRelatedTo`
(`tsc/internal/checker/relater.go:4659`). The binary predates the
`Sound_mode_Colon_property_0_is_writable…` message, so no chain names the rule.
Two chain shapes appear, and a probe reproduces both:

- `Types of property 'X' are incompatible.` — the rule fired on `X` directly.
- `Type 'A' is not assignable to type 'B'.` with no property line — the declared
  variance check failed first and reported, then the structural fallback hit the
  rule; `reportStructuralErrors` is already false, so the rule's own line is
  dropped.

The second shape covers 18 of 32. In all 18 the governed property is a phantom
variance marker of type `Types.Covariant<X>`, that is `(_: never) => X`.

## 3. The 32

Head messages are identical inside a group, so each group states its head once.
"Property" is the governed property and where it is declared. All governed
properties are mutable; that is why the rule fires.

### Group A — phantom variance marker, 18 sites

Head: `Type '<Wrapper><wide>' is not assignable to type '<Wrapper><void>'`.
Terminal chain line: `Type 'unknown' is not assignable to type 'void'`, or the
same with `X`, `void | X` or `Extract<E3>` for `unknown`.

| site | code | construct | property |
|---|---|---|---|
| `Channel.ts(1763,3)` | TS2375 | return of call `fromTransform(…)` | `Channel.VarianceStruct._OutDone`, Channel.ts:247 |
| `Stream.ts(2572,5)` | TS2345 | argument, `fromChannel` into `.pipe` | same |
| `Stream.ts(7480,5)` | TS2345 | argument, `fromChannel` into `.pipe` | same |
| `Stream.ts(7555,15)` | TS2379 | argument of call `fromChannel(…)` | same |
| `Stream.ts(9230,42)` | TS2379 | arrow body, argument of `fromChannel` | same |
| `Stream.ts(9277,46)` | TS2379 | arrow body, argument of `fromChannel` | same |
| `Stream.ts(9874,17)` | TS2379 | arrow body, argument of `fromChannel` | same |
| `Stream.ts(9923,17)` | TS2379 | arrow body, argument of `fromChannel` | same |
| `SchemaAST.ts(3800,3)` | TS2322 | object-literal method `step`, its return | `Effect.Variance._A`, Effect.ts:155 |
| `internal/effect.ts(3986,3)` | TS2375 | return of call `suspend(…)` | same |
| `internal/effect.ts(4008,54)` | TS2322 | property `finalizer` of a fresh literal | same |
| `internal/effect.ts(4018,7)` | TS2322 | property write `state.finalizer = …` | same |
| `HttpEffect.ts(101,11)` | TS2375 | return of call in an annotated method | same |
| `HttpEffect.ts(111,59)` | TS2375 | return of a conditional in an annotated method | same |
| `PersistedQueue.ts(855,11)` | TS2345 | argument, `Effect.tap(…)` into `.pipe` | same |
| `PersistedQueue.ts(897,15)` | TS2375 | argument of call `Effect.addFinalizer(…)` | same |
| `Persistence.ts(210,9)` | TS2322 | property `setMany` of a fresh literal | same |
| `Persistence.ts(974,11)` | TS2375 | property `clear` of a fresh literal | same |

Verdict for all 18: **FALSE POSITIVE**.

Three of them sit on a property of a fresh object literal. The literal is
exempt; the failure is one level inside the property's own value, where the
source is `Effect<…>` and is not fresh.

### Group B — `Node.parents`, 7 sites

Head, 5 sites: `Argument of type 'NodeImpl<any>' is not assignable to parameter
of type 'Node<any>'`. Head, 2 sites: `Type 'RegistryImpl' is not assignable to
type 'AtomRegistry'`.
Terminal chain line: `Types of property 'parents' are incompatible.`
Property: `Node<A>.parents: Set<Node<any>>`, AtomRegistry.ts:99.
Source property: `NodeImpl.parents: Set<NodeImpl<any>>`, AtomRegistry.ts:604.

| site | code | construct | verdict |
|---|---|---|---|
| `AtomRegistry.ts(430,26)` | TS2345 | argument of `this.onNodeAdded?.(node)` | TRUE POSITIVE |
| `AtomRegistry.ts(489,28)` | TS2345 | argument of `this.onNodeRemoved?.(node)` | CASCADE of 430 |
| `AtomRegistry.ts(504,30)` | TS2345 | argument of `this.onNodeRemoved?.(node)` | CASCADE of 430 |
| `AtomRegistry.ts(547,28)` | TS2345 | argument of `this.onNodeRemoved?.(node)` | CASCADE of 430 |
| `AtomRegistry.ts(561,28)` | TS2345 | argument of `this.onNodeRemoved?.(node)` | CASCADE of 430 |
| `AtomRegistry.ts(125,3)` | TS2322 | return of `new RegistryImpl(…)` | TRUE POSITIVE |
| `AtomRegistry.ts(853,7)` | TS2322 | getter `registry` in object literal `LifetimeProto` | CASCADE of 125 |

The four cascades of 430 are the same comparison at four more call sites. 853
is the same `RegistryImpl` to `AtomRegistry` comparison as 125, reached through
`Lifetime.registry` (`Atom.AtomContext.registry`, Atom.ts:192, readonly, so the
rule is exempt there and the failure comes from the covariant walk).

### Group C — the six singles

| site | code | construct | property | verdict |
|---|---|---|---|---|
| `otlpProtobuf.ts(45,51)` | TS2345 | argument of `encodeArrayValue(…)` | param `{ values: ReadonlyArray<AnyValue> }.values`, otlpProtobuf.ts:65 | TRUE POSITIVE |
| `otlpProtobuf.ts(48,53)` | TS2345 | argument of `encodeKeyValueList(…)` | param `{ values: ReadonlyArray<KeyValue> }.values`, otlpProtobuf.ts:77 | TRUE POSITIVE |
| `ByteSize.ts(493,14)` | TS2322 | initializer, `BI.between` to an annotated const | `BigInt.between` options `.minimum`, BigInt.ts:437 | TRUE POSITIVE |
| `Brand.ts(283,3)` | TS2322 | return of call `Object.assign(…)` | `Brand.Constructor<B>.checks?`, Brand.ts:87 | FALSE POSITIVE |
| `Atom.ts(1297,13)` | TS2375 | annotated variable `pull` | inline `{ done: boolean; … }.done`, Atom.ts:1299 | FALSE POSITIVE |
| `Atom.ts(1313,13)` | TS2375 | return of call `Effect.succeed(…)` | inline `{ done: boolean; … }.done`, Atom.ts:1306 | FALSE POSITIVE |
| `Sharding.ts(898,26)` | TS2345 | argument of `MutableHashMap.set(…)` | inline `{ unprocessed: Set<any>; … }.unprocessed` | CASCADE |

Chain lines, in order: `Types of property 'values' are incompatible.` twice;
`Types of property 'minimum' are incompatible.`;
`Types of property 'checks' are incompatible.`;
`Types of property 'done' are incompatible.` twice;
`Types of property 'unprocessed' are incompatible.`

`ByteSize.ts(493,14)` is a contravariant flip. The chain reads
`Types of parameters 'options' and 'options' are incompatible.` first, so the
governed property belongs to `BigInt.between`'s options object, not ByteSize's.

`Sharding.ts(898,26)` cascades a diagnostic that is already in the incE1
baseline: `Sharding.ts(899,60): TS2339`, `Property 'requestId' does not exist on
type 'PartialRequest'`. The error type makes `new Set([requestId])` infer
`Set<any>`, and `Set<any>` is not identical to `Set<Snowflake>`. Annotating the
sibling `new Map()` removed `interrupts` from the chain and left `unprocessed`,
which confirms the error type as the only remaining source.

## 4. Tally

| verdict | count | sites |
|---|---|---|
| TRUE POSITIVE | 5 | AtomRegistry 430, AtomRegistry 125, otlpProtobuf 45, otlpProtobuf 48, ByteSize 493 |
| CASCADE | 6 | AtomRegistry 489, 504, 547, 561, 853; Sharding 898 |
| FALSE POSITIVE | 21 | Group A's 18, Brand 283, Atom 1297, Atom 1313 |

11 sites report a real hazard. They come from 4 declarations.

## 5. Candidate rules for the false positives, ranked

### Rule P — uninhabited-parameter exemption. Lifts 18.

Do not apply property invariance when the target property's type is a function
type and every call signature has a parameter of type `never`.

**What could go wrong.** A caller writes a wrongly typed function into the slot
through one alias, and a reader through the other alias calls it and gets a
value of the wrong type.

**Why it cannot.** The reader cannot call it. A call needs an argument of type
`never`, and no expression produces one except an assertion, which sound mode
already rejects (TS100071, `'never' is not a valid type assertion target`), or a
diverging call, which never returns. Every other observation the reader can make
on the function value, such as `.length`, `.name` or `typeof`, is independent of
the type argument the marker carries.

This is not the phantom family of ledger 08. Those rules target declared-optional
members for the `synvar` table. `_A` is required and its key text is written in
49 places in Effect's own source, so `phantomwrite` keeps it measured.

### Rule S — extend the freshness exemption to other unaliased constructions. Lifts 3.

E3 exempts a fresh object literal, and E2 extends that to a literal returned by a
function whose inferred return type was widened. Extend the same carrier to two
more expression forms that build a new value at the checked position: the result
of `Object.assign(<fresh>, …)` (Brand 283), and a fresh literal that inference
places in a covariant type argument of the call's return type (Atom 1313, and
Atom 1297 through the union that `Effect.catchCause` builds from it).

**What could go wrong.** The constructed value escapes into a second binding
typed at the narrower type; a write through the wider alias is then read at the
narrower one.

**Why it cannot, under the condition E3 already uses.** The exemption holds only
while the expression has one live binding at this position, so no second binding
at the narrower type exists. Atom 1297 is the weak case: the literal crosses a
union and a second generic call before the check, so a freshness flag must
survive both. Brand 283 and Atom 1313 need only one step.

### Rule A — `any`-tolerant identity. Lifts 1.

`soundPropIdentical` passes when the property type *is* `any`. Make the identity
walk under it relate `any` to everything at any depth, matching what
`typeArgumentsRelatedTo` already does for `Unmeasurable` variance
(`relater.go:4260`).

**What could go wrong.** A value reaches a slot whose declared type is narrower
than what the writer put there, through the `any`-typed position.

**Why it cannot add a hole.** That position is already unchecked. `any` is the
declared escape hatch, and every read and write through it is already
unverified, so tolerating it one level deeper removes no check that was doing
work. The one site it lifts here is a cascade of a baseline error, so fixing that
error clears it too; the rule's value is consistency, not count.

### Rejected — skip invariance in contravariant positions

This would lift ByteSize 493 and parts of Stream 2572 and 7480. It is unsound.
The callee holds the caller's object and can write into it, and the caller reads
the result at its own narrower type. ByteSize 493 is exactly that shape.

## 6. Maintainer changes, all measured

Each change was applied to `effect-probe` and the project recompiled. The diff is
against the unpatched run's 2,050 diagnostics, keyed on `(file, line, column,
code)`.

| change | files | sites cleared | sites added |
|---|---|---|---|
| `readonly` on `_A`, `_E`, `_R` and on the seven `VarianceStruct` members | Effect.ts:155-157, Channel.ts:241-247 | 18 | 0 |
| `readonly` on `parents`, `children`, `listeners` | AtomRegistry.ts:99-101 | 7 | 0 |
| `readonly values` on both encoder parameters | otlpProtobuf.ts:65, 77 | 2 | 0 |
| `readonly minimum`, `readonly maximum` on both overloads | BigInt.ts:437-438, 441-442 | 1 | 0 |
| `readonly checks?` | Brand.ts:87 | 1 | 0 |
| `readonly done` | Atom.ts:1299, 1306 | 2 | 0 |
| annotate `new Map<Snowflake, IncomingEnvelope>()` | Sharding.ts:900 | 0 | 0 |

Together: 2,050 to 2,019. 31 of 32 cleared, nothing added. Only Sharding 898
survives, which its own root explains.

Two notes on shape. The `readonly` on `Node.parents` moved the diagnostic to
`children`, then to `listeners`; all three need it. Marking only the first
`BigInt.between` overload made the checker pair a different overload and gave a
worse message, so both overloads need it.

For the true positives the hazard is concrete:

- **AtomRegistry 430 and 125.** `Node<A>` is exported public API and
  `onNodeRemoved` is a writable public hook. A consumer sets
  `registry.onNodeRemoved = (n) => { n.parents = new Set([myPlainNode]) }`.
  `RegistryImpl` then iterates `node.parents` and calls `NodeImpl`-only members
  such as `remove()` on a value that does not have them.
- **otlpProtobuf 45 and 48.** `encodeArrayValue` can assign any
  `ReadonlyArray`, such as a frozen array, to `value.values`. The caller still
  holds the object as `ArrayValue` and calls `values.push`, which is absent.
- **ByteSize 493.** `BI.between` can write a plain `bigint` into the caller's
  `minimum`. The caller reads it back as `ByteSize` and passes an unbranded
  value where the brand is required.

`readonly` is the right change in all three, because none of these callees
writes. Effect already writes `readonly _A` in `Fiber`, `Redacted`, `PubSub`,
`Request` and `SubscriptionRef`; `Effect.Variance` and `Channel.VarianceStruct`
are the inconsistent ones.

## 7. Recommendation

Add Rule P. It is one syntactic test on the target property's type, it removes
56 percent of this increment's Effect churn, and its soundness rests on a
property sound mode already enforces elsewhere.

Rule S is worth carrying into the freshness work rather than treated as a rule of
its own; it is E2's exemption applied to two more expression forms.

Rule A is a consistency fix, not a count.

## 8. Artefacts

`scratchpad/classify-effect/`: `all-e2.txt` (unpatched run), `all-readonly.txt`
(Rule P's two declarations), `all-fixed.txt`, `all-fixed2.txt` (all changes),
`blocks.txt` (the 32 chains), `probe1.ts` (the mechanism probe),
`patch.js`, `patch2.js`, `diffro.js`, and `effect-probe/`, the patched copy.
