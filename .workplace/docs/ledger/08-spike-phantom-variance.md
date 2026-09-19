# 08 — Spike: a phantom-optional-property rule for syntactic variance

Question: can a rule that stops `synvar` from treating phantom optional members as
variance-bearing remove the 1,364 diagnostics that `synvar` adds to Effect's own source?

Read-only in the repository. No Git writes. No sub-agents. All work under
`scratchpad/phantom/`. Every run: fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`,
`timeout -s KILL 600`, `$TMPDIR` unset, exit code and stderr both recorded, crash pattern
`fatal error|panic:|^runtime:` scanned over stdout and stderr, diagnostic diffs keyed on
`(file, line, column, code)`. Harness: `scratchpad/phantom/run.sh`, `corpus.sh`,
`cases.sh`, `med.sh`, `medcorpus.sh`, `cmp.sh`, `cmpall.sh`, `overlap.sh`.
**364 recorded output files; 0 crashes.**

---

## 0. Three-line answer

1. **The rule does not work, and the finding's stated cause is wrong.** The three
   candidate rules together remove **4** of Effect's 2,698 diagnostics. Excluding *every*
   declared-optional data property, which no sound rule could do, removes only **706**.
2. **The real cause is the conditional type, not the optional member.** `synvar` reads a
   conditional type's check and extends clauses as invariant occurrences. That is what
   makes the `EffectUnify` / `ChannelUnify` helper interfaces invariant in their one type
   parameter, and every `[Unify.unifySymbol]` and `Symbol.iterator` diagnostic follows from
   it. The existing switch `synvarcondskip` (plan §F.4's own position) removes **1,366** of
   the 1,367 that `synvar` adds, and every diagnostic the phantom rules remove.
3. **Adopted (D-CONDVAR): none of R-a, R-b or R-c; R-d with both fixes**, that is
   `synvarcondunmeas,condany,condtuple` (§11, §12). A check or extends clause occurrence
   marks the parameter Unmeasurable with a structural fallback, lifted from Independent to
   Bivariant so the argument is not skipped; `any` keeps its free pass in the Unmeasurable
   branch; a tuple wrapper inside a check clause is not a storage slot. Measured: hono 79,
   Effect 2,019, zod 115, commander 2, preact 486, and `c3`, `c4` and `c8` all rejected.
   `synvarcondskip` was the earlier recommendation and is **rejected**: it reproduces plain
   TypeScript exactly on all eight cases, including TypeScript's own conditional-type hole,
   and sound mode may not import that hole. §13 has the port notes.

*Sections 1 to 10 below are the original phantom-rule spike and are unchanged. They reach
the `synvarcondskip` recommendation that §11 and §12 then supersede. One control from §11
recolours §3 and §6: plain `tsgo` with sound mode off accepts `c3`, `c4` and the `c8`
witness, so the "unsoundness" charged against `synvarcondskip` is TypeScript's own
behaviour rather than a regression against it.*

---

## 1. Setup

| item | value |
|---|---|
| scratch build | `scratchpad/phantom/tsc`, a `cp -r` of `scratchpad/reach/tsc` |
| binary | `scratchpad/phantom/tsgo-phantom` |
| reference binary | `scratchpad/reach/tsgo-r5` |
| final switch set | `SOUND_OFF=structfallback,recheckfailures` plus `SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard,eoptorigin,eoptscope,vf,tuparr` |
| `SOUND_VARCAP` | 500 |
| `SOUND_ARRID_DEPTH` | 1 |

**Required checks, done first.**

| check | result |
|---|---|
| final switch set on Effect, `tsgo-r5` | **2,698**, the recorded number |
| every new switch off, Effect, `tsgo-phantom` vs `tsgo-r5` | **byte-identical** |
| every new switch off, zod / hono / commander / preact | **byte-identical**, all four |
| crash scan, every run in this spike | **0** of 364 files match the crash pattern |

Corpora: Effect `packages/effect/tsconfig.json`; zod `tsconfig.lib.json`; hono
`tsconfig.build.json`; commander `tsconfig.ts.json`; preact `tsconfig.sound.json`.

---

## 2. The rules

All three hook one place, the top of `synvarWalker.walkMember`, and only a property
signature or property declaration is ever excluded. An optional method, an optional
accessor and an index signature keep their occurrences.

```
skip(m) =
  m is PropertySignature or PropertyDeclaration
  and m has a question token
  and m has a name
  and ( R-b and typeNode(m) mentions `this`
      or R-c and name(m) is a computed name whose expression type is `unique symbol`
      or R-a and key(m) is not in writtenKeys() )
```

**R-a, `phantomwrite`: never written.** `writtenKeys()` is one AST pass over every
non-declaration source file in the program, memoised on the checker. A declaration file
holds no expressions, so it cannot write. The pass records:

```
PropertyAccessExpression that is an assignment target  -> its name text
ElementAccessExpression that is an assignment target   -> its key text, or DYNAMIC
every member of an object literal                      -> its name text, or DYNAMIC
a spread in an object literal                          -> DYNAMIC
a class field with an initializer                      -> its name text
a constructor parameter property                       -> its name text
Object.defineProperty(o, k, d), Reflect.set(o, k, v)   -> k's text, or DYNAMIC
Object.defineProperties / Object.assign, non-literal   -> DYNAMIC
```

A key's text is an identifier, a string or numeric literal, or, for a computed name, the
printed entity name of the key expression, so `[Unify.unifySymbol]` keys on
`"Unify.unifySymbol"`. **The set is keyed on text, not on a resolved symbol.** Resolving
every write target program-wide needs a contextual type for each object literal, which is
a second checker pass and re-enters variance measurement. Text keying errs the safe way:
a write to any `foo` keeps every declared `foo?` measured.

**R-a strict, `phantomwrite,phantomdyn`.** The same, plus: once the program contains one
DYNAMIC write, an ordinarily named property is never excluded. A computed-key property
still is, because naming a `unique symbol` key needs the key expression itself, which the
pass does read.

**R-b, `phantomthis`: phantom shape.** The property's declared type node mentions `this`.
Purely syntactic on the declaration; no program-wide pass. The second half of the
candidate description, "the enclosing type's own type parameters only through a type-level
helper", is not implemented: "type-level helper" has no syntactic test that does not beg
the question, and the conditional-type rule in §8 is the honest version of that idea.

**R-c, `phantomsym`: unique-symbol key.** The name is a `ComputedPropertyName`, it passes
`isLateBindableAST`, and `checkComputedPropertyName` gives a type with
`TypeFlagsUniqueESSymbol`.

Two instruments, not candidate rules: **`phantomall`** excludes every declared-optional
data property, giving the family's ceiling; **`SOUND_PHANTOM_FORCE=<keys>`** makes the
write set forget the named keys, giving the value of a precise, symbol-keyed R-a without
building the resolver for it.

---

## 3. Soundness

**What the exclusion claims.** A phantom member carries no value at run time, so no value
flows through it, so it cannot witness variance. If that claim holds the exclusion is
safe: the member still takes part in every structural comparison, and only the variance
summary changes. **If it is false**, a type parameter whose only occurrence is there
becomes `Independent`, `typeArgumentsRelatedTo` skips it, `C<Wide>` and `C<Narrow>` become
mutually assignable, and a value that does carry the member is read at the wrong type.

**The witness, `cases/c8-witness/`.** One interface, one declaration file, no cast:

```ts
export const c8Key: unique symbol = Symbol.for("c8")
export interface C8Unify<A> { get?: A extends C8<infer X> ? () => X : never }
export interface C8<T> { readonly tag: "c8"; [c8Key]?: C8Unify<this> }

// factory.d.ts
export declare function make<T>(v: T): C8<T> & { [c8Key]: C8Unify<C8<T>> & { get: () => T } }

export function leak(): number {
  const wide: C8<string | number> = make<string | number>(7)
  const narrow: C8<string> = wide   // no cast
  const f = narrow[c8Key]?.get
  return f ? f().length : 0         // `length` of a number at run time
}
```

The member is unwritten in the program, its key is a `unique symbol`, and its declared type
mentions `this`, so **R-a, R-b and R-c all exclude it**. The base design rejects the
program with one TS2375; all three rules accept it. `synvarcondskip` accepts it too.

**Why the rest of sound mode does not catch it.** The value comes from a `.d.ts`-declared
factory, which the trust boundary of plan §A.2 accepts as written. The narrowing
assignment is a plain assignment, so the `as` restrictions never apply. No `any` appears.
The read `narrow[c8Key]?.get` is an ordinary property read. Nothing in the gate set sees
the fault.

The pattern needs a declaration file that promises the member and source that never writes
it: the shape of a library whose runtime lives in one package and whose types live in
another. It is not contrived. **R-a strict is the only defensible member of the family**,
because one dynamic write anywhere keeps every ordinarily named property measured. It also
recovers nothing: 0 diagnostics on Effect.

---

## 4. Effect

Median of three per row for timing; diagnostic counts are exact and stable.

| variant | diagnostics | vs base | TS2636 | blocks naming `Unify` or `Symbol.iterator` |
|---|---|---|---|---|
| final design (base) | 2,698 | — | 60 | 102 |
| R-a `phantomwrite` | 2,694 | −4 | 57 | 99 |
| R-a strict `+phantomdyn` | 2,698 | 0 | 60 | 102 |
| R-b `phantomthis` | 2,698 | 0 | 60 | 102 |
| R-c `phantomsym` | 2,698 | 0 | 60 | 102 |
| R-a + R-b + R-c | 2,694 | −4 | 57 | 99 |
| R-a with a precise write test (probe) | 2,028 | −670 | 42 | 65 |
| `phantomall`, the family's ceiling | 1,993 | −705 | 33 | 62 |
| `synvarcondskip` | 1,334 | −1,364 | 16 | 21 |
| `synvar` off entirely | 1,331 | −1,367 | 16 | 21 |

No variant adds a diagnostic on Effect except `phantomall`, which adds 1.

**Correction to the finding.** The ledger's 1,063 Unify/iterator blocks were counted at
`synvar` on top of Phase 1. At the final switch set the base has **102** such blocks, of
which 42 are the TS2636 annotation diagnostics. The other diagnostics `synvar` adds do not
name `Unify` at all.

**Why the specific rules recover almost nothing.** Two reasons, both measured.

1. `Effect`, `Channel`, `Stream` and `Layer` all declare `out`/`in` on their type
   parameters. `getSyntacticVariances` short-circuits on those modifiers, so the phantom
   member of those interfaces never reaches the variance table. Excluding it changes
   nothing there. The TS2636 check is a *structural* marker comparison
   (`relater.go:4102` skips the variance shortcut for a marker type), so it walks the
   member whatever the table says.
2. The cost sits one level down, in the `XUnify` helper interfaces. `ChannelUnify<A>` has
   one member, `Channel?: () => A[Unify.typeSymbol] extends Channel<…> ? … : never`. The
   occurrence of `A` is inside a conditional type's check clause, which `synvar` reads as
   invariant. `ChannelUnify` therefore becomes invariant in `A`, and the structural
   comparison of `[Unify.unifySymbol]` fails on type-argument identity.

**One text collision costs the whole rule.** R-a excluded 59 of Effect's 181 declared-optional
data properties, `ChannelUnify.Channel?` and `LayerUnify.Layer?` among them, but kept
`EffectUnify.Effect?`, because one object literal in
`packages/effect/src/unstable/cluster/RunnerServer.ts:74` has a property named `Effect`.
`EffectUnify` is the base of every other `XUnify`. Forgetting that one key alone
(`SOUND_PHANTOM_FORCE=Effect`) takes Effect from 2,694 to **2,028**: 666 diagnostics turn
on one identifier. A text-keyed write set cannot be the design.

**R-a is strictly dominated.** The probe with all seven `XUnify` keys forgotten
(`SOUND_PHANTOM_FORCE=Effect,Stream,Option,Result,Sink,Layer,Channel`) gives 2,025.
Comparing its removals with `synvarcondskip`'s, keyed on `(file, line, column, code)`:

| | count |
|---|---|
| removed by the precise R-a probe only | **0** |
| removed by `synvarcondskip` only | 692 |
| removed by both | 674 |

---

## 5. Regression corpus

Final switch set, with and without each rule. Counts are exact.

| project | base | R-a | R-b | R-c | `phantomall` | `synvarcondskip` |
|---|---|---|---|---|---|---|
| zod | 115 | 115 | 115 | 115 | 115 | 115 |
| hono | 82 | 81 | 82 | 82 | 81 | 77 |
| commander | 2 | 2 | 2 | 2 | 2 | 2 |
| preact | 486 | 486 | 486 | 486 | 486 | 486 |

**No rule increases any count on any project.** The only changed keys:

| project | variant | change |
|---|---|---|
| hono | R-a, `phantomall` | −`src/jsx/dom/css.ts(77,14) TS2322` |
| hono | `synvarcondskip` | −`src/context.ts(795,34) TS2345`, −`src/helper/websocket/index.ts(122,43) TS2345`, −`src/helper/websocket/index.ts(123,38) TS2345`, −`src/validator/validator.ts(158,27) TS2345`, −`src/validator/validator.ts(73,7) TS2344` |

Every other project is byte-identical under every variant.

**Timing.** Only Effect runs long enough to resolve. Medians of three, two independent
sets:

| variant | set 1 | set 2 |
|---|---|---|
| base | 2.79 s | 2.77 s |
| R-a | 2.68 s | 2.76 s |

On zod, hono, commander and preact the whole run is 0.16 s to 0.66 s and the
run-to-run spread already exceeds 20 percent in both directions, so **no timing claim is
made for those four**. The direct pre-pass measurement in §7 replaces it.

---

## 6. Unit cases

`scratchpad/phantom/cases/`, rebuilt by `cases/mk.sh`, one directory per case so that each
is its own program. An earlier eight-file single-program version gave a different answer
for `c1` under R-b, and that version also contained one file with an unresolved import. A
clean four-file recombination (`scratchpad/phantom/ordercheck/`) does not reproduce the
difference, and the earlier files no longer exist, so the cause is unresolved. **Keep
paired baseline tests one program per case** until it is.

Diagnostic counts, final switch set:

| case | what it pins | base | R-a | R-b | R-c | condskip |
|---|---|---|---|---|---|---|
| `c1-this` | optional member whose type mentions `this` | 2 | 1 | 1 | 2 | 1 |
| `c2-unwritten` | optional member never written | 2 | 1 | 2 | 2 | 1 |
| `c3-written` | same shape, one object literal writes the key | 1 | 1 | 1 | 1 | 0 |
| `c4-required` | same shape, every member required | 1 | 1 | 1 | 1 | 0 |
| `c5-dts` | the phantom member is declared in a `.d.ts` | 1 | 1 | 1 | 1 | 1 |
| `c6-static` | class with a phantom static | 1 | 1 | 1 | 1 | 1 |
| `c7-sym` | computed `unique symbol` key | 2 | 1 | 2 | 1 | 1 |
| `c8-witness` | the unsound program of §3 | 1 | **0** | **0** | **0** | **0** |

Each case is a generic type whose widening assignment `sup = sub` succeeds only when the
member stops witnessing variance. `c3` and `c4` are the negative controls and hold. `c5`
holds because `synvar` does not read declaration files while `synvardts` is off. `c6` holds
because `walkMember` already returns on a static.

---

## 7. Cost

R-a's pre-pass, measured directly on stderr, one instance per checker:

| project | source files walked | keys collected | pre-pass |
|---|---|---|---|
| Effect | 493 | 3,135 | 47 to 67 ms |
| hono | 187 | 507 | 4.7 to 6.5 ms |

tsgo runs four checkers, so Effect pays the pass four times, in parallel: about 50 ms of
wall clock on a 2.8 s run, near 2 percent. That is affordable. It is not the reason to
reject the rule.

R-b costs one AST walk of one type node per optional property; R-c one
`checkComputedPropertyName` per computed optional property. Both are free at this scale.

A **precise** R-a, the only version worth 674 diagnostics, costs more than all of this. It
needs the property symbol behind every write target, which for an object-literal key means
the literal's contextual type. That is a checker query issued from inside variance
measurement, so it needs a re-entrancy guard that answers "written" conservatively, and the
guard's answer then depends on query order. This spike did not build it.

---

## 8. Recommendation

**Adopt none of R-a, R-b or R-c. Adopt `synvarcondskip`.**

Rule text: *a conditional type's check clause and extends clause are classification
positions, not value-flow positions; a type parameter occurring only there is not
witnessed.* This is plan §F.4's own position, and the switch exists already.

| | R-a (text-keyed) | R-a (precise) | R-b | R-c | `synvarcondskip` |
|---|---|---|---|---|---|
| Effect relief | 4 | 674 | 0 | 0 | **1,364** |
| unique relief over condskip | 0 | 0 | 0 | 0 | — |
| regression on 4 projects | none | not built | none | none | none |
| accepts the §3 witness | yes | yes | yes | yes | yes |
| cost | program-wide AST pass | AST pass plus contextual-type queries | one node walk | one checker query | one branch |

`synvarcondskip` is not sound either: it accepts the same witness, and it accepts `c3` and
`c4`, which the phantom rules correctly reject. That is a real widening and the plan owes
it an acceptance case. But it is one branch in `walkType`, it needs no program-wide state,
and it removes every diagnostic the phantom family removes plus 692 more. A rule that costs
a program-wide pre-pass, is unsound against the same witness, and removes a strict subset
of what a one-branch rule removes has no case.

If the eventual position is that a conditional type's check clause must stay invariant,
then the `XUnify` cost is the price of that position on Effect, and the phantom rules do
not reduce it. The remaining lever measured here is `vfvar` (synvar consulted only at
value-flow sites), which takes Effect from 2,698 to **1,337** on its own. That belongs to
the sixth-relation design, not to this spike.

---

## 9. The diff

Against `scratchpad/reach/tsc`. Three changed lines in existing files, plus one new file.

```diff
--- reach/tsc/internal/checker/checker.go
+++ phantom/tsc/internal/checker/checker.go
@@ -800,6 +800,7 @@
  synvarProv    map[*ast.Symbol][]VarianceFlags
  synvarDone    map[*ast.Symbol]bool
  synvarDirty   bool
+ synvarWritten map[string]bool

--- reach/tsc/internal/checker/synvar.go
+++ phantom/tsc/internal/checker/synvar.go
@@ -370,6 +370,11 @@ func (w *synvarWalker) walkMember(m *ast.Node, p synPolarity) {
  if mods&ast.ModifierFlagsStatic != 0 {
    return
  }
+ if w.c.synvarPhantomSkip(m) {
+   // A phantom optional member carries no value at runtime, so it witnesses no
+   // variance (synvarphantom.go).
+   return
+ }
  switch m.Kind {
@@ -697,23 +702,7 @@
 func (w *synvarWalker) mentionsThis(n *ast.Node) bool {
-  ... 16 lines, moved verbatim to synvarphantom.go as synvarMentionsThis ...
+  return synvarMentionsThis(n)
 }
```

New file `phantom/tsc/internal/checker/synvarphantom.go`, 280 lines: `synvarPhantomSkip`,
`synvarWrittenKeys`, `synvarCollectWrites`, `synvarNameKey`, `synvarExprKey`,
`synvarUniqueSymbolName`, `synvarMentionsThis`, and the scratch-only instruments
`SOUND_PHANTOM_DEBUG` and `SOUND_PHANTOM_FORCE`.

---

## 10. Confidence and unknowns

1. **Measured and certain.** Every count in §4, §5 and §6 comes from a run of the binary in
   this tree, with the switches-off parity check passing on all five projects. The
   dominance result in §4 is a set comparison on diagnostic keys, not an inference from
   totals.
2. **Not built.** The precise, symbol-keyed R-a. Its 674 is a probe
   (`SOUND_PHANTOM_FORCE`), showing what a perfect write test would recover, not what it
   would cost. The probe cannot overstate the relief: forgetting a key can only widen.
3. **Not measured.** `synvarcondskip` against the full corpus of earlier ledgers. This
   spike ran it on five projects only. Recommending it needs the wider run and an
   acceptance case for `c3`/`c4`, which it accepts and the phantom rules reject.
4. **One unexplained observation.** §6 records that `c1` answered differently under R-b
   when eight cases shared one program, and that a clean recombination does not reproduce
   it. The suspect is a comparison cached while `synvar`'s fixed point was still
   provisional and reported later under `SOUND_OFF=recheckfailures`, but the original
   files are gone and the cause is **not established**. If it is real, `synvar`'s answer
   can depend on what else is in the program, which is worth its own probe.
5. **Effect only.** The phantom pattern was measured on Effect. fp-ts's `_URI` / `_A` and
   Effect's `Variance<A, E, R>` under `[TypeId]` were not compiled here, so the rules'
   behaviour on those is argued, not measured.

---

## 11. R-d: Unmeasurable with a structural fallback

Asked after §0 to §10 were written, and measured on the same binary and corpora. Two new
switches in `internal/checker/soundcondvar.go`, plus three ablations. Switches-off parity
with `scratchpad/reach/tsgo-r5` was re-verified after the patch: **byte-identical on Effect
and on all four regression projects.**

| switch | what it does |
|---|---|
| `synvarcondunmeas` | **R-d.** A conditional type's check or extends clause records an occurrence that marks the parameter `Unmeasurable`. The mask keeps whatever other occurrences gave it, and rises from `Independent` to `Bivariant` when there is none. |
| `synvarcondbiv` | **R-d'.** The same occurrence only lifts the mask to `Bivariant`, with no flag. |
| `condnolift` | ablation: leave an otherwise unwitnessed parameter `Independent`. |
| `condpropagate` | extension: `synCompose` propagates the occurrence instead of collapsing a referenced `AllowsStructuralFallback` variance to invariant. |
| `condmapped` | extension: a generic mapped type's non-`keyof` constraint records the same occurrence. |

The `Independent`-to-`Bivariant` lift is not optional. `typeArgumentsRelatedTo` skips an
`Independent` argument before it reads the flag, so without the lift the occurrence
vanishes and R-d degenerates into `synvarcondskip`. `Bivariant` is also the mask the marker
probe reports for the declarations this rule exists for.

### 11.1 One control changes the reading of §3 and §6

**Plain `tsgo`, sound mode off entirely, on the eight unit cases:**

| case | c1 | c2 | c3 | c4 | c5 | c6 | c7 | c8 |
|---|---|---|---|---|---|---|---|---|
| plain `tsgo`, no `--sound` | 1 | 1 | **0** | **0** | 1 | 1 | 1 | **0** |
| `synvarcondskip` | 1 | 1 | **0** | **0** | 1 | 1 | 1 | **0** |
| base (final switch set) | 2 | 2 | 1 | 1 | 1 | 1 | 2 | 1 |
| R-d | 2 | 2 | 1 | 1 | 1 | 1 | 2 | 1 |

**TypeScript accepts `c3`, `c4` and the `c8` witness.** `synvarcondskip` reproduces plain
TypeScript exactly on all eight cases; so does `synvarcondbiv`. The three rejections
charged against `synvarcondskip` are therefore not diagnostics it loses against TypeScript;
they are extra strictness that only the syntactic reader has, and that only its
*definite* invariant answer produces. Any rule whose goal is to align the syntactic reader
with TypeScript's own semantics must give them up. R-d keeps them, so R-d is not an
alignment with TypeScript; it is a third, stricter semantics.

### 11.2 What TypeScript's probe actually reports

Measured, not argued. The reliability flags are set in exactly one place, the marker
workers `reportUnreliableWorker` and `reportUnmeasurableWorker` (`checker.go:1173`,
`checker.go:1180`), reached from three mapper uses:

| site | mapper | condition |
|---|---|---|
| `relater.go:4368` generic mapped-type constraint | `reportUnmeasurableMapper` | the mapped type strips optionality (`-?`) |
| `relater.go:4368` generic mapped-type constraint | `reportUnreliableMapper` | otherwise |
| `relater.go:3863` template literal against template literal | `reportUnreliableMapper` | always |
| `relater.go:1696` a signature's non-array rest type | `reportUnreliableMapper` | always |

**A conditional type sets neither flag.** On Effect, of 566 probe-measured symbols, 1
carries `(unmeasurable)` and 68 carry `(unreliable)`. The probe measures `EffectUnify`,
`ChannelUnify`, `OptionUnify` and `StreamUnify` as plain `[bivariant]`: it resolves the
conditional with the markers and commits to an answer. R-d's premise, that R-d reproduces
what the probe does for conditional types, is **not correct for tsgo**. R-d's mask does
match the probe (`[bivariant]`); its flag is an addition.

### 11.3 Survey of every invariant position in the walk

Line numbers are in `scratchpad/phantom/tsc/internal/checker/synvar.go`.

| # | position | line | does the probe flag it? | verdict |
|---|---|---|---|---|
| 1 | conditional check / extends clause | 589 | no; it resolves and commits (`[bivariant]`) | R-d marks Unmeasurable. Measured below. |
| 2 | mutable array element | 531 | no; `Array<T>` is covariant, so the occurrence is covariant | **keep Invariant.** Sound mode's own rule, not a measurement artefact. |
| 3 | mutable tuple element | 535 | no | **keep Invariant.** Same rule. |
| 4 | mutable property, `synvarprop` | 384 | no; covariant | **keep Invariant.** Increment 2's own rule. |
| 5 | index-signature key type | 441 | no | **keep Invariant.** The key type is part of the index info the relater compares; nothing flags it. |
| 6 | indexed access `T[K]`, index position | 581 | no; the probe resolves the access | **keep Invariant.** |
| 7 | mapped-type constraint, non-`keyof` | 608 | **yes**: Unreliable, or Unmeasurable for `-?` | should follow the probe. Measured as `condmapped`. |
| 8 | mapped-type `as` clause (`NameType`) | 618 | no | **keep Invariant.** |
| 9 | type predicate `x is T` | 623 | no | **keep Invariant.** |
| 10 | property with no type annotation | 408 | n/a, no syntax to read | **keep Invariant.** Conservative fallback. |
| 11 | parameter property with no annotation | 461 | n/a | **keep Invariant.** |
| 12 | reference whose generic has unknown variance | 646 | n/a | **keep Invariant.** Conservative default. |
| 13 | `synCompose` through a flagged variance | 71 | **yes**, by construction: the referenced variance already carries the flag | should propagate, not collapse. Measured as `condpropagate`. |
| 14 | template literal placeholder | 617 | **yes**: Unreliable | synvar is **looser** than the probe here: it walks the placeholder at the ambient polarity and records an ordinary occurrence. Not changed by R-d; worth its own probe. |
| 15 | signature rest parameter | 494 | **yes**: Unreliable | synvar is **looser**: an ordinary contravariant occurrence. Not changed by R-d. |

Rows 14 and 15 are the survey's own finding: two positions where the syntactic reader is
less careful than the probe, in the direction that accepts more.

### 11.4 Effect

| variant | diagnostics | removed | added | TS2636 | Unify/iterator blocks |
|---|---|---|---|---|---|
| base | 2,698 | — | — | 60 | 102 |
| **R-d `synvarcondunmeas`** | **2,021** | 679 | 2 | 38 | 62 |
| R-d + `condmapped` | 2,021 | 679 | 2 | 38 | 62 |
| R-d + `condpropagate` | 1,496 | 1,244 | **42** | 20 | 24 |
| R-d − lift (`condnolift`) | 1,340 | 1,360 | 2 | 20 | 24 |
| R-d' `synvarcondbiv` | 1,339 | 1,361 | 2 | 20 | 24 |
| `synvarcondskip` | 1,334 | 1,366 | 2 | 16 | 21 |
| `synvar` off | 1,331 | 1,370 | 3 | 16 | 21 |

`condmapped` is diagnostic-identical to R-d on Effect: Effect's mapped-type constraints are
all bare `keyof`, which the walk already skips.

**Prediction (3) is half confirmed.** The annotation check does fall through to the
structural comparison and 22 of the 44 `synvar`-added TS2636 clear. 22 remain, including
`Effect.ts(117)` itself. They are not conditional-type failures. Comparing R-d's variance
table against the probe's, symbol by symbol on Effect: **170 of 566 symbols still
disagree.** `EffectUnify` is now `[bivariant] (unmeasurable)` against the probe's
`[bivariant]`, which is the intended alignment, but 9 symbols read `out` in the probe and
`in out` under R-d, and 13 read `[bivariant]` against `in out`. `EffectIterator<T>` is the
named example: probe `out`, R-d `in out`. Those come from method contravariance and the
other invariant positions of §11.3, not from conditional types.

### 11.5 Regression

| project | base | R-d | R-d + `condmapped` | R-d' `condbiv` | R-d − lift | `condskip` |
|---|---|---|---|---|---|---|
| zod | 115 | 115 | 115 | 115 | 115 | 115 |
| **hono** | **82** | **99** | **99** | 77 | 77 | 77 |
| commander | 2 | 2 | 2 | 2 | 2 | 2 |
| preact | 486 | 486 | 486 | 486 | 486 | 486 |

**R-d fails condition (4).** On hono it removes 3 keys and adds **20**, across
`compose.ts`, `hono-base.ts`, four middleware and three adapters. The shape is always the
same:

```
src/compose.ts(55,38): error TS2345: Argument of type 'Context<any, any, {}>'
  is not assignable to parameter of type 'Context<E, any, {}>'.
```

The mechanism is the `Independent`-to-`Bivariant` lift. A parameter that was skipped
outright now reaches the `Unmeasurable` arm of `typeArgumentsRelatedTo`, which tries
identity, fails on `any` against `E`, and hands the pair to a structural walk that the
sound gates then reject. The `condnolift` ablation confirms it exactly: without the lift,
hono returns to 77 with no additions and Effect falls to 1,340 — and `c3`, `c4` and `c8`
are accepted again. **The mechanism that keeps the three strictness cases is the same
mechanism that adds the 20 hono diagnostics.** They cannot be separated.

`condpropagate` is rejected on three independent grounds. It accepts `c3`, `c4` and `c8`,
so it gives up everything R-d was for. It adds 42 diagnostics on Effect against R-d's 2.
And **it makes zod hang**: killed at 600 s on the first run and at 150 s on the repeat,
against 0.35 s for plain R-d on the same host in the same minute. Its hono count is 103
(+29, −8). A capacity failure on zod is the same shape the earlier ledgers record for the
probe-based measurement under invariant arrays, and it is decisive on its own.

| project | base | R-d + `condpropagate` |
|---|---|---|
| zod | 115 | **killed at the timeout, twice** |
| hono | 82 | 103 |
| commander | 2 | 2 |
| preact | 486 | 486 |

### 11.6 Timing

Median of nine, three independent sets of three, fresh buildinfo per run.

| project | base | R-d | `synvarcondskip` |
|---|---|---|---|
| Effect | 2.93 s (2.35 to 3.24) | 2.55 s (2.09 to 2.96) | 2.82 s (2.45 to 3.37) |
| zod | 0.17 s (0.16 to 0.50) | 0.20 s (0.15 to 0.35) | 0.20 s (0.16 to 0.44) |

**The structural fallback costs nothing measurable.** R-d is not slower than base on
either project; on Effect its median is lower, which is consistent with it producing 679
fewer diagnostics, each of which costs type-to-string elaboration. The ranges overlap
heavily and the host was heavily loaded during these runs, so the honest claim is the
negative one: no fallback penalty is visible at this scale.

### 11.7 Verdict

**R-d does not win, and §0 stands.** It is the only variant that keeps `c3`, `c4` and `c8`
rejected while recovering a large part of Effect's cost, and it is free. But:

1. It regresses hono by 20 diagnostics, and the regression is inseparable from the property
   that makes it attractive.
2. Its stated premise is wrong for tsgo. The probe does not report Unmeasurable for
   conditional types; it commits to `[bivariant]`.
3. The strictness it preserves is strictness TypeScript does not have. Plain `tsgo` accepts
   `c3`, `c4` and the `c8` witness, and `synvarcondskip` reproduces plain TypeScript on all
   eight cases.

`synvarcondskip` stays the recommendation, with its justification strengthened rather than
weakened: it is not "the unsound option", it is the option that makes the syntactic reader
agree with the compiler it is replacing.

**R-d becomes the right answer under one condition:** if sound mode decides it *wants* to
be stricter than TypeScript for a type parameter whose only occurrence is a conditional
type's check clause, and the project will pay hono's 20. That is a product decision about
how far sound mode may diverge from TypeScript, not a measurement question, and this spike
cannot settle it. If that decision is taken, R-d is the mechanism, `condnolift` must stay
off, and `condpropagate` must stay off, because it hangs zod.

Two items from the survey are worth their own work regardless of which rule wins: rows 14
and 15 of §11.3, where the syntactic reader is **looser** than the probe, and the 170
remaining table disagreements on Effect, which are where the last 690 diagnostics live.

### 11.8 One pre-existing crash found

Of the 646 stdout and stderr files recorded in this spike, 2 match the crash pattern, both
`SOUND_STATS=variances` runs. `SOUND_STATS=variances` crashes intermittently with
`fatal error: concurrent map writes`.
`varianceLog` is a plain map written from every checker goroutine. It fires on the base
switch set too (1 of 3 runs), so it is **not caused by R-d**; it is a defect in the debug
instrument only. No measurement run in this spike crashed.

### 11.9 The R-d diff

On top of §9, in the same tree. `internal/checker/synvar.go` gains a fourth polarity
`synUnmeas`, an `unmeas []bool` on the walker, one `record` arm, one `synCompose` arm, the
conditional-type switch above, the mapped-type constraint switch above, and one call to
`synvarApplyUnmeasurable` where the flags are assembled: **66 changed lines**. New file
`internal/checker/soundcondvar.go`, **47 lines**, holding `synvarApplyUnmeasurable` and the
rule's documentation. `checker.go` is unchanged by R-d.


---

## 12. Classifying R-d's cost

Same binary, same corpora, same switch set. Parity with `tsgo-r5` re-verified after every
patch in this section: byte-identical on Effect and on all four regression projects.

**Answer: almost all of R-d's cost is artefact, and it is now named and fixed.** With two
extra switches, R-d adds **nothing** to any regression project and still rejects `c3`, `c4`
and `c8`.

| | hono | Effect | zod | commander | preact | 8 unit cases |
|---|---|---|---|---|---|---|
| base | 82 | 2,698 | 115 | 2 | 486 | — |
| R-d alone | 99 (+20) | 2,021 | 115 | 2 | 486 | identical to base |
| **R-d + `condany` + `condtuple`** | **79 (−3, +0)** | **2,019 (−681, +2)** | **115** | **2** | **486** | **identical to base** |

### 12.1 Where TS2636 comes from

From the **structural marker comparison**, not from the table. `checkTypeParameterDeferred`
(`checker.go:2708`) builds two marker instantiations and calls `checkTypeAssignableTo`, and
`relater.go:4102` excludes marker types from the variance shortcut by construction. Every
one of the 60 TS2636 in the base run carries a full elaboration chain, which is the
structural walk's own output. **There is no "structure passes but the table still reports"
defect**; the lead's third hypothesis does not arise. The table still matters, because the
structural walk recurses into nested references that do consult it, and that is where all
22 failures live.

### 12.2 The 20 hono additions: one helper, one artefact

19 of the 20 are `Context<…>` argument mismatches with `any` on one side; the twentieth is
a constraint check of the same shape. None carries an elaboration.

**No sound gate produces them.** Ablating `methods`, `arrays`, `eopt`, `unionwrite`,
`asnever`, `spread` and `notuples` one at a time leaves all 20 in place. They are not
masked instances of an accepted gate.

**One symbol produces all 20.** A per-symbol instrument (`SOUND_COND_EXCLUDE`) makes R-d
inert for named declarations. Of the 27 hono helpers R-d flags, excluding `IsAny` alone
removes **all 20**; excluding any other single helper removes **none**.

```ts
// hono/src/utils/types.ts:114
export type IsAny<T> = boolean extends (T extends never ? true : false) ? true : false
```

| verdict | **false positive**, cause named |
|---|---|
| mechanism | `IsAny<T>` is genuinely non-monotone, so R-d marks `T` Unmeasurable. That is correct. The failure is what the relater then does: `typeArgumentsRelatedTo` (`relater.go:4290`) demands **identity** for an Unmeasurable parameter, and `compareTypesIdentical(any, E)` is false. |
| why it is an artefact | `any` relates to everything in the covariant, contravariant, invariant and bivariant branches. Only the Unmeasurable branch withholds that free pass, so a type argument that is already `any` turns an unmeasurable parameter into a hard rejection. |
| the rule that accepts it | `condany`: in the Unmeasurable branch, if either type argument is `any`, the arguments are related. Six lines in `relater.go`. It restores parity with the sibling branches and creates no hole the design does not already have, because sound mode's `any` policy lives in its own gates. |
| measured | hono 99 → **79**, zero additions, three removals. Effect unchanged at 2,021. All eight unit cases unchanged. |

Not the cause, checked and ruled out: the identity-depth cap (`SOUND_ARRID_DEPTH` 1, 4 and
16 all give 99), and the `identicalFast` decline hole, which does decide here.

### 12.3 The 22 Effect TS2636: a two-link cascade, both links false positives

Every one of the 22 has the same chain: `[Symbol.iterator]()` returns `EffectIterator<T>`
(or `OptionIterator`, `ResultIterator`), and the comparison then runs the **reversed** leg,
which means those iterator interfaces are read invariant where the probe reads them `out`.

```
EffectIterator<T extends Effect<any,any,any>> { next(...args): IteratorResult<T, Success<T>> }
Effect.Success<T>   = T extends Effect<infer _A, infer _E, infer _R> ? _A : never
Option.Value<T>     = [T] extends [Option<infer _A>] ? _A : never
Result.Success<T>   = [T] extends [Result<infer _A, infer _E>] ? _A : never
Request.Error<T>    = [T] extends [Request<infer _A, infer _E, infer _R>] ? _E : never
```

These are **projections**: they extract a type argument, and they are monotone in `T` for
every instantiation the constraint allows. Category (b), candidate false positive, and the
measurement confirms it. Two independent links break the chain:

| link | site | verdict | rule | clears |
|---|---|---|---|---|
| A | `synCompose` collapses a referenced `AllowsStructuralFallback` variance to invariant (`synvar.go:71`, survey row 13) | false positive: the flag the helper earned is thrown away one level up | `condpropagate`: propagate the occurrence instead of collapsing | 18 of 22 |
| B | a tuple element is forced invariant (`synvar.go:535`, survey row 3) even inside a conditional check clause, where `[T] extends [X]` is a non-distributivity wrapper and no value exists | false positive: there is no storage slot to write | `condtuple`: inside a check or extends clause the element keeps the incoming occurrence | 1 of 22, and it is what blocks link A for the three tuple-wrapped helpers |
| A+B | both | — | both | **22 of 22** |

**Link A cannot be taken.** `condpropagate` makes zod hang: killed at 600 s and again at
150 s, against 0.35 s for R-d on the same host, and `condany` does not rescue it. With the
full chain Effect would be 1,464, hono 78 and all 22 TS2636 gone; zod is unusable, so the
package stops at `condtuple`. The 21 that remain are **known cost with a named cause and a
blocked fix**, not accepted design cost.

Not category (a): none of the 22 elaborations names a self-typed method parameter, so
D-EFFECT-2 does not explain any of them.

### 12.4 The two Effect additions

| site | verdict |
|---|---|
| `McpServer.ts(161,3) TS2379` | **false positive, same cascade as §12.3 link A.** Absent in base, absent under `synvarcondskip`, absent with `synvar` off, and cleared by `condpropagate`. It goes when link A goes. |
| `HttpClient.ts(388,5) TS2322` | **not R-d's.** It is present with `synvar` off and under `synvarcondskip`, and absent only in the base configuration, where synvar's definite invariant answer suppressed it. `With<E1 \| Exclude<E, {_tag: …}>, …>` against `With<E1 \| ExcludeTag<E, …>, …>`: two deferred conditionals that expand alike but are not identical. R-d reveals a diagnostic the rest of the design already produces; it does not create one. |

### 12.5 What the package now is

`SOUND_EXP=…,synvarcondunmeas,condany,condtuple`. Three switches: R-d itself, the `any`
free pass in the Unmeasurable branch, and the conditional-clause tuple rule. `condnolift`
stays off, because the lift is what keeps `c3`, `c4` and `c8` rejected. `condpropagate`
stays off, because it hangs zod.

On the decision rule the lead set — sound mode may not import TypeScript's hole — this
package is now the best measured option: it is the only one that rejects all three witness
cases, it costs no regression on any project, and it recovers 681 of Effect's 1,367. The
residue is 690 diagnostics on Effect, of which 21 TS2636 are traced to link A and would go
if the zod blow-up under `condpropagate` were diagnosed and fixed. **That diagnosis is the
next piece of work, and it is the only thing between R-d and the `synvarcondskip` number.**

**Diff.** On top of §9 and §11.9: `synvar.go` 79 changed lines, `relater.go` 12,
`soundcondvar.go` 77 lines, `checker.go` one field (phantom only). Instruments that are not
part of the rule: `SOUND_COND_EXCLUDE` (per-symbol bisection), `SOUND_PHANTOM_DEBUG`,
`SOUND_PHANTOM_FORCE`. Of 796 recorded output files, 2 match the crash pattern, both the
pre-existing `SOUND_STATS=variances` map race of §11.8.


---

## 13. Port notes for D-CONDVAR

What the checker port must carry. Line numbers are in the scratch tree
`scratchpad/phantom/tsc`. The port is **switch-free**: every `soundExp(...)` guard below
becomes unconditional under `--sound`. `soundcondvar.go` is a scratch file; its two
functions belong next to the syntactic-variance walk. `SOUND_COND_EXCLUDE`,
`SOUND_PHANTOM_DEBUG` and `SOUND_PHANTOM_FORCE` are instruments and are **not** ported, nor
is anything from `synvarphantom.go`.

### 13.1 The three pieces

**P1. The occurrence.** `synvar.go:587` (conditional-type arm), with the new polarity at
`synvar.go:39`, its recording arm at `synvar.go:112` and its composition arm at
`synvar.go:58`.

```
polarity synUnmeas is a fourth occurrence kind, alongside co, contra and invariant.

walkType(ConditionalType n, p):
    walkType(n.checkType,   synUnmeas)     // was synInv
    walkType(n.extendsType, synUnmeas)     // was synInv
    walkType(n.trueType,  p)
    walkType(n.falseType, p)

record(i, synUnmeas):  unmeas[i] = true    // sets neither co nor contra

compose(synUnmeas, v):
    if v's mask is Independent: synSkip    // the position constrains nothing
    else:                       synUnmeas
negate(synUnmeas) = synUnmeas
```

**P2. The flag and the lift.** `soundcondvar.go:44`, called from `synvar.go:346` where the
flags are assembled, after the `in`/`out` modifier short-circuit.

```
applyUnmeasurable(v, unmeasurable):
    if not unmeasurable: return v
    if v's mask is Independent: v.mask = Bivariant   // REQUIRED, see below
    return v | Unmeasurable
```

The lift is not optional. `typeArgumentsRelatedTo` skips an `Independent` argument before
it reads the flag, so without it the occurrence vanishes and the rule degenerates into
`synvarcondskip`. `Bivariant` is also the mask TypeScript's marker probe reports for these
declarations. A parameter with an `in` or `out` annotation is never reached: the modifier
short-circuit returns first, exactly as `getVariancesWorker` does.

**P3a. `any` in the Unmeasurable branch.** `relater.go:4290`, inside
`typeArgumentsRelatedTo`.

```
if varianceFlags has Unmeasurable and (source arg is any or target arg is any):
    related = True                  // NEW: parity with the other four branches
else if varianceFlags has Unmeasurable:
    ... existing identity-or-false path, unchanged ...
```

`any` relates to everything in the covariant, contravariant, invariant and bivariant
branches. Only the Unmeasurable branch withheld it, because it asks
`compareTypesIdentical`, and `compareTypesIdentical(any, T)` is false. This restores
parity; it opens no hole the design does not already have, because sound mode's `any`
policy lives in its own gates.

**P3b. Tuple inside a check clause.** `soundcondvar.go:72`, called from the array arm
`synvar.go:533` and the tuple arm `synvar.go:537`.

```
elementPolarity(p):
    if p == synUnmeas: return (synUnmeas, storing=false)
    else:              return (synInv,    storing=true)
```

A mutable element is a storage slot in a value, so it is an invariant occurrence. Inside a
check or extends clause there is no value: `[T] extends [Box<infer X>] ? X : never` writes
the slot nowhere, it only defeats distribution. Effect writes three projection helpers in
exactly that shape.

### 13.2 Paired baseline tests

`scratchpad/phantom/cases/`, rebuilt by `cases/mk.sh`. **One program per case**: with all
eight in one program the answers moved once and the cause was never established (§11.9,
unknown 4). Under the adopted rule every case matches the base design exactly.

| case | expected under D-CONDVAR | what it pins |
|---|---|---|
| `c1-this` | `main.ts(13,1) TS2375`, `main.ts(14,1) TS2375` | an optional member whose type mentions `this` still witnesses |
| `c2-unwritten` | `main.ts(12,1) TS2375`, `main.ts(13,1) TS2375` | an optional member nothing writes still witnesses |
| `c3-written` | `main.ts(18,1) TS2375` | a written key keeps its occurrence; the conditional stays caught |
| `c4-required` | `main.ts(12,1) TS2322` | all-required shape unaffected |
| `c5-dts` | `main.ts(7,1) TS2322` | `synvar` does not read declaration files |
| `c6-static` | `main.ts(11,1) TS2322` | statics are already skipped |
| `c7-sym` | `main.ts(13,1) TS2375`, `main.ts(14,1) TS2375` | a `unique symbol` key still witnesses |
| `c8-witness` | `main.ts(19,9) TS2375` | the unsound program of §3 stays **rejected** |

`c3`, `c4` and `c8` are the three TypeScript accepts and sound mode must not. They are the
reason `synvarcondskip` and `condpropagate` are both out; any future change to the
conditional-type arm must keep all three failing. A ninth program,
`cases/h1-anyctx/main.ts`, reduces hono's `IsAny` shape but does **not** reproduce it and
is not a test; it is kept only as a record of a failed reduction.

### 13.3 Acceptance numbers

Final switch set plus the three pieces, fresh `--tsBuildInfoFile` per run.

| project | config | expected |
|---|---|---|
| Effect | `packages/effect/tsconfig.json` | **2,019** (base 2,698: −681, +2) |
| hono | `tsconfig.build.json` | **79** (base 82: −3, +0) |
| zod | `tsconfig.lib.json` | **115**, unchanged |
| commander | `tsconfig.ts.json` | **2**, unchanged |
| preact | `tsconfig.sound.json` | **486**, unchanged |

Also required: with the rule inert the compiler must be byte-identical to the design
without it, on all five projects. That check passed after every patch in §11 and §12.

Known residue, not acceptance failures: 21 of Effect's TS2636 remain, traced in §12.3 to
the `synCompose` collapse; the fix for them (`condpropagate`) hangs zod and is **not**
ported. The two Effect additions are classified in §12.4; one is the same cascade, the
other is a pre-existing diagnostic that the base configuration was masking.

---

## 14. The zod hang under the propagate link

Bounded follow-up to §12.3 link A. **Verdict: `condpropagate` is out in every form tested.**
Not ported; `condonelevel` below is not ported either.

### 14.1 Where the time goes

`timeout -s QUIT` with `GOTRACEBACK=all` after 40 s. One checker goroutine is runnable, 91
frames deep, and the stack is ordinary structural relation work:

```
isRelatedToEx -> recursiveTypeRelatedTo -> structuredTypeRelatedTo
  -> signaturesRelatedTo -> signatureRelatedTo -> compareSignaturesRelated
  -> GetNonNullableType -> getTypeFacts -> resolveStructuredTypeMembers
```

**No cycle, and nothing in the syntactic walk.** Propagating the flag makes many zod
generics carry `AllowsStructuralFallback`, which defeats the variance shortcut at every
comparison of those references, and each comparison becomes a full structural walk of
zod's deeply nested signature types. The cost is the loss of the shortcut that `synvar`
exists to provide.

### 14.2 Which declarations

Per-symbol bisection with `SOUND_COND_EXCLUDE` over the 26 zod helpers R-d flags: run with
the rule active on one symbol at a time, 25 s budget.

| symbol | alone | shape |
|---|---|---|
| `noUndefined<T> = T extends undefined ? never : T` | **hangs** | one line, **not recursive** |
| `allKeys<T> = T extends any ? keyof T : never` | **hangs** | one line, **not recursive** |
| `MakeReadonly<T>` | **hangs** | five-arm conditional chain, not recursive |
| `recursiveZodFormattedError<T>` | **hangs** | mutually recursive with `ZodFormattedError` |
| `FilterEnum<Values, ToExclude>` | 10.5 s, 1.76 GB | self-recursive, finishes |
| the other 21 | 1.3 to 4.1 s | — |

**Recursion is not the criterion.** Two of the four that hang are non-recursive one-liners,
and the one clearly self-recursive helper (`FilterEnum`) finishes. The lead's variant (b),
"propagate only when the referenced type is not recursive", is refuted by measurement.

The cost is also diffuse, not concentrated: excluding all four drivers still gives 11.6 s
and 114 diagnostics, and excluding five gives 1.97 s and 116, against a base of 0.16 s and
115.

Variant (c), caching the composed answer per (symbol, parameter), does not apply: the
composition is already computed once per symbol and cached in the variance table. The time
is spent in the relater afterwards.

### 14.3 Variant (a): one-level propagation, implemented and measured

`condonelevel`: the flag travels out of the declaration that read the conditional itself,
but a declaration that inherited it does not pass it on. Implemented with a per-parameter
"primary" bit recorded while walking a check or extends clause
(`synvar.go`, walker fields `unmeasPrim` and `condDepth`; map `Checker.synvarCondPrim`).

| project | adopted package | + `condpropagate,condonelevel` | base |
|---|---|---|---|
| zod | 115, 0.19 s | **114, 20.3 s and 23.2 s, 3.8 GB** | 115, 0.16 s |
| hono | 79, 0.54 s | 79, 7.9 s | 82, 0.4 s |
| Effect | 2,019, 2.37 s | 1,467, 2.2 s | 2,698, 2.0 s |

It converts the hang into a 130x slowdown, and **zod's count falls because the compiler
gives up**: two `TS2344` at `src/types.ts(3115,43)` are replaced by one `TS2589`, "type
instantiation is excessively deep and possibly infinite", at `src/types.ts(3115,3)`. A
capacity failure is not a pass.

### 14.4 What this costs and what would unlock it

The propagate link is worth about **550 diagnostics on Effect** (2,019 down to 1,467 or
1,464) and the 21 remaining TS2636 of §12.3. Nothing in this follow-up buys them at an
acceptable price. Unlocking them needs work on the relater, not on the syntactic walk: the
`AllowsStructuralFallback` path has no work budget, so one flagged helper that is
referenced widely can turn every comparison in a library into a structural walk. A budget
there, in the shape of `SOUND_VARCAP` for variance measurement or `SOUND_INSTCAP` for
instantiation, is the piece that is missing. That is its own spike.

**Acceptance numbers re-verified on the final binary**, after every patch in §14: Effect
2,019, zod 115, hono 79, commander 2, preact 486, and the eight unit cases 2, 2, 1, 1, 1,
1, 2, 1 exactly as §13.2 requires.
