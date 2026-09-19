# 11 — Why the esbuild identity question answers False

`node.ts(12,7)` and `wasm.ts(33,7)` in `packages/esbuild-transpiler` print the
two `transform` types identically and still fail.

**Answer.** Two sound-mode defects, stacked. Neither is a fault in the identity
check; both hand it two types no program can hold. The types print the same
because the printer writes `TransformOptions` by bare name and elides
`Promise<...>` at its depth limit.

- **Cause 2**, which rejects this project: one generic mapped-type alias
  (`SameShape`) is declared twice, so signature inference binds the source's
  type parameter to the target's whole parameter type.
- **Cause 1**, latent here, active wherever `exactOptionalPropertyTypes` is off:
  sound mode scopes that flag by property origin, so one declaration yields `X`
  inside the trust boundary and `X | undefined` outside it.

Both reproduce on `tsc-w51`, the newest binary. W51's D-OPT-INV does not fix
Cause 1.

## 1. Method

Binaries `tsc-w48` and `tsc-w51`, fresh `--tsBuildInfoFile` per run,
`GOMEMLIMIT=16GiB`, package never edited. Work in
`scratchpad/classify-effect/esb/`, which holds the vendored `types.esbuild.ts`, a
byte-for-byte copy of esbuild 0.28.1's `main.d.ts` as `exact.ts`, and `repro.ts`,
reproducing the site in ten lines. The oracle throughout puts a type in a
writable property on both sides and assigns across.

## 2. Cause 2, the twin generic alias

`EsbuildLike.transform` is `typeof transform` from the vendored file; the value
is `typeof import("esbuild")`. Each file declares its own copy of

```ts
type SameShape<Out, In extends Out> = In & { [K in Exclude<keyof In, keyof Out>]: never }
```

Comparing the two generic signatures instantiates the source in the target's
context by inference. Inference matches the target's parameter
`SameShape_a<TransformOptions, T>` against the source's
`SameShape_b<TransformOptions, T_src>`, an intersection over `T_src`. It cannot
decompose the intersection, so it binds `T_src` to the whole parameter type. The
source return becomes `Promise<TransformResult<SameShape<TransformOptions, T>>>`
instead of `Promise<TransformResult<T>>`, and property invariance fires on
`TransformResult.mangleCache`, a deferred conditional over the type parameter.

Minimal reproduction, `esb/min/`: two files declaring `Same`, `Opts`, `Res` and
`transform`, and a third that assigns across.

| case | duplicated | sound | plain TypeScript |
|---|---|---|---|
| `all-shared` | nothing | passes | passes |
| `same-twin` | `Same` only | **fails** | passes |
| `opts-twin` | `Opts` only | passes | passes |
| `res-twin` | `Res` only | passes | passes |
| `all-twin` | all three | **fails** | passes |

Two further conditions, from the 12-case matrix in `probe5.ts`: the return type
must be a generic reference instantiated with the type parameter (`Res<T>`
fails, bare `T` passes), and the failing member must be writable. Optionality
and parameter count make no difference.

The mis-inference is TypeScript's own. Plain TypeScript makes the same
substitution, then relates the two deferred conditionals by assignability and
never complains. Sound mode turns that tolerated step into an identity demand.

## 3. Cause 1, exactOptionalPropertyTypes by origin

Increment C scopes the flag by property origin. A property declared inside the
sound boundary yields `X`; read from a `.d.ts` at the trust boundary it keeps
TypeScript's rule and yields `X | undefined`. Identity across the boundary can
then never hold for an optional property.

Measured on two byte-identical copies of `main.d.ts`, one as `.ts` inside the
boundary and one as the real `.d.ts`, over the 41 shared non-generic exports:

| flag | types failing identity |
|---|---|
| eOPT off | 22 of 41 |
| eOPT on | 1 of 41, `PluginBuild`, which is recursive |

Bisected in `members.ts`, the single failing member under eOPT off is
`TransformOptions.tsconfigRaw`; its two sides differ only by `| undefined` on
each of the 14 members of `compilerOptions`. hono-middleware sets eOPT through
`@tsconfig/strictest`, so the D-EOPT guard applies and Cause 1 does not reject
this project. It would reject any project that leaves the flag off.

## 4. Ruled out

**(a) Genuinely different types.** The vendored copy is stale: against esbuild
0.28.1 it lacks `CommonOptions.absPaths` and `TransformResult.mangleCache`, and
24 of 40 shared types differ textually. Real but incidental. A byte-for-byte
copy of `main.d.ts` is rejected the same way, and restoring both members left
the site failing.

**(b) Distinct type-parameter objects.** `compareSignaturesIdentical` maps the
source's type parameters onto the target's with `newTypeMapper` first
(`relater.go:2286`). `probe2.ts` case 2 and `probe4.ts` cases 2 to 5 pass,
including twin mapped-type aliases in a property position.

**(c) The depth-one bound declining.** A decline returns `decided = false` and
raises no diagnostic; `relater.go:4662` requires `decided`.

**Is the identity check itself defective?** No. In both causes it correctly
reports that two different types differ. Cause 2 feeds it an
inference-instantiated signature, an artifact of the comparison rather than a
type any value holds, so the rule invents a hazard no alias can witness. Cause 1
makes one declaration yield two property types depending on which side reads it.

## 5. Smallest fixes, not implemented

**Cause 2.** Suppress property invariance while the relater compares two
signatures whose type parameters were unified by inference rather than by the
plain mapper. One boolean on the `Relater`, set around
`instantiateSignatureInContextOf`, the same shape as `soundExplaining` at
`relater.go:2669`. The same declared types still meet the rule wherever a value
actually flows between them.

**Cause 1.** Before the identity question, strip `undefined` from both property
types when the target property is optional, and compare optionality separately.
D-OPT-INV covers `missing` against `undefined`, not this case.

## 6. Maintainer-side change

Measured on the standalone reproduction with `tsc-w51`, both eOPT settings:

| change | result |
|---|---|
| non-generic hand-written `transform` shape | still fails |
| `readonly transform`, `readonly initialize` on `EsbuildLike` | still fails |
| the above plus `readonly mangleCache`, `readonly legalComments` on the vendored `TransformResult` | **passes** |

Four `readonly` keywords clear both sites. The middleware only reads these
values, so `readonly` states the truth. Refreshing the vendored snapshot is
worth doing on its own merits but does not clear the diagnostic.

Artefacts in `scratchpad/classify-effect/esb/`: `repro.ts`, `repro-exact.ts`,
`fix2.ts`, the oracles, `probe2.ts` to `probe6.ts`, `min/`, `twin/`, `tsc/`,
`uni/`, and the generators.

## 7. Correction after W53 (parent, 2026-09-19 08:30)

Measured on the W53 tree (0484819f806) by impl-checker-2:

- The positional witness (D-GENSIG-WITNESS) fixes the shapes built for it: `min/same-twin`, `min/all-twin` and `esb/repro-exact.ts` (a byte-for-byte copy of esbuild 0.28.1's declarations) go from one diagnostic to zero, under both `exactOptionalPropertyTypes` settings.
- The two hono-middleware sites do NOT lift, and that is correct. The property rule asks its question through `compareTypesIdentical` (an identity relater, where the value-flow gate is off), so §2's inference path is never what answers there; identity rejects because the package's vendored `types.esbuild.ts` is a stale snapshot: no `CommonOptions.absPaths`, one of five `mangleCache` occurrences. The two `TransformOptions` fail identity on their own, and so do the two `TransformResult`, with no signature or mapped type involved.
- Therefore §4(a) is reversed: the staleness is the whole remaining cause, not incidental. §6's "refreshing the snapshot does not clear the site" was measured on W51; on W53 the exact copy passes, so refreshing the vendored types (or the four `readonly` keywords) clears both sites.
