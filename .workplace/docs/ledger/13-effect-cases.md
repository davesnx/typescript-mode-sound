# 13 — Effect's 32 property-invariance cases, one by one

Companion to ledger/09. Same 32 sites, same verdicts, with the Effect source
and the full compiler chain for each. Nothing here re-classifies; the verdicts
come from ledger/09 and the new sites' verdicts from the plan's W55 row.

## 0. Method

Checkout: Effect v4.0.0-rc.116, commit `d62dd0d`, at
`scratchpad/dogfood-effect/effect`, package `packages/effect`. Read only.

Two runs, each with its own fresh `--tsBuildInfoFile`:

```
cd <effect>
GOMEMLIMIT=16GiB <binary> -p packages/effect/tsconfig.json --noEmit --sound \
  --tsBuildInfoFile <scratch>/bi-<name>.json > <scratch>/<name>.out 2>&1
```

| binary | what it is | diagnostics |
|---|---|---|
| `scratchpad/parent-verify/tsc-incE2` | the binary ledger/09 classified with | 2,050 |
| `scratchpad/parent-verify/tsc-main` | current `main` | 2,043 |

Every message block below is copied from those two files. Outputs and the
extracted chains are in `scratchpad/effect-cases/`.

Sections 1 to 3 quote the **`tsc-incE2`** chain, the one ledger/09 read. That
binary predates the `Sound_mode_Colon_property_0_is_writable…` message, so none
of those 32 chains names the rule. Under `tsc-main` each surviving chain gains
the named line, for example:

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(430,26): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
    Sound mode: property 'parents' is writable, so its type 'Set<NodeImpl<any>>' must be identical to 'Set<Node<any>>'; a wider or narrower type would let a write through one alias be read through the other.
```

Section 4 quotes `tsc-main` throughout, so its chains carry that line.

Result over the 32: **13 still reported, 19 no longer reported.** The 19 are
Group A's 18, lifted by Rule P (W51, `soundPropUninhabitedMarker`), and
Brand 283, lifted by D-OPT-INV (W51, optional `missing` versus `undefined`
normalised). A later commit, W55, made a writable data property an invariant
occurrence in the syntactic variance table; that added 12 sites and moved the
column of 5 more. Section 4 covers those 17.

---

## 1. Group A — phantom variance marker, 18 sites

All 18 are **FALSE POSITIVE**, group **marker**.

Two target declarations carry the whole group. Both are written once here.

```ts
// packages/effect/src/Effect.ts
154	export interface Variance<A, E, R> {
155	  _A: Covariant<A>
156	  _E: Covariant<E>
157	  _R: Covariant<R>
158	}
```

```ts
// packages/effect/src/Channel.ts
240	> {
241	  _Env: Types.Covariant<Env>
242	  _InErr: Types.Contravariant<InErr>
243	  _InElem: Types.Contravariant<InElem>
244	  _InDone: Types.Contravariant<InDone>
245	  _OutErr: Types.Covariant<OutErr>
246	  _OutElem: Types.Covariant<OutElem>
247	  _OutDone: Types.Covariant<OutDone>
248	}
```

`Types.Covariant<A>` is `(_: never) => A` (Types.ts:687). The parameter is
`never`, so no reader can call the function. Every marker in this group is
mutable, which is why the rule fires, and uncallable, which is why the write it
guards cannot be observed.

The chains in this group never name the rule. The declared variance check fails
first and reports; `reportStructuralErrors` is already false when the rule then
fires, so the rule's own line is dropped. The head reads
`Type '<Wrapper><wide>' is not assignable to type '<Wrapper><void>'`.

### 1.1 Channel.ts(1763,3) TS2375

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
1758	export const fromWritableStream = <IE, E, A>(options: {
1759	  readonly evaluate: LazyArg<WritableStream<A>>
1760	  readonly onError: (error: unknown) => E
1761	  readonly closeOnDone?: boolean | undefined
1762	}): Channel<never, IE | E, void, Arr.NonEmptyReadonlyArray<A>, IE> =>
1763	  fromTransform((pull: Pull.Pull<Arr.NonEmptyReadonlyArray<A>, IE, unknown>) => {
1764	    const writable = options.evaluate()
1765	    return Effect.succeed(pullIntoWritableStream({ ...options, writable, pull }))
1766	  })
```

```
packages/effect/src/Channel.ts(1763,3): error TS2375: Type 'Channel<never, Exclude<E, Done<any>> | Exclude<IE, Done<any>>, unknown, readonly [A, ...A[]], IE, unknown, never>' is not assignable to type 'Channel<never, E | IE, void, readonly [A, ...A[]], IE, unknown, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

The call returns a channel whose `OutDone` is inferred `unknown`; the annotation
on line 1762 says `void`. `_OutDone` is a mutable marker, so the rule demands
`Covariant<unknown>` and `Covariant<void>` be identical, and they are not. No
reader can call `_OutDone`, so the write the rule guards against is unobservable.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.2 Stream.ts(2572,5) TS2345

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
2564	} = dual(2, <A, E, R, X, E2, R2>(
2565	  self: Stream<A, E, R>,
2566	  schedule: Schedule.Schedule<X, NoInfer<A>, E2, R2>
2567	): Stream<A, E | E2, R | R2> =>
2568	  self.channel.pipe(
2569	    Channel.flattenArray,
2570	    Channel.schedule(schedule),
2571	    Channel.map(Arr.of),
2572	    fromChannel
2573	  ))
```

```
packages/effect/src/Stream.ts(2572,5): error TS2345: Argument of type '<Arr extends Arr.NonEmptyReadonlyArray<any>, E, R>(channel: Channel<Arr, E, void, unknown, unknown, unknown, R>) => Stream<Arr extends readonly [infer A, ...(infer A)[]] ? A : never, E, R>' is not assignable to parameter of type '(_: Channel<[A, ...A[]], E | E2, void | X, unknown, unknown, unknown, R | R2>) => Stream<A, E | E2, R | R2>'.
  Types of parameters 'channel' and '_' are incompatible.
    Type 'Channel<[A, ...A[]], E | E2, void | X, unknown, unknown, unknown, R | R2>' is not assignable to type 'Channel<[A, ...A[]], E | E2, void, unknown, unknown, unknown, R | R2>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
      Type 'void | X' is not assignable to type 'void'.
        Type 'X' is not assignable to type 'void'.
```

`fromChannel` is passed as a function value to `.pipe`, so the comparison flips
into the parameter position. The pipeline's `OutDone` is `void | X`;
`fromChannel` wants `void`. The rule then requires
`Covariant<void | X>` identical to `Covariant<void>`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.3 Stream.ts(7480,5) TS2345

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
7472	): Stream<A3, E3, R | R2 | R3> =>
7473	  Channel.combine(
7474	    Channel.flattenArray(self.channel),
7475	    Channel.flattenArray(that.channel),
7476	    s,
7477	    f
7478	  ).pipe(
7479	    Channel.map(Arr.of),
7480	    fromChannel
7481	  ))
```

```
packages/effect/src/Stream.ts(7480,5): error TS2345: Argument of type '<Arr extends Arr.NonEmptyReadonlyArray<any>, E, R>(channel: Channel<Arr, E, void, unknown, unknown, unknown, R>) => Stream<Arr extends readonly [infer A, ...(infer A)[]] ? A : never, E, R>' is not assignable to parameter of type '(_: Channel<[A3, ...A3[]], Exclude<E3, Done<any>>, Extract<E3>, unknown, unknown, unknown, R | R2 | R3>) => Stream<A3, Exclude<E3, Done<any>>, R | R2 | R3>'.
  Types of parameters 'channel' and '_' are incompatible.
    Type 'Channel<[A3, ...A3[]], Exclude<E3, Done<any>>, Extract<E3>, unknown, unknown, unknown, R | R2 | R3>' is not assignable to type 'Channel<[A3, ...A3[]], Exclude<E3, Done<any>>, void, unknown, unknown, unknown, R | R2 | R3>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
      Type 'Extract<E3>' is not assignable to type 'void'.
        Type 'unknown' is not assignable to type 'void'.
```

Same shape as 2572: `fromChannel` in a `.pipe` argument position. Here the
pipeline's `OutDone` is `Extract<E3>`, which resolves to `unknown`, against
`void`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.4 Stream.ts(7555,15) TS2379

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
7548	  s: LazyArg<S>,
7549	  f: (
7550	    s: S,
7551	    pullLeft: Pull.Pull<Arr.NonEmptyReadonlyArray<A>, E, void>,
7552	    pullRight: Pull.Pull<Arr.NonEmptyReadonlyArray<A2>, E2, void>
7553	  ) => Effect.Effect<readonly [Arr.NonEmptyReadonlyArray<A3>, S], E3, R3>
7554	): Stream<A3, Pull.ExcludeDone<E3>, R | R2 | R3> =>
7555	  fromChannel(Channel.combine(
7556	    self.channel,
7557	    that.channel,
7558	    s,
7559	    f
7560	  )))
```

```
packages/effect/src/Stream.ts(7555,15): error TS2379: Argument of type 'Channel<readonly [A3, ...A3[]], Exclude<E3, Done<any>>, Extract<E3>, unknown, unknown, unknown, R | R2 | R3>' is not assignable to parameter of type 'Channel<readonly [A3, ...A3[]], Exclude<E3, Done<any>>, void, unknown, unknown, unknown, R | R2 | R3>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'Extract<E3>' is not assignable to type 'void'.
    Type 'unknown' is not assignable to type 'void'.
```

Direct call, not a pipe, so the chain is shorter. The argument's `OutDone` is
`Extract<E3>` where the parameter needs `void`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.5 Stream.ts(9230,42) TS2379

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
9227	} = dual(2, <R, R2, E, E2, A, A2>(
9228	  self: Stream<A, E, R>,
9229	  channel: Channel.Channel<Arr.NonEmptyReadonlyArray<A2>, E2, unknown, Arr.NonEmptyReadonlyArray<A>, E, unknown, R2>
9230	): Stream<A2, E2, R | R2> => fromChannel(Channel.pipeTo(self.channel, channel)))
```

```
packages/effect/src/Stream.ts(9230,42): error TS2379: Argument of type 'Channel<readonly [A2, ...A2[]], E2, unknown, unknown, unknown, unknown, R | R2>' is not assignable to parameter of type 'Channel<readonly [A2, ...A2[]], E2, void, unknown, unknown, unknown, R | R2>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

The `channel` parameter on line 9229 declares `OutDone` as `unknown`, and
`pipeTo` carries it through. `fromChannel` needs `void`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.6 Stream.ts(9277,46) TS2379

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
9274	} = dual(2, <R, R2, E, E2, A, A2>(
9275	  self: Stream<A, E, R>,
9276	  channel: Channel.Channel<Arr.NonEmptyReadonlyArray<A2>, E2, unknown, Arr.NonEmptyReadonlyArray<A>, E, unknown, R2>
9277	): Stream<A2, E | E2, R | R2> => fromChannel(Channel.pipeToOrFail(self.channel, channel)))
```

```
packages/effect/src/Stream.ts(9277,46): error TS2379: Argument of type 'Channel<readonly [A2, ...A2[]], E | E2, unknown, unknown, unknown, unknown, R | R2>' is not assignable to parameter of type 'Channel<readonly [A2, ...A2[]], E | E2, void, unknown, unknown, unknown, R | R2>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

Same as 9230 with `pipeToOrFail` in place of `pipeTo`. The declared `unknown`
on the parameter reaches `fromChannel`, which needs `void`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.7 Stream.ts(9874,17) TS2379

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
9871	} = dual(
9872	  2,
9873	  <A, E, R, X, E2, R2>(self: Stream<A, E, R>, effect: Effect.Effect<X, E2, R2>): Stream<A, E | E2, R | R2> =>
9874	    fromChannel(Channel.interruptWhen(self.channel, effect))
9875	)
```

```
packages/effect/src/Stream.ts(9874,17): error TS2379: Argument of type 'Channel<readonly [A, ...A[]], E | E2, void | X, unknown, unknown, unknown, R | R2>' is not assignable to parameter of type 'Channel<readonly [A, ...A[]], E | E2, void, unknown, unknown, unknown, R | R2>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'void | X' is not assignable to type 'void'.
    Type 'X' is not assignable to type 'void'.
```

`interruptWhen` widens `OutDone` to `void | X`, because the interrupting effect
succeeds with `X`. `fromChannel` needs `void`.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.8 Stream.ts(9923,17) TS2379

FALSE POSITIVE, marker. Target: `Channel.VarianceStruct._OutDone`, Channel.ts:247.

```ts
9920	} = dual(
9921	  2,
9922	  <A, E, R, X, E2, R2>(self: Stream<A, E, R>, effect: Effect.Effect<X, E2, R2>): Stream<A, E | E2, R | R2> =>
9923	    fromChannel(Channel.haltWhen(self.channel, effect))
9924	)
```

```
packages/effect/src/Stream.ts(9923,17): error TS2379: Argument of type 'Channel<readonly [A, ...A[]], E | E2, void | X, unknown, unknown, unknown, R | R2>' is not assignable to parameter of type 'Channel<readonly [A, ...A[]], E | E2, void, unknown, unknown, unknown, R | R2>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'void | X' is not assignable to type 'void'.
    Type 'X' is not assignable to type 'void'.
```

Identical to 9874 with `haltWhen`. The two functions share the widening.

Maintainer change: `readonly _OutDone` at Channel.ts:247.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.9 SchemaAST.ts(3800,3) TS2322

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
3795	}, AST>()({
3796	  onItem(s, ast) {
3797	    const parser = s.compile(ast)
3798	    return parser(s.input, s.options)
3799	  },
3800	  step(s, candidate, exit) {
3801	    if (exit._tag === "Failure") {
3802	      const issue = InternalSchemaCause.getSchemaIssue(exit.cause)
3803	      if (issue === undefined) {
3804	        return exit
3805	      }
3806	      if (s.issues) s.issues.push(issue)
```

```
packages/effect/src/SchemaAST.ts(3800,3): error TS2322: Type '(s: { readonly compile: (ast: AST) => Parser; readonly ast: Union<AST>; readonly input: unknown; readonly options: ParseOptions; out: Success<unknown, Issue> | undefined; readonly successes: AST[] | undefined; issues: Issue[] | undefined; }, candidate: AST, exit: Exit<unknown, Issue>) => Failure<unknown, Issue> | Success<void, never> | Success<never, OneOf> | undefined' is not assignable to type '(state: { readonly compile: (ast: AST) => Parser; readonly ast: Union<AST>; readonly input: unknown; readonly options: ParseOptions; out: Success<unknown, Issue> | undefined; readonly successes: AST[] | undefined; issues: Issue[] | undefined; }, item: AST, exit: Exit<unknown, Issue>, index: number) => void | Exit<void, Issue>'.
  Type 'Failure<unknown, Issue> | Success<void, never> | Success<never, OneOf> | undefined' is not assignable to type 'void | Exit<void, Issue>'.
    Type 'Failure<unknown, Issue>' is not assignable to type 'void | Exit<void, Issue>'.
      Type 'Failure<unknown, Issue>' is not assignable to type 'Failure<void, Issue>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
        Type 'unknown' is not assignable to type 'void'.
```

The method returns `exit` unchanged on line 3804, so its success type stays
`unknown`; the expected `step` returns `Exit<void, Issue>`. `Exit` carries
`Effect.Variance`, so the walk reaches `_A` and the rule requires
`Covariant<unknown>` identical to `Covariant<void>`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.10 internal/effect.ts(3986,3) TS2375

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
3982	export const scopeAddFinalizerExit = (
3983	  scope: Scope.Scope,
3984	  finalizer: (exit: Exit.Exit<any, any>) => Effect.Effect<unknown>
3985	): Effect.Effect<void> => {
3986	  return suspend(() => {
3987	    if (scope.state._tag === "Closed") {
3988	      return finalizer(scope.state.exit)
3989	    }
3990	    scopeAddFinalizerUnsafe(scope, {}, finalizer)
3991	    return void_
3992	  })
```

```
packages/effect/src/internal/effect.ts(3986,3): error TS2375: Type 'Effect<unknown, never, never>' is not assignable to type 'Effect<void, never, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

Line 3988 returns the finalizer's own `Effect<unknown>`, so `suspend` infers
`Effect<unknown, never, never>`; the declared return on line 3985 is
`Effect<void>`. The rule then compares the mutable `_A` marker.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.11 internal/effect.ts(4008,54) TS2322

FALSE POSITIVE, marker, on a property of a fresh object literal. Target:
`Effect.Variance._A`, Effect.ts:155.

```ts
4002	export const scopeAddFinalizerUnsafe = (
4003	  scope: Scope.Scope,
4004	  key: {},
4005	  finalizer: (exit: Exit.Exit<any, any>) => Effect.Effect<unknown>
4006	): void => {
4007	  if (scope.state._tag === "Empty") {
4008	    scope.state = { _tag: "Open", finalizerKey: key, finalizer, finalizers: undefined }
4009	  } else if (scope.state._tag === "Open") {
```

```
packages/effect/src/internal/effect.ts(4008,54): error TS2322: Type '(exit: Exit<any, any>) => Effect<unknown, never, never>' is not assignable to type '(exit: Exit<any, any>) => Effect<void, never, never>'.
  Type 'Effect<unknown, never, never>' is not assignable to type 'Effect<void, never, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
    Type 'unknown' is not assignable to type 'void'.
```

The literal on line 4008 is fresh and so exempt, but the failure is one level
inside the `finalizer` property: the value there is the parameter from line
4005, typed `Effect<unknown>`, which is not fresh. The scope state wants
`Effect<void>`, and the rule compares `_A`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.12 internal/effect.ts(4018,7) TS2322

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
4014	      state.finalizer = undefined
4015	      state.finalizers.set(key, finalizer)
4016	    } else if (state.finalizers === undefined) {
4017	      state.finalizerKey = key
4018	      state.finalizer = finalizer
4019	    } else {
4020	      state.finalizers.set(key, finalizer)
4021	    }
```

```
packages/effect/src/internal/effect.ts(4018,7): error TS2322: Type '(exit: Exit<any, any>) => Effect<unknown, never, never>' is not assignable to type '(exit: Exit<any, any>) => Effect<void, never, never>'.
  Type 'Effect<unknown, never, never>' is not assignable to type 'Effect<void, never, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
    Type 'unknown' is not assignable to type 'void'.
```

A plain property write, no literal in sight. Same mismatch as 4008:
`Effect<unknown>` into a slot declared `Effect<void>`, reaching `_A`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.13 HttpEffect.ts(101,11) TS2375

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
 98	        onFailure(cause): Effect.Effect<void, EH, RH> {
 99	          reportCauseUnsafe(Fiber.getCurrent()!, cause)
100	          if (handledSymbol in request) return Effect.void
101	          return Effect.matchCauseEffectEager(causeResponse(cause), {
102	            onFailure(_) {
103	              return handleResponse(request, Response.empty({ status: 500 }))
104	            },
105	            onSuccess([response]) {
106	              return handleResponse(request, response)
107	            }
108	          })
109	        },
```

```
packages/effect/src/unstable/http/HttpEffect.ts(101,11): error TS2375: Type 'Effect<unknown, EH, RH>' is not assignable to type 'Effect<void, EH, RH>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

`handleResponse` gives back `Effect<unknown>`, so the whole
`matchCauseEffectEager` infers `Effect<unknown, EH, RH>`. The method is
annotated `Effect.Effect<void, EH, RH>` on line 98.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.14 HttpEffect.ts(111,59) TS2375

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
110	        onSuccess(response): Effect.Effect<void, EH, RH> {
111	          return handledSymbol in request ? Effect.void : handleResponse(request, response)
112	        }
113	      })
```

```
packages/effect/src/unstable/http/HttpEffect.ts(111,59): error TS2375: Type 'Effect<unknown, EH, RH>' is not assignable to type 'Effect<void, EH, RH>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

The column points at the conditional's second branch,
`handleResponse(request, response)`, which is `Effect<unknown, EH, RH>`. The
method's annotation on line 110 asks for `Effect<void, EH, RH>`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.15 PersistedQueue.ts(855,11) TS2345

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
848	        : redis.send("RPUSH", keys.queue, payload)).pipe(
849	          Effect.mapError(({ cause }) =>
850	            new PersistedQueueError({
851	              message: "Failed to offer element to persisted queue",
852	              cause
853	            })
854	          ),
855	          Effect.tap(() =>
856	            Effect.sync(() => {
857	              queueStates.peek(name)?.nudge.openUnsafe()
858	            })
859	          )
860	        )
```

```
packages/effect/src/unstable/persistence/PersistedQueue.ts(855,11): error TS2345: Argument of type '<E, R>(self: Effect<void, E, R>) => Effect<void, E, R>' is not assignable to parameter of type '(_: Effect<unknown, PersistedQueueError, never>) => Effect<void, PersistedQueueError, never>'.
  Types of parameters 'self' and '_' are incompatible.
    Type 'Effect<unknown, PersistedQueueError, never>' is not assignable to type 'Effect<void, PersistedQueueError, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
      Type 'unknown' is not assignable to type 'void'.
```

`Effect.tap(...)` produces a function whose `self` is `Effect<void, E, R>`, but
the pipeline value at that step is `Effect<unknown, PersistedQueueError, never>`
because `redis.send` gives `unknown`. The parameter position flips the
comparison, then the rule compares `_A`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.16 PersistedQueue.ts(897,15) TS2375

FALSE POSITIVE, marker. Target: `Effect.Variance._A`, Effect.ts:155.

```ts
896	            return Effect.addFinalizer((exit) =>
897	              Effect.suspend(() => {
898	                const now = clock.currentTimeMillisUnsafe()
899	                if (exit._tag === "Success") {
900	                  return ack(complete(keys.pending, lock, keys.attempts, keys.ids, element.id, now))
901	                }
902	                const dead = deadLetterFromCause(exit.cause)
```

```
packages/effect/src/unstable/persistence/PersistedQueue.ts(897,15): error TS2375: Type 'Effect<unknown, never, never>' is not assignable to type 'Effect<void, never, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

`addFinalizer` wants a finalizer returning `Effect<void>`; the `suspend` body
returns `ack(...)`, whose success type is `unknown`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.17 Persistence.ts(210,9) TS2322

FALSE POSITIVE, marker, on a property of a fresh object literal. Target:
`Effect.Variance._A`, Effect.ts:155.

```ts
208	          )
209	        },
210	        setMany: Effect.fnUntraced(function*(entries) {
211	          const encodedEntries = Arr.empty<readonly [string, object, Duration.Duration | undefined]>()
212	          for (const [key, value] of entries) {
213	            const ttl = Duration.fromInputUnsafe(timeToLive(value, key))
214	            if (Duration.isZero(ttl) || Duration.isNegative(ttl)) continue
215	            const encoded = Persistable.serializeExit(key, value)
216	            const exit = Exit.isExit(encoded)
```

```
packages/effect/src/unstable/persistence/Persistence.ts(210,9): error TS2322: Type '(entries: Iterable<readonly [Persistable<A, E>, Exit<A["Type"], E["Type"]>]>) => Effect<unknown, PersistenceError | SchemaError, A["EncodingServices"] | E["EncodingServices"]>' is not assignable to type '<A extends Schema.Constraint, E extends Schema.Constraint>(entries: Iterable<readonly [Persistable<A, E>, Exit<A["Type"], E["Type"]>]>) => Effect<void, PersistenceError | SchemaError, A["EncodingServices"] | E["EncodingServices"]>'.
  Type 'Effect<unknown, PersistenceError | SchemaError, A["EncodingServices"] | E["EncodingServices"]>' is not assignable to type 'Effect<void, PersistenceError | SchemaError, A["EncodingServices"] | E["EncodingServices"]>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
    Type 'unknown' is not assignable to type 'void'.
```

The enclosing literal is fresh and exempt; the failure is inside the `setMany`
property. The generator function's inferred success type is `unknown` where the
store interface declares `void`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

### 1.18 Persistence.ts(974,11) TS2375

FALSE POSITIVE, marker, on a property of a fresh object literal. Target:
`Effect.Variance._A`, Effect.ts:155.

```ts
969	          remove: (key) =>
970	            Effect.mapError(
971	              redis.send("DEL", prefixed(key)),
972	              ({ cause }) => new PersistenceError({ message: `Failed to remove key ${key} from Redis`, cause })
973	            ),
974	          clear: redis.send<Array<string>>("KEYS", `${prefix}:*`).pipe(
975	            Effect.flatMap((keys) => keys.length === 0 ? Effect.void : redis.send("DEL", ...keys)),
976	            Effect.mapError(({ cause }) =>
977	              new PersistenceError({
978	                message: `Failed to clear keys from Redis`,
979	                cause
980	              })
```

```
packages/effect/src/unstable/persistence/Persistence.ts(974,11): error TS2375: Type 'Effect<unknown, PersistenceError, never>' is not assignable to type 'Effect<void, PersistenceError, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type 'unknown' is not assignable to type 'void'.
```

Same shape as 210. The `clear` property's value is a pipeline ending in
`redis.send("DEL", ...keys)`, success type `unknown`; the interface declares
`Effect<void>`.

Maintainer change: `readonly _A` at Effect.ts:155.

Status under tsc-main: no longer reported (exempted by Rule P, W51).

---

## 2. Group B — `Node.parents`, 7 sites

The target declaration and the source class field, shared by all seven:

```ts
// packages/effect/src/unstable/reactivity/AtomRegistry.ts
 96	export interface Node<A> {
 97	  readonly atom: Atom.Atom<A>
 98	  readonly value: () => A
 99	  parents: Set<Node<any>>
100	  children: Set<Node<any>>
101	  listeners: Set<() => void>
102	  currentState(): "uninitialized" | "stale" | "valid" | "removed"
103	}
```

```ts
// packages/effect/src/unstable/reactivity/AtomRegistry.ts, class NodeImpl
604	  parents = new Set<NodeImpl<any>>()
605	  previousParents: Set<NodeImpl<any>> | undefined
606	  children = new Set<NodeImpl<any>>()
607	  listeners = new Set<() => void>()
```

`Set<NodeImpl<any>>` is not identical to `Set<Node<any>>`, and `parents` is
mutable on the public interface, so the rule fires on every comparison of
`NodeImpl` against `Node`.

The public hooks that receive a `Node<any>`:

```ts
// packages/effect/src/unstable/reactivity/AtomRegistry.ts, interface AtomRegistry
 81	  onNodeAdded?: ((node: Node<any>) => void) | undefined
 82	  onNodeRemoved?: ((node: Node<any>) => void) | undefined
```

### 2.1 AtomRegistry.ts(430,26) TS2345

**TRUE POSITIVE**, real hazard.

```ts
424	  ensureNode<A>(atom: Atom.Atom<A>): NodeImpl<A> {
425	    const key = atomKey(atom)
426	    let node = this.nodes.get(key)
427	    if (node === undefined) {
428	      node = this.createNode(atom)
429	      this.nodes.set(key, node)
430	      this.onNodeAdded?.(node)
431	    } else if (this.atomHasTtl(atom)) {
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(430,26): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
```

The registry hands its own `NodeImpl` to a hook declared to take `Node<any>`.
`Node.parents` is writable, so the two aliases must agree exactly, and they do
not. The hazard is concrete: a consumer sets
`registry.onNodeRemoved = (n) => { n.parents = new Set([myPlainNode]) }`,
writing plain `Node` values through the public alias. `RegistryImpl` then
iterates `node.parents` and calls `NodeImpl`-only members such as `remove()` on
values that do not have them.

Maintainer change: `readonly parents`, `readonly children`, `readonly listeners`
at AtomRegistry.ts:99-101.

Status under tsc-main: still reported.

### 2.2 AtomRegistry.ts(489,28) TS2345

CASCADE of 430.

```ts
483	  removeNode(node: NodeImpl<any>): void {
484	    if (this.atomHasTtl(node.atom)) {
485	      this.setNodeTimeout(node)
486	    } else {
487	      this.nodes.delete(atomKey(node.atom))
488	      node.remove()
489	      this.onNodeRemoved?.(node)
490	    }
491	  }
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(489,28): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
```

The same `NodeImpl` into `Node` comparison at a second call site. It cascades
from 430: the single declaration change clears both.

Maintainer change: `readonly parents` at AtomRegistry.ts:99 (with 100 and 101).

Status under tsc-main: still reported.

### 2.3 AtomRegistry.ts(504,30) TS2345

CASCADE of 430.

```ts
499	    if (this.#currentSweepTTL !== null) {
500	      idleTTL -= this.#currentSweepTTL
501	      if (idleTTL <= 0) {
502	        this.nodes.delete(atomKey(node.atom))
503	        node.remove()
504	        this.onNodeRemoved?.(node)
505	        return
506	      }
507	    }
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(504,30): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
```

Third call site of the same hook, inside the timeout path.

Maintainer change: `readonly parents` at AtomRegistry.ts:99 (with 100 and 101).

Status under tsc-main: still reported.

### 2.4 AtomRegistry.ts(547,28) TS2345

CASCADE of 430.

```ts
543	    nodes.forEach((node) => {
544	      this.nodeTimeoutBucket.delete(node)
545	      if (!node.canBeRemoved) return
546	      this.nodes.delete(atomKey(node.atom))
547	      this.onNodeRemoved?.(node)
548	      this.#currentSweepTTL = node.atom.idleTTL ?? this.defaultIdleTTL!
549	      node.remove()
550	      this.#currentSweepTTL = null
551	    })
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(547,28): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
```

Fourth call site, in the timeout-bucket sweep.

Maintainer change: `readonly parents` at AtomRegistry.ts:99 (with 100 and 101).

Status under tsc-main: still reported.

### 2.5 AtomRegistry.ts(561,28) TS2345

CASCADE of 430.

```ts
554	  reset(): void {
555	    this.timeoutBuckets.forEach(([, handle]) => clearTimeout(handle))
556	    this.timeoutBuckets.clear()
557	    this.nodeTimeoutBucket.clear()
558	
559	    this.nodes.forEach((node) => {
560	      node.remove()
561	      this.onNodeRemoved?.(node)
562	    })
563	    this.nodes.clear()
564	  }
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(561,28): error TS2345: Argument of type 'NodeImpl<any>' is not assignable to parameter of type 'Node<any>'.
  Types of property 'parents' are incompatible.
```

Fifth and last call site of `onNodeRemoved`, in `reset`.

Maintainer change: `readonly parents` at AtomRegistry.ts:99 (with 100 and 101).

Status under tsc-main: still reported.

### 2.6 AtomRegistry.ts(125,3) TS2322

**TRUE POSITIVE**, real hazard.

```ts
118	  options?: {
119	    readonly initialValues?: Iterable<readonly [Atom.Atom<any>, any]> | undefined
120	    readonly scheduleTask?: ((f: () => void) => () => void) | undefined
121	    readonly timeoutResolution?: number | undefined
122	    readonly defaultIdleTTL?: number | undefined
123	  } | undefined
124	): AtomRegistry =>
125	  new RegistryImpl(
126	    options?.initialValues,
127	    options?.scheduleTask,
128	    options?.timeoutResolution,
129	    options?.defaultIdleTTL
130	  )
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(125,3): error TS2322: Type 'RegistryImpl' is not assignable to type 'AtomRegistry'.
  The types returned by 'getNodes().forEach' are incompatible between these types.
    Type '(callbackfn: (value: NodeImpl<any>, key: string | Atom<any>, map: Map<string | Atom<any>, NodeImpl<any>>) => void, thisArg?: any) => void' is not assignable to type '(callbackfn: (value: Node<any>, key: string | Atom<any>, map: ReadonlyMap<string | Atom<any>, Node<any>>) => void, thisArg?: any) => void'.
      Types of parameters 'callbackfn' and 'callbackfn' are incompatible.
        Types of parameters 'value' and 'value' are incompatible.
          Type 'NodeImpl<any>' is not assignable to type 'Node<any>'.
            Types of property 'parents' are incompatible.
```

A second, independent route to the same comparison: the constructor result is
returned as the public `AtomRegistry`, and the walk reaches `Node` through
`getNodes().forEach`. The hazard is the one above. This site is where the public
alias is created, so it is the first place a consumer can attach the hook.

Maintainer change: `readonly parents`, `readonly children`, `readonly listeners`
at AtomRegistry.ts:99-101.

Status under tsc-main: still reported.

### 2.7 AtomRegistry.ts(853,7) TS2322

CASCADE of 125.

```ts
852	const LifetimeProto: Omit<Lifetime<any>, "node" | "finalizers" | "disposed" | "isFn"> = {
853	  get registry(): RegistryImpl {
854	    return (this as Lifetime<any>).node.registry
855	  },
```

```ts
// packages/effect/src/unstable/reactivity/Atom.ts
192	  readonly registry: Registry.AtomRegistry
```

```
packages/effect/src/unstable/reactivity/AtomRegistry.ts(853,7): error TS2322: Type 'RegistryImpl' is not assignable to type 'AtomRegistry'.
  The types returned by 'getNodes().forEach' are incompatible between these types.
    Type '(callbackfn: (value: NodeImpl<any>, key: string | Atom<any>, map: Map<string | Atom<any>, NodeImpl<any>>) => void, thisArg?: any) => void' is not assignable to type '(callbackfn: (value: Node<any>, key: string | Atom<any>, map: ReadonlyMap<string | Atom<any>, Node<any>>) => void, thisArg?: any) => void'.
      Types of parameters 'callbackfn' and 'callbackfn' are incompatible.
        Types of parameters 'value' and 'value' are incompatible.
          Type 'NodeImpl<any>' is not assignable to type 'Node<any>'.
            Types of property 'parents' are incompatible.
```

The same `RegistryImpl` into `AtomRegistry` comparison as 125, reached through
`Lifetime.registry`. `Atom.AtomContext.registry` at Atom.ts:192 is `readonly`,
so the rule is exempt on that property itself; the failure comes from the
covariant walk into `Node`.

Maintainer change: `readonly parents` at AtomRegistry.ts:99 (with 100 and 101).

Status under tsc-main: still reported.

---

## 3. Group C — the six singles

### 3.1 otlpProtobuf.ts(45,51) TS2345

**TRUE POSITIVE**, real hazard.

```ts
 44	  if (value.arrayValue !== undefined) {
 45	    return Proto.messageField(5, encodeArrayValue(value.arrayValue))
 46	  }
 47	  if (value.kvlistValue !== undefined) {
 48	    return Proto.messageField(6, encodeKeyValueList(value.kvlistValue))
 49	  }
```

```ts
// the target declaration, same file
 65	export const encodeArrayValue = (value: { values: ReadonlyArray<AnyValue> }): Uint8Array =>
 66	  Proto.repeatedField(1, value.values, encodeAnyValue)
```

```
packages/effect/src/unstable/observability/internal/otlpProtobuf.ts(45,51): error TS2345: Argument of type 'ArrayValue' is not assignable to parameter of type '{ values: readonly AnyValue[]; }'.
  Types of property 'values' are incompatible.
```

The caller holds an `ArrayValue`, whose `values` is a mutable array; the
parameter declares `values` as a writable property of type `ReadonlyArray`. The
callee can therefore write any `ReadonlyArray`, such as a frozen array, into
`value.values`. The caller still holds the object as `ArrayValue` and calls
`values.push`, which is absent on a `ReadonlyArray` and throws on a frozen one.

Maintainer change: `readonly values` on the parameter at otlpProtobuf.ts:65.

Status under tsc-main: still reported.

### 3.2 otlpProtobuf.ts(48,53) TS2345

**TRUE POSITIVE**, real hazard.

```ts
 47	  if (value.kvlistValue !== undefined) {
 48	    return Proto.messageField(6, encodeKeyValueList(value.kvlistValue))
 49	  }
 50	  if (value.bytesValue !== undefined) {
 51	    return Proto.lengthDelimitedField(7, value.bytesValue)
 52	  }
```

```ts
// the target declaration, same file
 77	export const encodeKeyValueList = (value: { values: ReadonlyArray<KeyValue> }): Uint8Array =>
 78	  Proto.repeatedField(1, value.values, encodeKeyValue)
```

```
packages/effect/src/unstable/observability/internal/otlpProtobuf.ts(48,53): error TS2345: Argument of type 'KeyValueList' is not assignable to parameter of type '{ values: readonly KeyValue[]; }'.
  Types of property 'values' are incompatible.
```

The second encoder, identical in shape to 45. The hazard is the same: the callee
may replace `values` with a frozen array, and the caller's `ArrayValue`-typed
alias keeps calling `push`.

Maintainer change: `readonly values` on the parameter at otlpProtobuf.ts:77.

Status under tsc-main: still reported.

### 3.3 ByteSize.ts(493,14) TS2322

**TRUE POSITIVE**, real hazard, contravariant flip.

```ts
493	export const between: {
494	  (options: { minimum: ByteSize; maximum: ByteSize }): (self: ByteSize) => boolean
495	  (self: ByteSize, options: { minimum: ByteSize; maximum: ByteSize }): boolean
496	} = BI.between
```

```ts
// packages/effect/src/BigInt.ts
435	export const between: {
436	  (options: {
437	    minimum: bigint
438	    maximum: bigint
439	  }): (self: bigint) => boolean
440	  (self: bigint, options: {
441	    minimum: bigint
442	    maximum: bigint
443	  }): boolean
444	} = order.isBetween(Order)
```

```
packages/effect/src/ByteSize.ts(493,14): error TS2322: Type '{ (options: { minimum: bigint; maximum: bigint; }): (self: bigint) => boolean; (self: bigint, options: { minimum: bigint; maximum: bigint; }): boolean; }' is not assignable to type '{ (options: { minimum: ByteSize; maximum: ByteSize; }): (self: ByteSize) => boolean; (self: ByteSize, options: { minimum: ByteSize; maximum: ByteSize; }): boolean; }'.
  Types of parameters 'options' and 'options' are incompatible.
    Type '{ minimum: ByteSize; maximum: ByteSize; }' is not assignable to type '{ minimum: bigint; maximum: bigint; }'.
      Types of property 'minimum' are incompatible.
```

The `Types of parameters 'options' and 'options' are incompatible.` line comes
first, so the governed property is `minimum` on `BigInt.between`'s options
object, not on ByteSize's. `BI.between` can write a plain `bigint` into the
caller's `minimum`. The caller reads it back as `ByteSize` and passes an
unbranded value where the brand is required.

Skipping invariance in contravariant positions was considered and rejected in
ledger/09 §5: the callee holds the caller's object and can write into it, and
this site is exactly that shape.

Maintainer change: `readonly minimum` and `readonly maximum` on **both**
`BigInt.between` overloads, BigInt.ts:437-438 and 441-442. Marking only the
first made the checker pair a different overload and gave a worse message.

Status under tsc-main: still reported.

### 3.4 Brand.ts(283,3) TS2322

FALSE POSITIVE, fresh.

```ts
279	): Constructor<A> {
280	  const result = (input: Brand.Unbranded<A>): Result.Result<A, BrandError> => {
281	    return Result.mapError(SchemaAST.runChecks(checks, input), (issue) => new BrandError(issue)) as any
282	  }
283	  return Object.assign((input: Brand.Unbranded<A>) => Result.getOrThrow(result(input)), {
284	    option: (input: Brand.Unbranded<A>) => Option.getSuccess(result(input)),
285	    result,
286	    is: (input: Brand.Unbranded<A>): input is Brand.Unbranded<A> & A => Result.isSuccess(result(input)),
287	    checks
288	  })
289	}
```

```ts
// the target declaration, same file
 87	  checks?: readonly [SchemaAST.Check<Brand.Unbranded<B>>, ...Array<SchemaAST.Check<Brand.Unbranded<B>>>] | undefined
```

```
packages/effect/src/Brand.ts(283,3): error TS2322: Type '((input: Unbranded<A>) => A) & { option: (input: Unbranded<A>) => Option<A>; result: (input: Unbranded<A>) => Result<A, BrandError>; is: (input: Unbranded<A>) => input is Unbranded<A> & A; checks: readonly [Check<Unbranded<A>>, ...Check<Unbranded<A>>[]]; }' is not assignable to type 'Constructor<A>'.
  Types of property 'checks' are incompatible.
```

The source `checks` is required; the target `checks?` is optional and so carries
`undefined`. The identity walk saw a difference that is only the optional
marker. E3 exempts a fresh object literal, but `Object.assign(<fresh>, …)` was
not a recognised carrier, so ledger/09 proposed Rule S to extend the freshness
exemption to it. In the event a different rule cleared it: D-OPT-INV normalises
optional `missing` against `undefined`, so the two `checks` types are now
identical and the rule never gets the chance to fire.

Maintainer change: `readonly checks?` at Brand.ts:87.

Status under tsc-main: no longer reported (normalised by D-OPT-INV, W51).

### 3.5 Atom.ts(1297,13) TS2375

FALSE POSITIVE, fresh.

```ts
1296	      let acc: ReadonlyArray<A> = Arr.empty<A>()
1297	      const pull: Effect.Effect<
1298	        {
1299	          done: boolean
1300	          items: Arr.NonEmptyArray<A>
1301	        },
1302	        Cause.NoSuchElementError | E,
1303	        Registry.AtomRegistry
1304	      > = Effect.matchCauseEffect(pullChunk, {
```

```
packages/effect/src/unstable/reactivity/Atom.ts(1297,13): error TS2375: Type 'Effect<{ done: boolean; items: [A, ...A[]]; } | { done: false; items: [A, ...A[]]; }, E | NoSuchElementError, never>' is not assignable to type 'Effect<{ done: boolean; items: [A, ...A[]]; }, E | NoSuchElementError, AtomRegistry>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type '{ done: boolean; items: [A, ...A[]]; } | { done: false; items: [A, ...A[]]; }' is not assignable to type '{ done: boolean; items: [A, ...A[]]; }'.
    Types of property 'done' are incompatible.
```

`Effect.catchCause` builds a union in which one arm has `done: false`, a literal
type, while the annotation on line 1299 declares `done: boolean`. The values are
freshly constructed and never aliased at the narrower type, so no second binding
exists to read the wrong value back.

This is the weak case for Rule S: the literal crosses a union and a second
generic call before the check, so a freshness flag has to survive both steps.

Maintainer change: `readonly done` at Atom.ts:1299.

Status under tsc-main: still reported.

### 3.6 Atom.ts(1313,13) TS2375

FALSE POSITIVE, fresh.

```ts
1305	        onFailure(cause): Effect.Effect<
1306	          { done: boolean; items: Arr.NonEmptyArray<A> },
1307	          Cause.NoSuchElementError | E
1308	        > {
1309	          if (Pull.isDoneCause(cause)) {
1310	            if (!Arr.isReadonlyArrayNonEmpty(acc)) {
1311	              return Effect.fail(new Cause.NoSuchElementError(`Atom.pull: no items`))
1312	            }
1313	            return Effect.succeed({ done: true, items: acc as Arr.NonEmptyArray<A> })
1314	          }
```

```
packages/effect/src/unstable/reactivity/Atom.ts(1313,13): error TS2375: Type 'Effect<{ done: true; items: [A, ...A[]]; }, never, never>' is not assignable to type 'Effect<{ done: boolean; items: [A, ...A[]]; }, E | NoSuchElementError, never>' with 'exactOptionalPropertyTypes: true'. Consider adding 'undefined' to the types of the target's properties.
  Type '{ done: true; items: Arr.NonEmptyArray<A>; }' is not assignable to type '{ done: boolean; items: [A, ...A[]]; }'.
    Types of property 'done' are incompatible.
```

The literal on line 1313 is fresh, but inference places it in a covariant type
argument of `Effect.succeed`'s return type, and the freshness flag does not
survive that step. `done: true` is not identical to `done: boolean`. This is the
one-step case for Rule S, and the source of the union that 1297 then trips on.

Maintainer change: `readonly done` at Atom.ts:1306.

Status under tsc-main: still reported.

### 3.7 Sharding.ts(898,26) TS2345

CASCADE of a baseline error.

```ts
887	    const entityResumptionState = MutableHashMap.empty<EntityAddress, {
888	      unprocessed: Set<Snowflake.Snowflake>
889	      interrupts: Map<Snowflake.Snowflake, Message.IncomingEnvelope>
890	    }>()
...
898	      MutableHashMap.set(entityResumptionState, address, {
899	        unprocessed: new Set([lastReceivedMessage.envelope.requestId]),
900	        interrupts: new Map()
901	      })
```

```
packages/effect/src/unstable/cluster/Sharding.ts(898,26): error TS2345: Argument of type 'MutableHashMap<EntityAddress, { unprocessed: Set<Snowflake>; interrupts: Map<Snowflake, IncomingEnvelope>; }>' is not assignable to parameter of type 'MutableHashMap<any, { unprocessed: Set<any>; interrupts: Map<any, any>; }>'.
  Type '{ unprocessed: Set<Snowflake>; interrupts: Map<Snowflake, IncomingEnvelope>; }' is not assignable to type '{ unprocessed: Set<any>; interrupts: Map<any, any>; }'.
    Types of property 'unprocessed' are incompatible.
```

It cascades from a diagnostic already in the incE1 baseline:

```
packages/effect/src/unstable/cluster/Sharding.ts(899,60): error TS2339: Property 'requestId' does not exist on type 'PartialRequest'.
```

The error type makes `new Set([requestId])` infer `Set<any>`, and `Set<any>` is
not identical to `Set<Snowflake>`. Annotating the sibling `new Map()` removed
`interrupts` from the chain and left `unprocessed`, confirming the error type as
the only remaining source. Rule A, the `any`-tolerant identity, would also lift
it, but the root fix clears it anyway.

Maintainer change: none needed; fix the TS2339 at Sharding.ts(899,60).

Status under tsc-main: still reported.

---

## 4. Sites the W55 variance-table change added

W55 made a writable data property an invariant occurrence in the syntactic
variance table (`synvar.go:335`). On Effect it added 12 sites and moved the
column of 5 more. Verdicts below are the plan's W55 row.

### 4.1 Pool.ts — 8 sites, all TRUE POSITIVE

Sites: `(681,44)`, `(707,44)`, `(792,45)`, `(794,28)`, `(803,47)`, `(805,30)`,
`(808,31)`, `(1004,103)`, all TS2345, all the same comparison.

```ts
150	export interface PoolItem<A, E> {
151	  readonly exit: Exit.Exit<A, E>
152	  finalizer: Effect.Effect<void>
153	  refCount: number
154	  disableReclaim: boolean
155	  isAvailable: boolean
156	  availablePrevious: PoolItem<A, E> | undefined
157	  availableNext: PoolItem<A, E> | undefined
158	  release: (exit: Exit.Exit<any, any>) => Effect.Effect<void>
159	}
```

```ts
677	const reservations = new WeakMap<PoolItem<unknown, unknown>, number>()
...
680	const addAvailable = <A, E>(self: Pool<A, E>, item: PoolItem<A, E>): void => {
681	  if (item.isAvailable || reservations.has(item)) return
682	  item.isAvailable = true
683	  item.availablePrevious = self.state.availableTail
684	  item.availableNext = undefined
```

```
packages/effect/src/Pool.ts(681,44): error TS2345: Argument of type 'PoolItem<A, E>' is not assignable to parameter of type 'PoolItem<unknown, unknown>'.
  Type 'unknown' is not assignable to type 'A'.
    'A' could be instantiated with an arbitrary type which could be unrelated to 'unknown'.
```

The other seven chains are byte-identical apart from the position. `PoolItem` is
a mutable linked list: `availablePrevious` and `availableNext` are writable and
recursive in `A`, so passing a `PoolItem<A, E>` where `PoolItem<unknown, unknown>`
is expected lets a write through the `unknown` alias be read at `A`.

Maintainer change: not named in W55. `readonly` is unavailable, because Pool
writes both fields at Pool.ts:683-684, 709-710 and 723-733.

Status under tsc-main: reported; new at W55.

### 4.2 internal/arbitrary/schema.ts — 2 sites, both TRUE POSITIVE

```ts
// packages/effect/src/internal/arbitrary/model.ts
 53	export interface Generator<A> {
 54	  readonly minCost: number
 55	  readonly generate: (state: GenerationState) => Generation<A>
 56	}
 ...
 59	export interface Compiled<A> extends Generator<A> {
 60	  minCost: number
 61	  recursive: boolean
 62	  mayRecurse: boolean
 63	  dependencies: ReadonlyArray<Compiled<any>>
 64	  computeMinCost: () => number
 65	  generate: (state: GenerationState) => Generation<A>
 66	}
```

```ts
 997	    switch (ast._tag) {
 998	      case "Never":
 999	        return uninhabited
1000	      case "Null":
1001	        return constant(null)
...
1578	      const ordered = constraint?.order === BigDecimal.Order ? constraint : undefined
1579	      const compiled: Model.Compiled<unknown> | undefined = BigDecimalArbitrary.make({
```

```
packages/effect/src/internal/arbitrary/schema.ts(999,9): error TS2322: Type 'Compiled<never>' is not assignable to type 'Compiled<any>'.
  Types of property 'generate' are incompatible.
    Sound mode: property 'generate' is writable, so its type '(state: GenerationState) => Generation<never>' must be identical to '(state: GenerationState) => Generation<any>'; a wider or narrower type would let a write through one alias be read through the other.
packages/effect/src/internal/arbitrary/schema.ts(1579,13): error TS2322: Type 'Compiled<BigDecimal> | undefined' is not assignable to type 'Compiled<unknown> | undefined'.
  Type 'Compiled<BigDecimal>' is not assignable to type 'Compiled<unknown>'.
    Types of property 'generate' are incompatible.
      Sound mode: property 'generate' is writable, so its type '(state: GenerationState) => Generation<BigDecimal>' must be identical to '(state: GenerationState) => Generation<unknown>'; a wider or narrower type would let a write through one alias be read through the other.
```

`Compiled<A>` re-declares `generate` writable at model.ts:65, overriding
the base `readonly generate` at model.ts:55, and the code writes it.

Maintainer change: not named in W55. `readonly generate` would match the base
interface but conflicts with the write at schema.ts:180.

Status under tsc-main: reported; new at W55.

### 4.3 Queue.ts — 2 sites, TRUE POSITIVE by the rule, phantom in practice

```ts
168	export interface Enqueue<in A, in E = never> extends Inspectable {
169	  readonly [EnqueueTypeId]: Enqueue.Variance<A, E>
170	  readonly strategy: "suspend" | "dropping" | "sliding"
...
197	  export interface Variance<A, E> {
198	    _A: Types.Contravariant<A>
199	    _E: Types.Contravariant<E>
200	  }
```

```
packages/effect/src/Queue.ts(168,26): error TS2636: Type 'Enqueue<super-A, E>' is not assignable to type 'Enqueue<sub-A, E>' as implied by variance annotation.
  Types of property '[EnqueueTypeId]' are incompatible.
    Type 'Variance<super-A, E>' is not assignable to type 'Variance<sub-A, E>'.
      Type 'super-A' is not assignable to type 'sub-A'.
packages/effect/src/Queue.ts(168,32): error TS2636: Type 'Enqueue<A, super-E>' is not assignable to type 'Enqueue<A, sub-E>' as implied by variance annotation.
  Types of property '[EnqueueTypeId]' are incompatible.
    Type 'Variance<A, super-E>' is not assignable to type 'Variance<A, sub-E>'.
      Type 'super-E' is not assignable to type 'sub-E'.
```

The columns point at the `in A` and `in E` variance annotations on line 168. The
declared contravariance no longer holds once the writable marker is invariant.
`Types.Contravariant<A>` is `(_: A) => void` (Types.ts:762): writable **and**
callable, so Rule P cannot exempt it the way it exempts `Covariant`.

Maintainer change: `readonly _A` at Queue.ts:198. It clears these two and the
five column-moved sites in 4.4. Effect already writes `readonly` on the
enclosing `[EnqueueTypeId]` property at Queue.ts:169.

Status under tsc-main: reported; new at W55.

### 4.4 Column moves — 5 sites, same cause as 4.3

Five pre-existing TS2345 sites kept their line and changed column, because the
`Enqueue` argument now fails before the `Cause` argument does.

| site, incE2 | site, main |
|---|---|
| `Channel.ts(6345,64)` | `Channel.ts(6345,57)` |
| `Channel.ts(6347,43)` | `Channel.ts(6347,36)` |
| `Channel.ts(8448,42)` | `Channel.ts(8448,35)` |
| `Channel.ts(8491,42)` | `Channel.ts(8491,35)` |
| `EventLogRemote.ts(284,64)` | `EventLogRemote.ts(284,54)` |

```ts
// packages/effect/src/Channel.ts
6342	          Effect.catchCause((cause) => {
6343	            const halt = Pull.filterDone(cause)
6344	            if (Result.isSuccess(halt)) {
6345	              return doneLatch.whenOpen(Queue.failCause(queue, cause))
6346	            }
6347	            return Queue.failCause(queue, cause)
6348	          }),
```

Before, at column 64, the second argument:

```
packages/effect/src/Channel.ts(6345,64): error TS2345: Argument of type 'Cause<unknown>' is not assignable to parameter of type 'Cause<OutErr | OutErr1 | Done<OutDone>>'.
  Type 'unknown' is not assignable to type 'OutErr | OutErr1 | Done<OutDone>'.
```

After, at column 57, the first argument:

```
packages/effect/src/Channel.ts(6345,57): error TS2345: Argument of type 'Queue<OutElem, OutErr | OutErr1 | Done<OutDone>>' is not assignable to parameter of type 'Enqueue<OutElem, unknown>'.
  The types of '[EnqueueTypeId]._E' are incompatible between these types.
    Type 'Contravariant<OutErr | OutErr1 | Done<OutDone>>' is not assignable to type 'Contravariant<unknown>'.
      Type 'unknown' is not assignable to type 'OutErr | OutErr1 | Done<OutDone>'.
```

The other four move the same way. `Channel.ts(8448,35)` and `(8491,35)` report
`Queue<OutElem, OutErr | Done<void>>` against `Enqueue<OutElem, unknown>`;
`EventLogRemote.ts(284,54)` reports `Queue<RemoteEntry, EventLogRemoteError>`
against `Enqueue<RemoteEntry, unknown>`.

Maintainer change: `readonly _A` at Queue.ts:198, the same one line as 4.3.

Status under tsc-main: reported at the new column; the old column is gone.

---

## 5. Index

| site | group | verdict | maintainer fix | status now |
|---|---|---|---|---|
| Channel.ts(1763,3) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(2572,5) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(7480,5) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(7555,15) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(9230,42) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(9277,46) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(9874,17) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| Stream.ts(9923,17) | marker | FALSE POSITIVE | `readonly _OutDone`, Channel.ts:247 | no longer reported (Rule P) |
| SchemaAST.ts(3800,3) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| internal/effect.ts(3986,3) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| internal/effect.ts(4008,54) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| internal/effect.ts(4018,7) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| HttpEffect.ts(101,11) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| HttpEffect.ts(111,59) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| PersistedQueue.ts(855,11) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| PersistedQueue.ts(897,15) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| Persistence.ts(210,9) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| Persistence.ts(974,11) | marker | FALSE POSITIVE | `readonly _A`, Effect.ts:155 | no longer reported (Rule P) |
| AtomRegistry.ts(430,26) | real hazard | TRUE POSITIVE | `readonly parents/children/listeners`, AtomRegistry.ts:99-101 | still reported |
| AtomRegistry.ts(489,28) | cascade of 430 | CASCADE | same as 430 | still reported |
| AtomRegistry.ts(504,30) | cascade of 430 | CASCADE | same as 430 | still reported |
| AtomRegistry.ts(547,28) | cascade of 430 | CASCADE | same as 430 | still reported |
| AtomRegistry.ts(561,28) | cascade of 430 | CASCADE | same as 430 | still reported |
| AtomRegistry.ts(125,3) | real hazard | TRUE POSITIVE | same as 430 | still reported |
| AtomRegistry.ts(853,7) | cascade of 125 | CASCADE | same as 430 | still reported |
| otlpProtobuf.ts(45,51) | real hazard | TRUE POSITIVE | `readonly values`, otlpProtobuf.ts:65 | still reported |
| otlpProtobuf.ts(48,53) | real hazard | TRUE POSITIVE | `readonly values`, otlpProtobuf.ts:77 | still reported |
| ByteSize.ts(493,14) | real hazard | TRUE POSITIVE | `readonly minimum`/`maximum`, both BigInt.ts overloads | still reported |
| Brand.ts(283,3) | fresh | FALSE POSITIVE | `readonly checks?`, Brand.ts:87 | no longer reported (D-OPT-INV) |
| Atom.ts(1297,13) | fresh | FALSE POSITIVE | `readonly done`, Atom.ts:1299 | still reported |
| Atom.ts(1313,13) | fresh | FALSE POSITIVE | `readonly done`, Atom.ts:1306 | still reported |
| Sharding.ts(898,26) | cascade of TS2339 | CASCADE | none needed; fix Sharding.ts(899,60) | still reported |
| Pool.ts(681,44) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(707,44) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(792,45) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(794,28) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(803,47) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(805,30) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(808,31) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| Pool.ts(1004,103) | W55, real hazard | TRUE POSITIVE | not named; fields are written | new at W55 |
| arbitrary/schema.ts(999,9) | W55, real hazard | TRUE POSITIVE | not named; `generate` is written | new at W55 |
| arbitrary/schema.ts(1579,13) | W55, real hazard | TRUE POSITIVE | not named; `generate` is written | new at W55 |
| Queue.ts(168,26) | W55, marker but callable | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | new at W55 |
| Queue.ts(168,32) | W55, marker but callable | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | new at W55 |
| Channel.ts(6345,57) | W55, column move | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | moved from col 64 |
| Channel.ts(6347,36) | W55, column move | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | moved from col 43 |
| Channel.ts(8448,35) | W55, column move | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | moved from col 42 |
| Channel.ts(8491,35) | W55, column move | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | moved from col 42 |
| EventLogRemote.ts(284,54) | W55, column move | TRUE POSITIVE | `readonly _A`, Queue.ts:198 | moved from col 64 |

Totals over the original 32: 13 still reported, 19 no longer reported. W55 adds
12 sites and moves 5 columns, taking Effect from 2,050 under `tsc-incE2` to
2,043 under `tsc-main`.
