# Soundness ledger 04: modules, ambient declarations, the standard library, runtime interop

Council member 4. Verified against `tsgo-sound` (Version 7.1.0-dev, the
`--sound` prototype with seven gates) and Node 22.22.3. Every "compiles
today" claim in this file was run. Probe sources:
`scratchpad/modules-runtime/` (53 single-file probes, 27 project probes in
`modules-runtime/proj/`), plus `run.sh`, `tc.sh`, `emit.sh`, `sweep.sh`.

---

## 1. Summary

1. The trust-boundary rule (§A) makes Phase 1 inert across this whole
   slice. Measured: of 64 probe files that compile clean under `--strict`,
   63 still compile clean under `--strict --sound`. The one change is the
   `as never` ban (TS100071), not a lib fix.
2. The reason is one line: `soundGateApplies` (`checker.go:14169`) returns
   false for any declaration in a `.d.ts` file. `lib.es5.d.ts` and
   `lib.dom.d.ts` are `.d.ts` files, so no gate reaches them.
3. TypeScript 7 already removed nine unsound options: `target: ES5`,
   `downlevelIteration`, `outFile`, `module: AMD/System/UMD`,
   `moduleResolution: Classic`, `moduleResolution: node10`, `baseUrl`,
   `esModuleInterop: false`, `allowSyntheticDefaultImports: false`
   (`compiler/program.go:952-1006`). Eight holes in the brief's list are
   already closed. Sound mode must not re-litigate them.
4. An additive `lib.sound.d.ts`, merged under `--sound`, works. Verified
   for ten signatures, including `JSON.parse`, `Body.json`,
   `Array.isArray`, `Array.prototype.sort`, `Object.values`/`entries`/
   `fromEntries`, `structuredClone`, the `Proxy` constructor and
   `Reflect.get`.
5. The merge only reaches return positions, and only where the added
   signature is at least as specific as the one it shadows. Merging a plain
   property is TS2717. Merging a callback parameter only widens. A general
   overload swallows the specific ones. Measured reach: 108
   return-position `any` sites of 2238 total in the bundled libs, about 5%.
6. So the overlay needs a second mechanism: a `--sound`-only replacement
   file that substitutes for the stock lib text, not a merge. This is the
   real cost of Phase 2 item 10, and v2 has not budgeted it.
7. Three new holes this slice found that no earlier study lists: tuple
   `sort` (M17), async return of a value with a `then` method (M23), and
   the enum reverse map (M40).
8. The worst single hole is the ambient `const enum` (M56). A lying `.d.ts`
   does not just misdescribe the runtime, it *dictates* the emitted value.
   `isolatedModules` already rejects it.
9. Module resolution has one structural hole: the `types` condition
   resolves independently of the runtime condition (M50). The ecosystem
   answer already exists (`arethetypeswrong`); sound mode should adopt it
   as a compiler check.
10. Counts: 70 rows. Fixable 33. Fixable with cost 13. Out of scope 9.
    Not a hole 15. Of the 9 out of scope, 4 are closed by TypeScript 7
    itself and 3 are `.d.ts` lies that no static rule can reach.

---

## 2. Ledger

Probe verdicts: **V** = verified (`--strict` exit 0 and a runtime error),
**V-static** = verified `--strict` exit 0, runtime consequence shown by a
shim or by the emitted output, **R** = `--strict` rejects it today, **N** =
not reproducible.

### 2.1 The trust boundary itself

| ID | Hole | Minimal program | Probe | Root cause | In v2? | Verdict |
|---|---|---|---|---|---|---|
| M1 | A `.d.ts` that lies. `getNumber(): number`, the JS returns a string. | `proj/src/a.ts` + `node_modules/liar/` | V: strict 0, sound 0, `TypeError: getNumber(...).toFixed is not a function` | Nothing static can fix it. §A calls it out of scope. | §A, §E4 | out of scope (report blame, not soundness) |
| M2 | Every §B-§G gate is inert against the lib and against every `@types` package. | 64 probes, `sweep.sh` | V: 63 of 64 unchanged under `--sound` | `soundGateApplies`: `c.sound && decl != nil && !...IsDeclarationFile` (`checker.go:14169`) | §A decision 1 (this *is* the rule) | fixable with cost (see §3.2 tiers) |
| M3 | Lib types relate by accident, not by declaration. `Array<T>` does not `extends Iterable<T>`; `Promise<T>` does not `extends PromiseLike<T>`. 1659 of 2708 bundled interfaces have no `extends`. | `grep` counts; consequence is M23 | V-static | `lib.es5.d.ts:1323,1548`; `lib.es2015.iterable.d.ts:74,244` add members by merging | no | fixable with cost |
| M4 | A library compiled with `--sound` emits a plain `.d.ts`. Consumers apply standard rules to it, so the producer's own guarantees are discarded at the boundary. | no probe: the marker does not exist | — | no marker in emit; no `exports` condition | no | fixable (see §3.2) |
| M5 | `skipLibCheck` hides a self-contradictory `.d.ts`. Two declarations of `a`, one `number` one `string`. | `proj/src/q-skiplibcheck.ts` | V-static: off → TS2717; on → exit 0 | `skipLibCheck` skips declaration-file checking wholesale | no | fixable |
| M6 | A triple-slash reference pulls in an ambient declaration with no verification and no import statement. | `proj/src/x-tripleslash.ts` | V-static: exit 0 | `/// <reference path=...>` is a file-level trust boundary with no record | no | fixable |
| M7 | `declare const` of a global that does not exist. | `declare const NEVER_DEFINED: {deep:{value:number}}` | V-static: exit 0 | ambient declaration, zero verification (F74) | §A, §E4 | out of scope (same class as M1) |
| M8 | A dependency's `declare global` augments `Array.prototype` for the whole program. | `proj/src/f-poison.ts` + `node_modules/poison/` | V: exit 0, `TypeError: [1,2].pluck is not a function` | transitive global augmentation is applied with no consent from the importer | §E4 rejects it; **not implemented** | fixable |
| M9 | A sound-mode module's own interface is augmented from elsewhere, adding a required property the producer never sets. | `proj/src/s-augment.ts` with an opaque producer | V-static: strict 0 **and sound 0** | Phase 2 item 12 not built | §E4 says reject | fixable |

### 2.2 Standard library: return-position holes

| ID | Hole | Minimal program | Probe | Root cause | In v2? | Verdict |
|---|---|---|---|---|---|---|
| M10 | `JSON.parse` returns `any`. | `const c: {port:number} = JSON.parse('{"port":"8080"}'); c.port.toFixed(0)` | V: `TypeError: cfg.port.toFixed is not a function` | `lib.es5.d.ts:1161` | §E6 row 1 | fixable |
| M11 | `Body.json()` returns `Promise<any>`. | `const d = await r.json(); return d.n.toFixed(2)` | V: `TypeError: d.n.toFixed is not a function` | `lib.dom.d.ts` `Body.json` | §E6 row 2 | fixable |
| M12 | `Object.assign`'s fourth overload returns `any`. | `Object.assign(target, src as any).a.toFixed(2)` | V: `TypeError` | `lib.es2015.core.d.ts:311` | §E6 row 7 | fixable |
| M13 | `Object.assign` ignores `readonly` and frozen targets. | `Object.assign(Object.freeze({port:1}) as Cfg, {port:2})` | V: `TypeError: Cannot assign to read only property 'port'` | `lib.es2015.core.d.ts:284`, `T extends {}` accepts a fully `readonly` T | no | fixable |
| M14 | `Object.fromEntries`'s second overload returns `any`. | `Object.fromEntries(pairs).anything.deep.deeper` | V: `TypeError: Cannot read properties of undefined` | `lib.es2019.object.d.ts:30` | no | fixable |
| M15 | `Object.values(o: {}): any[]` and `Object.entries(o: {}): [string, any][]`. A `{}` receiver does **not** reach these; `object` and any class instance do. | `const d: object = {label:"not a number"}; const n: number = Object.values(d)[0]; n.toFixed(2)` | V: `TypeError: n.toFixed is not a function` | `lib.es2017.object.d.ts:28,40`. The generic overload at `:22,34` absorbs `{}`, so only `object` and nominal receivers fall through. | §E6 row 4 (entries only) | fixable |
| M16 | `Array.isArray(arg: any): arg is any[]` narrows a `readonly T[]` to the **mutable** form and erases `T`. | `function g(x: readonly number[]){ if(Array.isArray(x)) x.push(3) }` on a frozen array | V: `TypeError: Cannot add property 2, object is not extensible` | `lib.es5.d.ts:1518` | §E6 row 5, but its proposed `arg is readonly unknown[]` also erases `T` | fixable |
| M17 | `Array.prototype.sort(): this` keeps a tuple's positional type after reordering. **New.** | `const t:[string,number]=["b",1]; const s:string=t.sort()[0]; s.toUpperCase()` | V: `TypeError: s.toUpperCase is not a function` | `lib.es5.d.ts:1393` | no | fixable |
| M18 | The `Function` interface types `apply`/`call`/`bind` as `any`. | `const fn: Function = f; fn("x", 1)` | V: `TypeError: b.repeat is not a function` | `lib.es5.d.ts:279,286,294` | §E6 row 6 (remove `Function`) | fixable |
| M19 | `new Function(...)` produces a `Function`. | `new Function("a","return a.toUpperCase()")` called with `42` | V: `TypeError` | `FunctionConstructor`, `lib.es5.d.ts:307` | F87 says reject | fixable |
| M20 | `Promise.then`/`catch` type the rejection as `any`. | `p.then(v=>..., e=>e.nope.deep)` | V: `TypeError: Cannot read properties of undefined (reading 'deep')` | `lib.es5.d.ts` ~1542, 1555, 1562 | §G4 `Promise<T,E>` | fixable with cost (riskiest item in v2) |
| M21 | `structuredClone<T = any>(value: T): T` claims `T` but drops the prototype. | `structuredClone(new C(1)).m()` | V: `TypeError: d.m is not a function` | `lib.dom.d.ts:41748`, `lib.webworker.d.ts:13855` | no | fixable |
| M22 | `new Proxy<T>(t, handler)` claims `T`; `ProxyHandler.get?` returns `any`. | `new Proxy<{a:number}>({a:1},{get(){return "x"}}).a.toFixed(2)` | V: `TypeError: p.a.toFixed is not a function` | `lib.es2015.proxy.d.ts:52,124` | no | fixable with cost |
| M23 | An async function whose declared return type has a `then` method. The runtime unwraps it; the type does not. **New.** | `interface Box{then(cb:(v:string)=>void):void; label:string}` / `async function get():Promise<Box>{return box}` | V: `TypeError: Cannot read properties of undefined (reading 'trim')` | `Awaited<T>` is not applied to a declared async return type; `PromiseLike` matches structurally (see M3) | no | fixable |
| M24 | `Reflect.get`'s false branch returns `any`, and ignores `noUncheckedIndexedAccess`. | `Reflect.get(o, k).toFixed(2)` with a non-literal `k` | V: `TypeError` | `lib.es2015.reflect.d.ts:70-74`, `P extends keyof T ? T[P] : any` | no | fixable |
| M25 | `IteratorResult<T, TReturn = any>` and `Iterator<T, TReturn = any, TNext = any>`. Reading `.value` after `done` gives `any`. | `while(!r.done){r=it.next()} return r.value.toUpperCase()` on a `Generator<number,number>` | V: `TypeError: r.value.toUpperCase is not a function` | `lib.es2015.iterable.d.ts:37,39` | no; `strictBuiltinIteratorReturn` covers only the builtin iterators | fixable |
| M26 | `Object.keys(o: object): string[]` is over-wide. | — | N: over-approximation, sound | `lib.es5.d.ts:262` | §E6 row 3 keeps it | not a hole (keep as is; #32321) |

### 2.3 Standard library: parameter, callback and environment holes

| ID | Hole | Minimal program | Probe | Root cause | In v2? | Verdict |
|---|---|---|---|---|---|---|
| M30 | `Map.forEach(cb, thisArg?: any)` accepts a callback with a declared `this` and no `thisArg`. `this` is `undefined`. | `m.forEach(function(this:{z:number},v,k){console.log(this.z)})` | V-static: exit 0, prints `undefined 1 a` | `lib.es2015.collection.d.ts:29,57,107,128` | no | fixable |
| M31 | A detached method reference loses `this`. | `const bare: ()=>number = obj.tick; bare()` → `NaN` | V-static: exit 0 | no `this`-parameter requirement (F86) | §A names it a permanent gap; §L Q7 | out of scope by decision (re-open, see §5 Q3) |
| M32 | `EventTarget.addEventListener`'s fallback string overload accepts any event name, including one that does not exist. | `el.addEventListener("notarealevent", e => ...)` | V-static: exit 0 | `lib.dom.d.ts` `EventTarget.addEventListener(type: string, ...)` | §5.3 item 11 of study 02 (event maps) | fixable with cost |
| M33 | `event.target` is `EventTarget | null`, so every handler casts. | `(e.target as HTMLInputElement).value.trim()` | V: `TypeError: Cannot read properties of undefined (reading 'trim')` | `lib.dom.d.ts` `Event.target` | §E6 row 8 (helper); study 02 §5.2 | fixable |
| M34 | `querySelector<T>`, `querySelectorAll<T>` and `closest<K>` infer `T` from the call site and never check it. | `root.querySelector<HTMLInputElement>(".k")!.value.trim()` | V: `TypeError` | `lib.dom.d.ts` `ParentNode.querySelector<E extends Element>` | §E6 row 8 | fixable |
| M35 | `Array.prototype.join(): string` throws on a symbol element. | `const a: unknown[] = [Symbol("x")]; a.join(",")` | V: `TypeError: Cannot convert a Symbol value to a string` | `lib.es5.d.ts` `Array.join`; no throws information | §G, not in §G6's first slice | fixable with cost (needs §G) |
| M36 | `Intl.NumberFormat(badLocale)` throws `RangeError`. | `new Intl.NumberFormat("not-a-locale-!!")` | V: `RangeError: Invalid language tag` | `lib.es5.d.ts` Intl; the `@throws` tag is prose | §G6 omits Intl | fixable with cost (needs §G) |
| M37 | `arguments` is typed `any`. | `function f(){return arguments[0].toUpperCase()}` called with `42` | V: `TypeError` | `IArguments.[index]: any`, `lib.es5.d.ts` | F87 says reject | fixable |
| M38 | `setTimeout` returns `number` under `lib.dom`, an object under Node. The chosen `lib` misdescribes the runtime. | `const n: number = setTimeout(()=>{},0); n.toFixed(2)` under Node | V: `TypeError: n.toFixed is not a function` | `--lib dom` is a claim about the host that nothing checks | no | fixable with cost |
| M39 | Node callbacks shaped `(err: Error \| null, data: T)`. On error, `data` is `undefined`, but the type says `T`. | `readFile("/nope",(_e,d)=>d.byteLength)` | V: `TypeError: Cannot read properties of undefined` | DefinitelyTyped's shape, not the compiler | §A (a `.d.ts` lie) | fixable with cost (lib/DT change) |
| M40 | The enum reverse map is typed `string`, but is `undefined` for a value outside the member set. **New.** | `enum Color{Red=1}; const c=n as Color; const s:string=Color[c]; s.toLowerCase()` | V: `TypeError: Cannot read properties of undefined` | the enum object's numeric index signature returns `string`; `noUncheckedIndexedAccess` does not apply | no (F51 covers the value, not the reverse read) | fixable |
| M41 | `globalThis` and `Window` have no index signature, so `globalThis.x` and `window[name]` are rejected. | `globalThis.myThing` | R: TS7017 | — | — | not a hole |
| M42 | `WeakRef.deref(): T \| undefined` is correct. | — | N | — | — | not a hole |
| M43 | `Number(x)`, `String(x)`, `["1","2","3"].map(parseInt)` return `NaN`. `NaN` is a `number`. | `["1","2","3"].map(parseInt)` → `[1,NaN,NaN]` | N: no type violation | — | — | not a hole (a correctness trap; lint, not types) |
| M44 | `Promise.all` over a tuple. | `Promise.all([Promise.resolve(1),Promise.resolve("x")] as [...])` | N: exit 0, correct at runtime | — | — | not a hole |
| M45 | `Promise` executor `resolve` with a thenable. | needs an explicit cast to reach | N without a cast | `resolve(value: T \| PromiseLike<T>)` is correct | — | not a hole (M23 is the reachable form) |
| M46 | Divergent getter and setter types. | `get w():number` with `set w(x:number\|string)` | N without a cast in the accessor body | F82 | — | not a hole |
| M47 | `Array.from` / `Function.prototype.apply` on an accidental `ArrayLike`. | `row as ArrayLike<string>` | R: TS2352 | — | — | not a hole |

### 2.4 Modules, ambient declarations, resolution

| ID | Hole | Minimal program | Probe | Root cause | In v2? | Verdict |
|---|---|---|---|---|---|---|
| M50 | The `types` condition in `exports` resolves independently of the runtime condition. One `.d.ts` covers two different runtime files. | `proj/node_modules/dualcond/` with `types: index.d.ts`, `import: esm.js`, `require: cjs.cjs` and different shapes | V: strict 0, `TypeError: v(...).toFixed is not a function` | type resolution is a separate pass from JS resolution (microsoft/TypeScript#50762) | no | fixable |
| M51 | `paths` maps a specifier to a `.d.ts` shim while the runtime resolves something else. | `paths: {"@impl": ["./shim/impl.d.ts"]}`, runtime loads `real/impl.js` | V-static: exit 0 | `paths` is a type-side remap with no runtime counterpart | no | fixable with cost |
| M52 | An out-of-date `@types/x` beside a package that ships no `types` field. | `node_modules/@types/dup` vs `node_modules/dup` | V-static: the package's own `types` wins; the risk is a package with no `types` | `@types` resolution has no version constraint against the package | no | fixable |
| M53 | A wildcard ambient module returns whatever shape the author wrote. | `declare module "*.css" { const c: {[k:string]:string}; export default c }` | V-static: exit 0; the bundler decides the real shape | wildcard ambient modules (F74) | §E4 counts it | fixable with cost |
| M54 | JSON modules under `resolveJsonModule` are typed mutable and shared. | `import data from "./data.json"; data.port = 9` | V-static: exit 0. Literal widening to `number` is sound. | the JSON module type is inferred mutable | no | fixable (mark `readonly`) |
| M55 | `allowJs` without `checkJs` trusts JSDoc types with no verification. | `/** @returns {number} */ function jsNumber(){return "not a number"}` | V: strict 0, `TypeError`. With `--checkJs` it is TS2322. | JSDoc in an unchecked `.js` file is an unrecorded trust boundary | no | fixable |
| M56 | An ambient `const enum` from a dependency **inlines the `.d.ts` value into the emit**. The dependency's own JS is never loaded. | `node_modules/cenum` declares `High = 2`, its JS exports `High: 20`. Emit: `const v = 2 /* Level.High */;` | V-static: exit 0, wrong value baked in. `--isolatedModules` → TS2748. | ambient `const enum` inlining | no | fixable |
| M57 | `export =` with `esModuleInterop` synthesises a default import against an unverified declaration. | `export = legacy` with a namespace merge; JS exports a different shape | V: `TypeError: legacy(...).trim is not a function` | interop shape is derived from the `.d.ts`, not from the JS | F78 restricts `export =` | out of scope (a form of M1) |
| M58 | A module namespace object is typed mutable. | `import * as ns from "./m.js"; const c: {n:number} = ns; c.n = 5` | V: strict 0; `TypeError: Cannot assign to read only property 'n' of object '[object Module]'` | the namespace type is not `readonly` | no | fixable |
| M59 | `export *` name conflict. | two modules each exporting `dup` | R: TS2308 | — | — | not a hole |
| M60 | Dynamic `import()` of an untyped package. | `await import("untyped")` | R: TS7016 under `noImplicitAny` | — | — | not a hole |
| M61 | `import type` erasure versus value use. | `import type {Shape} from "liar"` used only as a type | N: sound | — | — | not a hole |
| M62 | `import.meta` under CommonJS emit, and unknown members. | `import.meta.env` | R: TS1470, TS2339 | — | — | not a hole (but augmentable: see M8) |
| M63 | `process.env.X!` on a variable that is not set. | `const s: string = process.env.NOT_SET!; s.trim()` | V-static: exit 0 | the `!` operator | Phase 2 item 7 bans `!` | fixable (already covered) |
| M64 | `namespace` merged with a class, and interface merging. | `class Holder{}` + `namespace Holder{export const extra=2}` | N: sound; `--erasableSyntaxOnly` rejects it (TS1294) | — | Phase 2 item 12 | not a hole |

### 2.5 Emit and runtime semantics

| ID | Hole | Minimal program | Probe | Root cause | In v2? | Verdict |
|---|---|---|---|---|---|---|
| M70 | `target: ES5` breaking `class X extends Error` and the prototype chain. | `class MyError extends Error{}` + `instanceof` | N: **`target=ES5` was removed in TS7** (TS5108). The lowest target is `es2015`; the default is `es2025`. Emit keeps `class`. | `compiler/program.go:972` | study 05 §1.4 lists it | out of scope (closed by TS7) |
| M71 | `for...of` over a string or a Map silently iterating indices with `downlevelIteration` off. | `for (const c of "a😀b")` | N: **`downlevelIteration` was removed in TS7** (`program.go:1006`). Emit keeps `for...of`; output is `["a","😀","b"]`. | — | — | out of scope (closed by TS7) |
| M72 | `outFile`, `module: AMD/System/UMD`, `moduleResolution: Classic`, `moduleResolution: node10`, `baseUrl`, `esModuleInterop: false`, `allowSyntheticDefaultImports: false`, `alwaysStrict: false`. | — | N: all removed in TS7 (`program.go:964-998`) | — | — | out of scope (closed by TS7) |
| M73 | `useDefineForClassFields` and field-versus-accessor shadowing. | a derived field over a base accessor | R: TS2610 | — | — | not a hole |
| M74 | A legacy decorator replaces a member with a different type, invisibly. | `@replace m(): number` where the decorator returns `{value: () => "a string"}` | V: strict 0 with `--experimentalDecorators`, `TypeError: ... .toFixed is not a function` | a legacy decorator is checked only at its own signature (F70) | F70 needs extension | fixable (ban under `--sound`) |
| M75 | TC39 decorators. The replacement signature is checked. `addInitializer` still adds state the type does not show. | `ctx.addInitializer(function(){ (this as ...)["hidden"] = 1 })` | V-static: exit 0; the extra property is invisible | `ClassFieldDecoratorContext.addInitializer` | F71 | fixable with cost (low severity: extra state, not a wrong type) |
| M76 | `emitDecoratorMetadata`. | — | not probed (needs `reflect-metadata`) | metadata is emitted from types, so a type change silently changes runtime behaviour | no | out of scope (measure first) |
| M77 | A JSX `IntrinsicElements` index signature accepts any element name and any prop. | `<totally-made-up-element foo={1} bar="q" />` with `[k: string]: unknown` | V-static: exit 0 | the index signature in the JSX runtime's own `.d.ts` (React's included) | F72 says restrict | fixable with cost |
| M78 | JSX `key` on a component that declares no `key` prop. | `<Comp n={1} key="k" />` | R: TS2322 | — | — | not a hole |
| M79 | `enum` runtime object versus `const enum` emit. | see M56 for the verified part | V-static (M56 only) | ambient `const enum` inlining; a plain `enum`'s runtime object is faithful | Phase 2 item 13 | fixable (force `isolatedModules`; do **not** force `erasableSyntaxOnly`) |
| M80 | Import hoisting versus side-effect order; `export =` interop shape. | — | N for the type system: an ordering change does not violate a type | — | — | out of scope |

### 2.6 Cooperative fix and cost, per row

Preference order, as the brief sets it: (1) better inference, (2) a
`lib.d.ts` change, (3) existing syntax, (4) new opt-in syntax, (5) a
checker rule, (6) a ban with a replacement. The number in brackets is the
rung used. Frequency comes from study 02 §2 where it was measured, and is
marked *(est.)* otherwise.

| ID | Cooperative fix | What breaks, and how often |
|---|---|---|
| M2 | [5] Add a third `.d.ts` tier, `checked`, whose declarations do get gated (§3.2). Nothing else changes. | Nothing today. A library that opts in gates its own consumers. |
| M3 | [2] In Tier B, declare the relations: `interface Array<T> extends Iterable<T>`, `interface Promise<T> extends PromiseLike<T>`. Keeps structural typing; removes the accidental match. | Low. Any code relying on `Array<T>` *not* being `Iterable` under `--lib es5` only. *(est. rare)* |
| M4 | [3] `/// <sound />` in the emitted `.d.ts`, plus a `"sound"` condition in `exports`. | Nothing. Both are additive and ignored by older tools. |
| M5 | [5] `--sound` forces `skipLibCheck: false`. | Build time rises, and a contradictory `@types` package now fails the build. Common in large dependency trees. *(est. high on first adoption)* |
| M6 | [5] Record every `/// <reference path>` target in the manifest. No rejection. | Nothing. |
| M8 | [5] Reject a transitive `declare global` unless the importer names the package in a `soundGlobals` allow-list. | High. Global augmentation is idiomatic for test frameworks and polyfills. Every project with `@types/jest` or similar needs one allow-list entry. |
| M9 | [5] Phase 2 item 12 as already planned: reject augmentation of a sound-mode module's own declarations. | Medium. Common inside monorepos. |
| M10 | [2] `parse(...): unknown`. Tier A, verified. | 2.0 per 1000 lines in library code, 0.8 in application code (study 02 §2.3). Each site needs a decoder. |
| M11 | [2] `json(): Promise<unknown>`. Tier A, verified. | Same class as M10; every `fetch` call site. High in networked code. |
| M12 | [1] **Not a lib fix.** Verified: an overlay that restates all four `assign` overloads leaves the hole open, because the `any` enters through the inferred `U`, not through the `any` overload. §E1's `any` → `unknown` closes the source. §F3's `Spread<T,U>` is the lib half. | About 50 per 1000 files for `Object.assign` overall (study 03 §6.1). |
| M13 | [2] Constrain `Object.assign`'s target to reject a fully `readonly` T. **Tier B**: verified that an additive overlay cannot do this, because `readonly` does not affect assignability to `{}`. | Low. Assigning into a frozen object is a bug in every case found. |
| M14 | [2] `fromEntries(entries: Iterable<readonly unknown[]>): Readonly<Record<string, unknown>>`. Tier A, verified. | Low. `fromEntries` is rare; the precise overload already covers the common call. |
| M15 | [2] `values(o: {}): unknown[]`, `entries(o: {}): [string, unknown][]`. Tier A, verified. | Low-medium. The generic overloads are unchanged, so only `object` and class-instance receivers break. |
| M16 | [2] `isArray<T>(arg: readonly T[] \| unknown): arg is readonly T[]`. Tier A, verified. Keeps `T`, unlike §E6's `readonly unknown[]`. | Medium. Code that pushes to an array after `isArray` now needs the mutable form proved another way. |
| M17 | [2] `sort(compareFn?): T[]` instead of `: this`. Tier A, verified. | Medium *(est.)*. Every `tuple.sort()` loses its positional type. Chained `arr.sort().map(...)` still works. |
| M18 | [6] Remove `Function.apply/call/bind`; `CallableFunction` already provides the checked forms under `strictBindCallApply`, which `--sound` forces on. | Medium. Legacy code and some `.d.ts` files. 14 `Function` uses in `lib.es5.d.ts` alone (study 02 §2.1). |
| M19 | [5] A checker rule rejecting `Function(...)` and `new Function(...)` in sound-mode source. **Not a lib fix**: verified that an overlay returning `never` changes nothing, because `never` is assignable to every cast target. Replacement: none; a string-compiled function has no sound type. | Low. Already rare and already linted against. |
| M26 | [2] Keep `string[]`. No change. Hejlsberg's reasoning in #32321 stands: a precise `(keyof T)[]` is unsound under structural typing. | Nothing. |
| M20 | [2] `Promise<T, E = unknown>` (§G4), behind its own toggle. | High. The most-used generic in the language. This is why §G4 gives it a separate toggle. |
| M21 | [2] `structuredClone<T>(value: T): unknown`. Tier A, verified. | Low-medium *(est.)*. Every call site needs a decoder or a plain-object type argument. |
| M22 | [2] `ProxyConstructor.new` returns `unknown` (Tier A, verified) and `ProxyHandler` traps return `unknown` (Tier B). | Medium. Proxy-based libraries (observable stores, ORMs) lose their claimed return type and need a decoder or a cast at the boundary. |
| M23 | [1] Apply `Awaited<T>` to a declared async return type, and reject a declared `Promise<T>` where `T` has a callable `then`. Better inference, not a lib change. | Low. A type with a `then` method that is not a promise is rare and always a bug. |
| M24 | [2] `Reflect.get`'s false branch returns `unknown`. Tier A, verified. | Low. `Reflect.get` with a non-literal key is rare. |
| M25 | [2] `Iterator<T, TReturn = unknown, TNext = unknown>` and `IteratorResult<T, TReturn = unknown>`. Tier B, because these are type-parameter defaults. | Medium. Any hand-written iterator that reads `.value` after `done`. Generators are unaffected, because their return type is declared. |
| M30 | [2] `forEach`'s `thisArg` typed `void` when the callback declares no `this`, and required when it does. Tier B. | Low. Passing a `this`-using function to `forEach` without a `thisArg` is always a bug. |
| M31 | [5] Require a `this` parameter on any non-arrow function that reads `this`; reject passing a bare method reference. | High. §L Q7 defers it for exactly this reason. Unmeasured. |
| M32 | [2] Remove `addEventListener`'s open `type: string` overload, so every target resolves through its own event map; add the missing gesture events. Tier B. | High. Every non-standard or vendor event needs a `declare global` event-map entry. Ten of Excalidraw's `as any` uses are this one gap (study 02 §2.3). |
| M33 | [2] Type `Event.target` from the listener's own target where the DOM guarantees it; keep `EventTarget \| null` elsewhere. Tier B. | Medium. Removes one of the two most common DOM casts. |
| M34 | [2] Remove the unchecked type parameters; add `queryAs<T>(selector, ctor)` which runs `instanceof`. Tier A for the helper, Tier B for the removal. | High. `querySelector<T>` and `getElementById(...) as T` are everywhere in DOM code. This is the other most common DOM cast. |
| M35 | [2] `throws TypeError` on `Array.join`, extending §G6. | Low, and only once §G lands. |
| M36 | [2] `throws RangeError` on the `Intl` constructors, extending §G6. | Low, same condition. |
| M37 | [6] Reject `arguments` in sound-mode source. Replacement: rest parameters, which already exist. | Low. Mostly replaced already (F87). |
| M38 | [2] An opaque `TimerHandle` return type, so neither `number` nor an object is assumed. Tier B. | Medium. Code that stores a timer id as `number` needs the opaque type instead. Common in both browser and Node code. |
| M39 | [2] Declare the callback as a discriminated pair: `(err: Error, data?: undefined) \| (err: null, data: T)`. A DefinitelyTyped change, not a compiler change. | High in Node code, and outside this project's control. The `wrapped` adapter tier is the realistic answer. |
| M40 | [1] Type the enum's numeric index signature as `string \| undefined`. Better inference over the enum object; no syntax change. | Medium *(est.)*. Every `Enum[value]` reverse lookup needs a check. |
| M50 | [5] Resolve twice, once with the `types` condition and once with the runtime condition, and compare. `arethetypeswrong`'s algorithm inside the compiler. | Medium. Fires on a real dependency bug the consumer cannot fix, so it needs to be a manifest flag first and an error later (see §5 Q8). |
| M51 | [5] Reject a `paths` target that is a `.d.ts` with no sibling implementation, unless marked `wrapped`. | Low. The shim pattern is deliberate and rare, and the `wrapped` tier accepts it. |
| M52 | [5] Require the major version of `@types/x` to match `x`, when `x` ships no `types` field. | Low-medium. Version skew is common but the fix is a dependency bump. |
| M53 | [5] Manifest entry plus a warning when a wildcard module's declared shape uses an index signature. | Low. Every bundler project has a few, and they stay legal. |
| M54 | [2] Type a JSON module `readonly`, deeply. | Low. Writing to an imported JSON module is always a bug. |
| M55 | [5] `--sound` forces `checkJs` when `allowJs` is on. One line of option forcing, verified. | High for any project with `.js` files. Every JSDoc lie becomes an error at once. |
| M56 | [5] `--sound` forces `isolatedModules` on, verified. Replacement: a plain `enum`, or a `const` object with `as const`. | Medium. Ambient `const enum` is rare but concentrated in a few older packages. |
| M58 | [1] Type a module namespace object deeply `readonly`. Better inference; no lib change. | Low. Writing through a namespace object is always a bug. |
| M63 | [6] Already covered: Phase 2 item 7 bans `!` and adds `assertDefined`. | 1.9 per 1000 lines in application code, 29.8 in tests (study 02 §2.2-2.3). |
| M74 | [6] Reject legacy decorators under `--sound`. Replacement: TC39 decorators, which are signature-checked (M75, verified). | High for Angular-style dependency injection and some ORMs. See §5 Q9. |
| M75 | [5] Record `addInitializer` use in the manifest. No rejection; the state it adds is extra, not wrong-typed. | Nothing. |
| M77 | [4] Remove the `IntrinsicElements` index signature; add per-element opt-in through ordinary module augmentation. | High. Every web-component user needs one line per element. See §5 Q6. |
| M79 | [5] `--sound` forces `isolatedModules`, which closes M56, the only verified unsoundness here. **Do not force `erasableSyntaxOnly`**: it rejects every `enum` (TS1294, verified), which contradicts §B row 19's bitflag carve-out. Offer it as a separate, optional setting. | Forcing `isolatedModules`: medium, and only for ambient `const enum` users. Forcing `erasableSyntaxOnly` would be high, because every `enum` and every value-producing `namespace` would need rewriting. |

---

## 3. Fix designs

### 3.1 The sound lib overlay

**What works, measured.** An additive declaration file merged into the
program under `--sound` does change the meaning of a lib call, because
declaration merging puts a later file's members first in overload
resolution. Verified with `ov-lib.d.ts` and `ov2-lib.d.ts`:

| Overlay declaration | Effect, verified |
|---|---|
| `interface JSON { parse(...): unknown }` | `const bad: number = JSON.parse("1")` becomes TS2322. Baseline: exit 0. |
| `interface Body { json(): Promise<unknown> }` | `(await r.json()).n.toFixed(2)` becomes TS18046. Baseline: exit 0. |
| `interface ObjectConstructor { fromEntries(entries: Iterable<readonly unknown[]>): Readonly<Record<string, unknown>> }` | `Object.fromEntries(pairs).anything.deep` becomes TS18046. Baseline: exit 0. |
| `interface ObjectConstructor { values(o: {}): unknown[]; entries(o: {}): [string, unknown][] }` | `const n: number = Object.values(d)[0]` on an `object` receiver becomes TS2322. Baseline: exit 0. |
| `declare namespace Reflect { function get<T extends object, P extends PropertyKey>(target: T, propertyKey: P, receiver?: unknown): P extends keyof T ? T[P] : unknown }` | reading a property of the result with a non-literal key becomes TS18046. Baseline: exit 0. |
| `interface ArrayConstructor { isArray<T>(arg: readonly T[] \| unknown): arg is readonly T[] }` | `x.push(3)` after `Array.isArray(x)` on a `readonly number[]` becomes TS2339. Baseline: exit 0. |
| `interface Array<T> { sort(compareFn?: (a: T, b: T) => number): T[] }` | a tuple's `sort()` result degrades to `(string\|number)[]`, so the wrong-index read becomes TS2322. Baseline: exit 0. |
| `declare function structuredClone<T>(value: T, options?: StructuredSerializeOptions): unknown` | reading a property of the result becomes TS18046. Baseline: exit 0. |
| `interface ProxyConstructor { new <T extends object>(target: T, handler: ProxyHandler<T>): unknown }` | reading a property of the proxy becomes TS18046. Baseline: exit 0. |

**What does not work, measured.**

1. **A plain property cannot change type.** `interface Function { readonly
   name: never }` is rejected with TS2717: "Subsequent property
   declarations must have the same type." This blocks all 115
   plain-property `any` sites.
2. **A callback parameter cannot be tightened.** Adding
   `ProxyHandler.get?(...): unknown` next to the stock
   `get?(...): any` adds an overload. A supplied handler literal
   `{ get() { return "x" } }` still satisfies the stock one, so the check
   is unchanged (verified, exit 0). This blocks the 377 parameter-position
   `any` sites.
3. **A general overload swallows the specific ones.** Adding
   `assign(target: object, ...sources: readonly unknown[]): unknown`
   makes `Object.assign({a:1},{b:"s"}).a` an error, because the added
   overload is tried first and matches everything (verified, TS18046 where
   the baseline is exit 0). Any Tier A entry has to be at least as
   specific as the signature it shadows.
4. **A widened return can still be cast away.** `FunctionConstructor`
   returning `never` leaves `new Function(...) as (x: number) => string`
   compiling, because `never` is assignable to every target (verified,
   exit 0 both ways).

**Overlay reach, measured.** Across the 109 bundled lib files: 2238 `any`
tokens, of which 108 are in return position (the overlay reaches these),
12 are `Promise<any>` returns, 377 are parameter position and 115 are
plain properties. So an additive overlay closes about 5% of the `any`
surface.

**Conclusion.** Sound mode needs two loading mechanisms, not one.

- **Tier A, additive overlay (`lib.sound.d.ts`).** Loaded after the stock
  libs whenever `c.sound` is true. Covers every return-position fix. Cheap,
  needs no compiler change beyond adding one file to the lib list. Ship
  this in Phase 2.
- **Tier B, substituting variant.** For each stock lib file with holes the
  merge cannot reach, ship `lib.es5.sound.d.ts` and
  `lib.dom.sound.d.ts` and load them **instead of** the stock file under
  `--sound`. This is a fork of the lib text, so the maintenance cost is
  real and continuing. v2's Phase 2 item 10 assumed one additive file;
  that assumption is wrong for M13, M22, M30, M32, M33, M39.
- **Conflict avoidance.** Tier A must never declare a plain property that
  the stock lib also declares, or the build fails with TS2717. A build-time
  check over the overlay file, comparing member kinds against the stock
  libs, catches this before it reaches users. Tier B has no merge conflict
  by construction, because it replaces rather than merges.

**Tier A contents.** Every entry below was verified to change the
prototype's behaviour, with the baseline measured in the same run. Entries
that failed verification are named after the block, with the reason.

```ts
// lib.sound.d.ts — loaded after the stock libs when --sound is on.
// Every entry is a call-signature member or a heritage clause, so merging
// shadows the stock signature. No plain properties: those are TS2717.

interface JSON {                                               // M10
  parse(text: string,
    reviver?: (this: unknown, key: string, value: unknown) => unknown): unknown;
}

interface Body {                                               // M11
  json(): Promise<unknown>;
}

interface ObjectConstructor {
  fromEntries(entries: Iterable<readonly unknown[]>):           // M14
    Readonly<Record<string, unknown>>;
  values(o: {}): unknown[];                                     // M15
  entries(o: {}): [string, unknown][];                          // M15
  // keys stays string[] (M26, #32321)
}

interface ArrayConstructor {                                    // M16
  // narrows both forms and keeps the element type, unlike §E6's
  // `arg is readonly unknown[]`, which erases T
  isArray<T>(arg: readonly T[] | unknown): arg is readonly T[];
}

interface Array<T> extends Iterable<T> {                        // M17, M3
  // sort reorders, so a tuple's positional type no longer holds
  sort(compareFn?: (a: T, b: T) => number): T[];
}

interface Promise<T> extends PromiseLike<T> {}                  // M3

declare function structuredClone<T>(                            // M21
  value: T, options?: StructuredSerializeOptions): unknown;

interface ProxyConstructor {                                    // M22
  new <T extends object>(target: T, handler: ProxyHandler<T>): unknown;
}

declare namespace Reflect {                                     // M24
  function get<T extends object, P extends PropertyKey>(
    target: T, propertyKey: P, receiver?: unknown,
  ): P extends keyof T ? T[P] : unknown;
}

interface ParentNode {                                          // M34, helper half
  // the constructor argument is what makes the check real
  queryAs<T extends Element>(
    selector: string, ctor: new (...a: never[]) => T): T | null;
}
```

Ten of these were run against their probe and changed the result. The two
`extends` clauses were accepted by the merge and are behaviour-neutral
today, because the relations already hold structurally; they matter only
if a later phase makes any lib type nominal.

**Three entries that do not work in Tier A, verified.**

1. `Object.assign` (M12). An overlay that restates all four overloads and
   returns `unknown` from the variadic one leaves
   `Object.assign(target, src as any)` unchanged. The `any` enters through
   the inferred `U`, not through the `any` overload. A single general
   overload does work, but it swallows the precise ones:
   `Object.assign({a:1},{b:"s"}).a` becomes `unknown`. So M12 is §E1's
   job, not the overlay's.
2. `FunctionConstructor` (M19). Returning `never` changes nothing, because
   `never` is assignable to every cast target. Needs a checker rule.
3. `ProxyHandler` traps (M22's input half) and `Function.name`. The first
   is a callback parameter, so an added overload only widens. The second
   is a plain property, so merging is TS2717.

`Iterator`, `IteratorResult` (M25), `Promise<T,E>` (M20) and `Awaited`
(M23) change type-parameter defaults rather than call signatures, so they
belong in Tier B or in their own change. `Promise<T,E>` already has its
own toggle (§G4).

**Tier B contents.** One list per file, each entry a declaration the merge
cannot reach:

- `lib.es5.d.ts`: `Function.apply/call/bind` removed (M18); `IArguments`
  removed (M37); `Iterator`/`IteratorResult` defaults changed from `any`
  to `unknown` (M25); `Object.assign`'s `T extends {}` constrained to
  reject a fully `readonly` T (M13, verified unreachable from Tier A).
- `lib.es2015.proxy.d.ts`: `ProxyHandler.get?`/`set?`/`ownKeys?` return
  `unknown` instead of `any` (M22).
- `lib.es2015.collection.d.ts`: `forEach`'s `thisArg` typed `void` when the
  callback declares no `this` (M30).
- `lib.dom.d.ts`: `Event.target` typed from the listener's own target
  (M33); `EventTarget.addEventListener`'s open string overload removed so
  every target resolves through its event map (M32); `setTimeout`'s return
  type made opaque (`TimerHandle`) so neither `number` nor an object is
  assumed (M38).
- `lib.es5.d.ts` and `lib.dom.d.ts` throws annotations for `Array.join`
  (M35) and `Intl` constructors (M36), extending §G6's first slice.

### 3.2 The `.d.ts` trust design

**Three tiers, not two.** v2's §E4 has `trusted` and `wrapped`. Add a
third, because "trusted" today means "unverified" and nothing tells the
two apart.

| Tier | Meaning | What produces it | What a consumer gets |
|---|---|---|---|
| `declared` | Written by hand, checked against nothing. Today's default. | any `.d.ts` | standard rules on both sides (§A) |
| `checked` | The `.d.ts` was produced by a `--sound` compile of the library's own source, and the emitting compiler recorded it. | `--sound --declaration` | sound gates apply on both sides |
| `attested` | A `declared` `.d.ts` that a runtime-introspection tool confirmed matches its JS: every exported name exists, every declared function is a function, every declared arity matches. | the tool in §3.2's last paragraph | standard rules, plus the manifest records that the shape was confirmed |

**The `checked` marker (M4).** Two mechanisms, both needed:

1. In the emitted file: a leading `/// <sound />` triple-slash directive.
   Cheap, greppable, survives copying, and uses a syntax the parser
   already accepts. It marks the file.
2. In `package.json` `exports`: a `"sound"` field beside `"types"`.
   Needed because a consumer must decide whether to apply sound gates
   *before* reading the file, and because a package may ship a mix.

```json
{ "exports": { ".": {
  "sound": "./dist/index.d.ts",
  "types": "./dist/index.d.ts",
  "import": "./dist/index.js"
} } }
```

**Is it realistic?** Partly. The `/// <sound />` directive is realistic:
one emit change, one parser recognition, no ecosystem coordination. The
`exports` field is realistic only if Node's own resolver ignores unknown
keys, which it does. What is **not** realistic is the guarantee. A
`checked` `.d.ts` says "the library's source type-checked under
`--sound`". It does not say the shipped JS was built from that source.
Sound mode must state this limit plainly: the marker upgrades the tier,
not the trust.

**Manifest.** One file per build, emitted next to the output:

```json
{ "soundVersion": 1,
  "declarations": [
    { "path": "node_modules/liar/index.d.ts", "sha256": "…",
      "tier": "declared", "importedBy": ["src/a.ts"],
      "flags": ["any-return:3", "global-augmentation", "const-enum"] }
  ],
  "unsafeCasts": [ { "file": "src/legacy.ts", "count": 4 } ],
  "totals": { "declared": 214, "checked": 3, "attested": 11,
              "unsafeCasts": 4, "unsafeFiles": 1 } }
```

**Flags the manifest must carry**, each one a hole this ledger found:

- `any-return:<n>` — count of return-position `any` (M10-M15)
- `global-augmentation` — the file has `declare global` (M8)
- `module-augmentation:<specifier>` — (M9)
- `const-enum` — an ambient `const enum` whose value is inlined (M56)
- `condition-mismatch` — the `types` condition and the runtime condition
  resolve to files with different shapes (M50)
- `jsdoc-only` — the types come from JSDoc in an unchecked `.js` (M55)
- `generic-merge` — a declared return type is a bare intersection of the
  signature's own type parameters (v2 §I Phase 3 item 6)

**What a consumer can do about a lying `.d.ts`.** Four actions, in order
of cost:

1. **See it.** The manifest names the file, its hash, and which of the
   consumer's own files import it.
2. **Wrap it.** Mark the file `wrapped`. Only one project-owned adapter
   module may import the raw declarations. The adapter validates at the
   boundary and re-exports sound types. This is §E4's existing rule; this
   ledger adds that the adapter is the only realistic answer for M39
   (`err`/`data` callbacks) and M53 (wildcard modules).
3. **Attest it.** Run the introspection tool. It cannot check return
   types, so it does not make the file sound, but it does catch a missing
   export, a wrong arity, and a name that is a value in the types and
   absent at runtime. This is exactly what mypy's `stubtest` does, and
   `stubtest`'s own documented limit is the same: "it cannot tell if a
   return type of a function is accurately typed".
4. **Pin it.** The hash in the manifest fails the build when the file
   changes. A review of the diff is then mandatory.

### 3.3 Module-resolution soundness

**M50, the types/exports mismatch.** The fix is a compiler check, not a
type-system change.

Under `--sound`, after resolving a specifier, resolve it a second time
using the runtime conditions the project's own `module` setting implies
(`import` for an ES module, `require` for CommonJS). If the two
resolutions land on different files, and the `types`-side file is not the
declaration file that the runtime-side file would itself resolve to,
report it. This is `arethetypeswrong`'s algorithm, moved from a
publish-time tool into the consumer's compiler, where it can block a
build.

The prototype already has the resolver it needs; the work is calling it
twice and comparing. TypeScript already tracks the same problem
(microsoft/TypeScript#50762: "package.json `exports` resolution uses
fallback conditions, unlike Node").

**M51, `paths`.** Reject a `paths` entry that maps to a `.d.ts` file with
no sibling implementation, unless the target is marked `wrapped`. A shim
`.d.ts` reached through `paths` is an unrecorded trust boundary with no
import statement naming it.

**M52, `@types` skew.** When a package ships no `types` field and an
`@types/<name>` package supplies them, require that the `@types` package's
major version match the package's own. Report a mismatch. This is
mechanical and the data is already in both `package.json` files.

**M55, `allowJs`.** `--sound` forces `checkJs` on whenever `allowJs` is
on. Verified: `checkJs` turns the JSDoc lie into TS2322. This is the
cheapest fix in this whole ledger, one line of option forcing.

**M56, ambient `const enum`.** `--sound` forces `isolatedModules` on.
Verified: TS2748 rejects the inlining. This closes M79's verified part.
`erasableSyntaxOnly` would close more, and rejects every `enum` (TS1294,
verified), so it stays optional and separate from `--sound`.

**M6, M53, triple-slash and wildcard modules.** Both stay legal, both get
a manifest entry. A wildcard ambient module also gets a warning when its
declared shape uses an index signature without `noUncheckedIndexedAccess`
semantics, because the bundler decides what is really there.

---

## 4. Cross-cutting requirements for the designer

1. **State that Phase 1 does nothing for this slice.** Measured: 63 of 64
   probes unchanged. §A's trust-boundary rule is correct and necessary, and
   its cost is that every hole in this document survives Phase 1. The plan
   must say so, or dogfooding will read as a failure.
2. **Split Phase 2 item 10 into two items.** Tier A (additive overlay, 12
   signatures, ten verified against the prototype today) and Tier B
   (substituting lib variants, a continuing fork). They have different costs and different
   risk. v2 budgets them as one.
3. **Add a build-time conflict check for the overlay.** TS2717 is the
   failure mode. A member-kind comparison between the overlay and the
   stock libs prevents it. Cheap, and it must exist before the overlay
   ships.
4. **Force three options, not gate them.** `--sound` already forces the
   strict family. Add `checkJs` (whenever `allowJs` is on, closing M55),
   `isolatedModules` (closing M56), and `skipLibCheck: false` (closing
   M5). All three are verified to close a hole here, and none needs new
   checker code. **Do not** force `erasableSyntaxOnly`: it rejects every
   `enum` (TS1294, verified), which contradicts §B row 19's bitflag
   carve-out. It belongs as a separate, optional setting.
5. **Reconsider §L Q7 (detached `this`).** M31 is reachable from
   `setTimeout`, `Map.forEach` (M30) and `addEventListener`. Three lib
   surfaces, not one pattern. The measurement §L Q7 asks for should be
   scoped alongside Tier B, because the fix is partly a lib change.
6. **Treat the enum reverse map as its own item.** M40 is not covered by
   §B row 19 (which addresses the member value) and not by
   `noUncheckedIndexedAccess` (which does not apply to an enum object).
7. **Remove the ES5 rows from every document.** `target: ES5`,
   `downlevelIteration`, `outFile`, `baseUrl`, `esModuleInterop: false`
   and `moduleResolution: node10`/`Classic` no longer exist
   (`compiler/program.go:952-1006`). Study 05 §1.4 and the brief's list
   both still carry them.
8. **Order the lib overlay before the `as` restriction**, as §J already
   says. This slice adds weight: M33 (`e.target`) and M34
   (`querySelector<T>`) are the two most common casts in DOM code, and
   both need a lib fix before the cast can be removed.

---

## 5. Questions

1. **Tier B scope.** Is a continuing fork of `lib.es5.d.ts` and
   `lib.dom.d.ts` acceptable, given that 492 measured `any` sites cannot be
   reached by merging? If not, sound mode has to accept `any` in parameter
   and property positions in the lib, which weakens the §A claim.
2. **`checked` tier authority.** A `/// <sound />` marker says the source
   type-checked, not that the shipped JS came from that source. Is that
   enough to apply sound gates across the boundary, or does the tier need a
   build-provenance link the compiler cannot verify?
3. **Detached `this`.** §L Q7 defers it. M30, M31 and M38 all reach it
   through lib callbacks. Re-open now, or keep the gap and record it in the
   manifest instead?
4. **`Object.assign` on a `readonly` target (M13).** The fix constrains
   `T extends {}` to reject a fully `readonly` T. Does that break the
   `Object.assign({}, a, b)` idiom that §F3 already reshapes, or is it
   subsumed?
5. **`setTimeout` (M38).** The hole is that `--lib dom` is an unchecked
   claim about the host. Should `--sound` require a host declaration (a
   `hosts` field naming `browser` or `node`), or is the opaque
   `TimerHandle` type enough?
6. **JSX index signature (M77).** React's own types declare
   `IntrinsicElements` with an index signature for custom elements.
   Removing it breaks every web-component user. Is a per-element opt-in
   (`declare module "react" { interface IntrinsicElements { "my-el": Props } }`)
   an acceptable migration, given it is one line per element?
7. **Attestation ownership.** A `stubtest`-equivalent for `.d.ts` files
   does not exist in the TypeScript ecosystem. Does this project build it,
   or does sound mode ship only the `declared`/`checked` tiers and leave
   `attested` to DefinitelyTyped?
8. **M50 as an error or a warning.** A types/exports mismatch is a
   property of a dependency the consumer cannot fix. Blocking the build is
   correct for soundness and hostile in practice. Error, or a manifest flag
   plus a warning?
9. **Legacy decorators (M74).** Ban them under `--sound` outright? Angular
   and several ORMs still use them. TC39 decorators are signature-checked
   (M75 verified), so the migration target exists.
10. **`Promise<T, E>` and M20.** §G4 already owns this behind its own
    toggle. Does the rejection channel stay `any` in a `--sound` build
    that leaves the `Promise<T,E>` toggle off? If so, §A's claim does not
    hold for any code that uses promises.

---

## 6. References

**This checkout.**

- `tsc/internal/checker/checker.go:14163-14182` — `soundGateApplies`, the
  trust-boundary rule in code
- `tsc/internal/checker/checker.go:936-943` — `--sound` forces the strict
  family and `exactOptionalPropertyTypes`
- `tsc/internal/compiler/program.go:952-1006` — the nine options removed
  in TypeScript 7
- `tsc/internal/bundled/libs/lib.es5.d.ts:262, 1161, 1393, 1518, 279-294,
  1535-1562` — `Object.keys`, `JSON.parse`, `Array.sort`,
  `Array.isArray`, `Function.apply/call/bind`, `PromiseLike`/`Promise`
- `tsc/internal/bundled/libs/lib.es2015.core.d.ts:284-311` —
  `Object.assign` overloads
- `tsc/internal/bundled/libs/lib.es2015.iterable.d.ts:37-43` —
  `IteratorResult`, `Iterator` defaults
- `tsc/internal/bundled/libs/lib.es2015.proxy.d.ts:52, 99, 124` —
  `ProxyHandler.get/set`, `ProxyConstructor`
- `tsc/internal/bundled/libs/lib.es2015.reflect.d.ts:70-74` —
  `Reflect.get`
- `tsc/internal/bundled/libs/lib.es2015.collection.d.ts:29-128` —
  `Map`/`Set.forEach`
- `tsc/internal/bundled/libs/lib.es2017.object.d.ts:28, 40`,
  `lib.es2019.object.d.ts:24-30` — `Object.values/entries/fromEntries`

**Sibling documents.** `sound-plan-v2.md` §A, §E1-E6, §G4, §G6, §I Phase
2 item 10, §J, §L Q5/Q7/Q10. `unsoundness/02-escape-hatches.md` §2.1,
§4.5-4.6, §5.2-5.3. `unsoundness/05-typed-exceptions.md` §1.2-1.4, §5.
`ts-features-soundness.md` F70-F91.

**TypeScript issues.**

- [#26188](https://github.com/microsoft/TypeScript/issues/26188) — replace
  `any` with `unknown` in the declaration files
- [#26993](https://github.com/microsoft/TypeScript/issues/26993) —
  `JSON.parse` is not supposed to return `any`
- [#32321](https://github.com/microsoft/TypeScript/issues/32321) —
  `Object.keys` should return `keyof T`; closed as unsound (M26)
- [#38520](https://github.com/microsoft/TypeScript/issues/38520) —
  `Object.values` and `Object.entries` are unsound and inconsistent with
  `Object.keys`
- [#17002](https://github.com/microsoft/TypeScript/issues/17002),
  [#57566](https://github.com/microsoft/TypeScript/issues/57566),
  [#32736](https://github.com/microsoft/TypeScript/issues/32736) —
  `Array.isArray` and readonly arrays (M16)
- [#50762](https://github.com/microsoft/TypeScript/issues/50762) —
  `exports` resolution uses fallback conditions, unlike Node (M50)
- [#46334](https://github.com/microsoft/TypeScript/issues/46334) —
  `exports` field priorities
- [#12058](https://github.com/microsoft/TypeScript/issues/12058),
  [#14868](https://github.com/microsoft/TypeScript/issues/14868) — ES5
  `extends Error`; now closed by the removal of `target: ES5` (M70)

**Precedent.**

- **mypy `stubtest`** — verifies stubs against the runtime by
  introspection: missing definitions, wrong signatures, arity. Its own
  documented limit matches this ledger's `attested` tier: it cannot check
  whether a return type is accurate.
  <https://mypy.readthedocs.io/en/stable/stubtest.html>
- **Sorbet RBI and typed sigils** — per-file strictness (`ignore`,
  `false`, `true`, `strict`, `strong`) plus generated RBI files for gems.
  The precedent for §E3's `// @sound-unsafe` and for §L Q10's per-file
  ratchet. <https://sorbet.org/docs/rbi>, <https://sorbet.org/docs/static>
- **`arethetypeswrong`** — the ecosystem's existing answer to M50. Its
  `FallbackCondition` problem is exactly the hole this ledger verified.
  <https://github.com/arethetypeswrong/arethetypeswrong.github.io/blob/main/docs/problems/FallbackCondition.md>
- **Flow libdefs** — `flow-typed` ships hand-written definitions with the
  same unverified status as `@types`, and Flow's `any` is likewise the
  boundary type. No verification tier exists there either.
- **Elm ports and decoders** — no ambient declarations at all. Every value
  from JavaScript arrives through a port and must pass a decoder. This is
  the only design in the survey with no trust boundary, bought by removing
  direct interop entirely. It is the strongest precedent for M10/M11
  (`JSON.parse` and `Response.json` returning `unknown`) and the strongest
  argument against the `declared` tier existing at all.
- **ReScript bindings** — `external` declarations are hand-written and
  unverified, like `declare`, but the convention is a thin binding layer
  per library, which is v2's `wrapped` tier as the default rather than the
  exception.
- **Rust FFI `unsafe`** — an `extern "C"` block is an unchecked contract,
  and every call is inside `unsafe`. The lesson for §E3 is the syntactic
  marker at the *call site*, not only at the declaration. Sound mode marks
  the file (`// @sound-unsafe`); Rust marks the expression.
