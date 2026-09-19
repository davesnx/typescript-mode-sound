# Council 4 report: the realism grid, v3.2

Read-only. No repository edits, no Git writes, no branches, no sub-agents were used.

## 1. Method and rows checked

Read end to end: `sound-plan-v3.md` (2777 lines, all sections A-M plus the
full 220-line appendix), `ts-features-soundness.md` (all 91 features,
F1-F91), all four ledgers in full (`01-classes-objects.md` C1-C25,
`02-narrowing-flow.md` N1-N47, `03-type-operators-generics.md` G1-G29,
`04-modules-runtime-interop.md` M1-M9/M10-M64/M70-M80), the dogfood ledger
`05-dogfood-real-projects.md` in full, `perf-zod.md` and `perf-design.md` in
full, and the `sound-plan-v3-council-decision.md` for continuity.

Appendix rows checked against the rule text they cite: all 25 of ledger 01,
all 47 of ledger 02, all 29 of ledger 03, all 70 of ledger 04 (110 rows most
closely, the rest at least skimmed against their listed section), and every
one of the 91 catalog features against the "F1-F91: reconciliation"
paragraph — well over the 40-row minimum. Every mismatch found is listed in
Section 3.

I did not run the binary or build probes myself; the ledger/dogfood/perf
members already did, and my mandate is documentary judgment against their
own written evidence, not re-measurement.

---

## 2. The two grids

### 2a. Language-area grid

Columns: (a) holes found in this area, from the catalog + ledgers; (b) fixed
by the plan with a cooperative mechanism (reuses/extends something that
already exists — inference, an existing flag, existing checker
infrastructure, a lib change); (c) fixed by a ban with a named replacement;
(d) explicitly out of scope, with the plan's own justification; (e) missing
or hand-waved — a rule too vague to implement or test, or an unresolved
question presented as settled; (f) verdict.

| Area | Holes | Cooperative fix | Ban + replacement | Out of scope (why) | Missing / hand-waved | Verdict |
|---|---|---|---|---|---|---|
| Primitives, top/bottom (A, F1-6) | 1 (`any`) | — | `any`→`unknown` (D.1), `unsafeCast` named escape | — | Possibly-permanent `unsafeCast` floor for polymorphic-`this` builders, stated plainly (D.1) | **Realistic** |
| Optionality (B, F7/8/84) | 1 (`exactOptionalPropertyTypes` unscoped) | Trust-boundary scoping (F.6), reuses the same target-declaration lookup every other gate uses | — | — | Still an open user decision (§M Q3) whether to scope now or defer; plan recommends scoping but hasn't been told to | **Realistic with cost** |
| Object types/interfaces (C, F9-13) | F10 (excess-property bypass through a variable) | E.4 (claimed) | — | — | **E.4's text is unchanged from v2 and does not add any check for the bypass case F10 names; the appendix claims F10 is "fixed structurally instead" but nothing closes it (§3, mismatch 1)** | **Not yet** (as claimed) / realistic if the claim is retracted |
| Classes (D, F14-23) | 12 verified (ledger 01) | 9 of 12 reuse existing infra (accessibility check, override-return-type check, flow-check infra) | `!:` → ctor init/`declare`/`assertDefined`; mixin `Constructor<T>` idiom ban → `ConstructorParameters<T>` | C12(c) `setPrototypeOf`, permanent aliasing boundary | C7 (method write-blocking) left as an explicit open decision, not a fix, correctly flagged as such | **Realistic with cost** |
| Structural vs. nominal (E) | 0 new | Invariance instead of nominal branding — the plan's best cooperation story: closes the real crash without banning duck typing | — | — | — | **Realistic** — the strongest area in the document |
| Type-level operators (F, F26-31) | index sigs, mapped types kept sound; F30's "any short-circuits a conditional" concern | `noUncheckedIndexedAccess` mandatory (existing flag); mapped types kept structural | — | — | **F30 mapped to §F.4 in the appendix, but §F.4 never discusses the any-short-circuit question; the actual refutation is ledger 03 G7, never cited (§3, mismatch 2)**. `keyof`/indexed access (F27/F28) never literally named anywhere (§3, mismatch 3) | **Realistic**, appendix citation needs repair |
| Generics (G, F32-35) | G1 (generic-receiver write bypass, 4 vectors) — ledger 03's own "most urgent gap" | B.5, reuses B.2's target-declaration rule | — | G3/G5 (both-position/recursive variance) explicitly not caught under R3, cost-justified, no dogfood witness | The plan's self-described most-urgent hole (G1) ships only after Increment 2, which itself doesn't ship before Phase 1' items 4-7 land — stated nowhere as plainly as "this is several phases behind its own urgency label" | **Realistic with cost** |
| Function types (H, F36-41) | Bivariant methods (F38); 3 overload holes | R3 (relation strict, measurement lenient) — cheapest, highest-value lever in the whole plan; overload fixes reuse existing infra | `ReturnType`/`Parameters` on overloads → extract a named signature | Full per-branch overload soundness (G16), Microsoft's own permanent "Design Limitation" | — | **Realistic** |
| Unions/narrowing (I, F42-50) | Narrowing invalidation across 5+ code paths (N22-N29 family); N40 exhaustiveness; N3 lying `hasInstance` | One shared invalidation predicate, C.2; type-guard body verification (D.7) reuses existing guard machinery | — | Exhaustiveness stays advisory for a `.d.ts`-boundary union | **C.2 — one of the largest, most structurally invasive Phase 2 items (wired into 5 independent flow.go code paths) — has no cost/effort estimate anywhere in the document, unlike every comparably-sized item (§3, mismatch 4)** | **Realistic with cost** |
| Enums (J, F51-55) | Numeric range + bitflags (G28); reverse map (M40) | Reverse-map retyped (lib fix) | Non-literal `number`→enum banned, `flags enum` is the replacement for the legitimate bitflag idiom | — | — | **Realistic** — sequencing risk named and handled (must ship together) |
| Tuples/arrays (K, F56-59) | F58 (headline hole); tuple dispatch gap (G22); Map/Set/Record (dogfood 5.10) | R4 (identity, not mutual assignability) — rare case of stricter *and* cheaper, well measured; tuple fix is a one-line dispatch correction | — | — | **Map/Set/Record fix is designed (lib-overlay variance override, "data, not new machinery") but has no committed phase — explicitly deferred until item 8 is re-measured, which itself has no ship date. A live, verified crash-causing hole (dogfood 5.10) has an open-ended timeline (§3, mismatch 5)** | **Realistic with cost** (arrays/tuples) / **Not yet** (Map/Set/Record) |
| Assertions/const (L, F60-63) | `!`, `!:`, unrelated-type `as` | `assertDefined`; inference fixes sequenced *before* the `as` ban (K.3 item 4), explicitly to avoid converting fixable inference gaps into permanent debt | `!`/`!:` removed → `assertDefined`/ctor init; `as` → assignable-only + `unsafeCast`, with a `catch`-carve-out shipped in the same change | — | — | **Realistic** — best-sequenced area in the document |
| `typeof`/symbols (M, F64-66) | none real | — | — | — | F64 (`typeof` queries) never literally named in the reconciliation paragraph (§3, mismatch 3) | **Realistic** (trivial area) |
| Iteration/async (N, F67-69) | `Iterable<TReturn=any>` (G26); thenable masquerading as `Promise` (M23) | Lib-only default fix (G26); better inference, no lib change at all (M23) — the cheapest class of fix in the document | — | Generator `next(arg)`/`AsyncGenerator TReturn` (G27), explicitly flagged unresolved, a follow-up probe scheduled, not claimed either way | `Promise<T,E>` (H.2) is new syntax on the single most-used generic in the language; the plan itself calls it "the riskiest single item in the whole plan" — an honest label, kept here as a verdict factor, not a criticism | **Realistic with cost**; Promise<T,E> is a real risk hotspot |
| Decorators (O, F70-71) | Legacy decorator invisibility (M74) | TC39 decorators already signature-checked (M75) | Legacy decorators → TC39, but the ban itself is deferred to Phase 4 | Legacy-decorator ban deferred "until a real adopter is ready to migrate" — reasonable, but leaves Angular/Nest-style code with a live, uncounted hole in the interim | — | **Not yet** for legacy-decorator code |
| JSX (P, F72) | Open `IntrinsicElements` index signature | Component props get F9's bidirectional-checking treatment already, for free, under kept-structural typing | — | Index-signature removal deferred to Phase 4, contingent on React/JSX typings shipping a sound variant — a genuine external-cooperation dependency this project cannot unilaterally resolve | — | **Realistic with cost** for ordinary component props; **not yet** for custom/web-component-heavy JSX |
| Modules/ambient decls (Q, F73-78) + resolution | 70 ledger-04 rows; M50 types/exports mismatch is the sharpest structural one | Five-tier trust design (A.2) — the strongest ecosystem-cooperation mechanism in the plan; M50's fix adopts `arethetypeswrong`'s own algorithm directly, reusing prior art instead of inventing | `declare global` poisoning → `soundGlobals` allow-list | `.d.ts` lies (M1, M7) are permanently unfixable by any static tool — stated honestly, "recovers blame, not soundness" | — | **Realistic with cost** |
| Escape hatches/stdlib/utility types (R, F79-91) | ~600 `any`/imprecise lib sites | Tier A additive overlay reaches ~5% (108/2238) for free | Tier B substituting fork reaches the rest, but is a real fork with ongoing maintenance cost | `Object.setPrototypeOf`, named as a counted trust boundary rather than statically tracked | **Tier B is named the largest risk in Phase 2 ("confirm the loading mechanism and an ownership model... before committing to a ship date") and the document never answers that question — it's a to-do, not a decision (§3, mismatch 6)** | **Realistic with cost**, contingent on an unresolved ownership question |
| lib/DOM/Node | M32-39 (addEventListener, Event.target, setTimeout, Node callback shape) | `wrapped`-tier adapter reuses the existing trust-tier design rather than inventing something new for Node's callback shape | Tier B substitutes DOM's open overloads | Node's `(err,data)` shape is DefinitelyTyped's own convention, outside this project's control | — | **Realistic with cost** |
| Emit/downlevel | Ambient `const enum` inlining (M56/M79); most legacy options | Forces an *existing* flag (`isolatedModules`) — zero new machinery | — | Nine unsound legacy options (`target: ES5`, `downlevelIteration`, AMD/System/UMD, `baseUrl`, etc.) already removed by TypeScript 7 itself — not this plan's work at all | — | **Realistic** — cheapest area, mostly inherited for free |
| JS interop/`allowJs` | M55 (unverified JSDoc) | `checkJs` forced when `allowJs` is on — one existing flag | — | — | No dogfood project uses `allowJs`; the *compounding* cost of JSDoc's weaker annotation syntax plus every one of sound mode's own new restrictions is unmeasured and unmentioned | **Not yet** (unmeasured) |
| Exceptions (Section H) | Untyped `throw`/`catch` everywhere | Explicitly rejects the cheaper `Result<T,E>` alternative with a stated, sound reason (JS's whole ecosystem already communicates failure via `throw`) — a model "keep, justified" cooperation decision | — | Full Java-style mandatory exhaustiveness rejected as "Java's mistake" | Utility depends on authoring throws-polymorphism per-library (hono "needs the most Phase 3 work... for exactly this reason") — real adoption dependency, stated but easy to miss | **Realistic with cost** — good reasoning, real new machinery, one named risk hotspot (Promise<T,E>) |
| Performance | zod: 1386s/209GB as-built | R1-R4: three orders of magnitude improvement, rigorously measured, the best-evidenced section of the whole document | Sub-flag (`--soundArrays`) proposed as the fallback if zod-class cost can't be paid | — | **zod's secondary 2x budget is still missed by 7.6-9.7x with no further lever identified — an open, unsolved problem, not "not yet measured." And the R1-R4 hono figures rest on a config confound the source document itself flags as unresolved, never surfaced in the plan text (§3, mismatch 7 — the most consequential one)** | **Realistic with cost** for four of five projects; **not yet** for zod-class libraries |

### 2b. Project-kind grid

| Kind | Phase 1' outcome | Full-plan outcome | What blocks adoption | Verdict | Basis |
|---|---|---|---|---|---|
| Library, generics-heavy | zod: still 7.6x/9.7x over budget after R1-R4; hono: 11-13 diagnostics remain, 2-4 weeks | zod stays a research spike; possibly-permanent `unsafeCast` floor for its `this`-builder idiom | The performance budget itself, plus a real design-fix burden (redesign `EventProcessor` as a discriminated union) | **Not yet** (zod) / **realistic with cost, weeks** (hono) | Measured, ledger 05 + perf-design.md |
| React app | ~1 day to green | Smallest of the four working kinds; mostly fresh-literal exemptions and `catch`/`!` codemods | JSX `IntrinsicElements` fix deferred to Phase 4, contingent on React's own typings — irrelevant for typical component-prop code, real for custom-element-heavy apps | **Realistic** for typical apps | Measured (redux app) |
| Node service | ~1 day to green | All 3 gate diagnostics were false positives; the one real bug found is exactly what the plan should surface | None found in the measured sample | **Realistic** | Measured (fastify/demo) |
| CLI | 2-3 days to green | Real Phase 2 cost proportional to subprocess/shell-interop's untyped surface | Cast/`any` burn-down, not gates | **Realistic with cost** | Measured (zx) |
| Monorepo, internal packages | Not measured | Should be the *best*-case kind: the `checked`/`wrapped` tiers and `soundGlobals` allow-list are purpose-built for cross-package boundaries an org fully controls | The manifest's own stated limit ("does not say the shipped JS was built from that source") matters more with an org's own publish pipeline; per-member merged-symbol trust-tier rule must handle workspace-level global augmentation correctly | **Realistic with cost, reasoned not measured** | Reasoned from A.2/D.10 |
| JS-heavy, `allowJs` | Not measured | `checkJs` forced closes the one named hole (M55) | Compounding cost — JSDoc's weaker annotation syntax plus every sound-mode restriction — is never scoped or measured | **Not yet** (unmeasured, compounding-cost risk unaddressed) | Reasoned from D.8; no dogfood project used `allowJs` |
| Framework with decorators (Angular/Nest) | Legacy decorators uncounted beyond a manifest flag until Phase 3; ban deferred to Phase 4 | Depends on Angular/Nest migrating off legacy decorators, outside this project's control | The plan concedes it cannot fully serve this kind until an external ecosystem migration happens | **Not yet**, by the plan's own admission | K.5, M74/M75 |
| Types-only package (DefinitelyTyped) | Permanently `declared` tier by construction — no JS exists to elevate it | The one lever that could help (`attested`-tier tooling) is explicitly speculative, unbuilt, Phase-4-contingent on demand | Structural: a types-only package has no source to `--sound`-compile and no runtime to attest against | **Not yet, and structurally can't be otherwise without new tooling this plan defers** | A.2, K.5 |

---

## 3. Appendix mismatches, with IDs

1. **F10 / §E.4.** The appendix's "F1-F91 reconciliation" paragraph says F10
   (excess-property-check bypass through a variable — `const o={x:1,y:2};
   const p:{x:number}=o` passes with no error) is "fixed structurally
   instead, Section E.4." §E.4's actual text is unchanged from v2 and lists
   only fresh-construction sites (initializer, argument, array element,
   return, class field, mapped value, JSX attributes, spread) — the exact
   set TypeScript already excess-property-checks today. None of these
   covers a value already bound to a variable before being passed, which is
   precisely what F10 names. Under kept-structural typing (§A.3.1), closing
   this fully would mean excess-property-checking every assignment, which
   the plan never proposes. The claim of a fix is not supported by the
   cited section.
2. **F30 / §F.4.** The reconciliation paragraph maps F30 ("`any` short-
   circuits a conditional type into an unresolved union instead of an
   error") to §F.4. §F.4 is about narrowing/`extends` always using the
   ordinary relation — it never discusses the `any`-in-conditional question
   at all. The actual, correct refutation of F30's premise is ledger 03's
   G7 (`T extends string?1:2` with `T=any` is honestly `1|2`, not a lie),
   which the reconciliation paragraph never cites.
3. **F3, F27, F28, F64 / completeness claim.** The reconciliation paragraph
   states "every other feature in F1-F91 is already named, with its ledger
   ID or section, inside one of the four tables above or the mechanism
   sections." F3 (`never`), F27 (`keyof`), F28 (indexed access `T[K]`), and
   F64 (`typeof` type queries) are not literally named anywhere in that
   list (only F4, F6, F31, F81 are named as the "need no change" group).
   All four are uncontroversial "keep" features, so this is not a soundness
   gap — but it makes the appendix's own completeness claim false as
   written.
4. **§C.2, no cost estimate.** Every comparably large mechanism in the
   document gets an explicit cost/effort/risk line (item 8's sixth relation:
   "three to four weeks"; the Tier B lib fork: "real, continuing
   maintenance cost"). §C.2 (narrowing invalidation, wired into five
   independent `flow.go` code paths, K.3 Phase 2 item 3) gets none anywhere
   in the 2777 lines, despite being one of the largest genuinely new pieces
   of flow-analysis machinery in the plan.
5. **§B.6 / Map, Set, Record — open-ended timeline on a live crash.** The
   appendix (via dogfood 5.10) and §B.6 both confirm a verified,
   runtime-crashing hole in every shipped gate today. §B.6's own text says
   the fix is "explicitly contingent on Section K.1's item 8... landing and
   zod being re-measured first" — and item 8 itself has no ship date (three
   to four weeks, design questions open). A demonstrated crash with a
   designed, cheap (lib-only) fix has no committed phase.
6. **§D.5 Tier B — named risk, no answer.** K.3's own "Risk, largest in
   this phase" note says: "confirm the loading mechanism and an ownership
   model for keeping it in sync with upstream lib updates before committing
   to a ship date." As of v3.2 this is a to-do, not a decision, for the
   single largest-named risk in Phase 2.
7. **§A.3's "Measured result, R1-R4 together" table — the hono figures are
   not confirmed by their own source.** The plan's central performance
   table (line ~299-309) reports hono at 58 diagnostics, 0 from either gate,
   under R1-R4. `perf-design.md`'s own "Unknowns" section (item 1) states
   plainly that this number **does not reproduce** ledger 05's original
   measurement (86 diagnostics, 28 gate-attributable: 14 narrowing + 10
   array + 4 method contravariance), and that the discrepancy traces to
   the hono checkout's `tsconfig.base.json` being modified by *another
   session* mid-investigation (setting `skipLibCheck: true`), which
   suppresses declaration-file-driven diagnostics independently of any
   sound-mode fix. `perf-design.md` explicitly says "the sub-flag ledger
   rests on this, so the hono measurement needs re-establishing before the
   decision is final." **v3.2's plan text never surfaces this caveat** —
   it presents 58/0 as settled evidence, and §J.2/§J.3 build directly on it
   ("hono's 4 method-contravariance and 3 union-write true positives...
   11-13 remain, 11 confirmed true"). The "11 confirmed true by direct
   source read" claim in §J.3 may still be correct on its own terms, but it
   is being used to paper over an automated measurement its own source
   document calls unreliable, and the plan gives the reader no way to know
   that without reading `perf-design.md` directly. This is the single most
   consequential mismatch found, because it sits under the plan's primary
   performance evidence table.

---

## 4. Cooperation-with-the-rest-of-the-language audit

| Rule | Category | Assessment | Keep / replace |
|---|---|---|---|
| `flags enum` new declaration form (§I.2) | (b) new syntax where a lighter mechanism might do | Real precedent exists (Rust `bitflags!`, C# `[Flags]`), but both of those are macro/attribute-based, not a new core keyword; TypeScript already has a lighter precedent for exactly this shape — `const enum` is a *modifier* on the existing `enum` form, not a separate declaration | **Replace-candidate**: a `flags` contextual modifier on ordinary `enum` (matching `const enum`'s own pattern) would give the same closed-under-`\|`/`&`/`^`/`~` semantics without a new top-level declaration form. Not urgent — the current design is defensible, just not the cheapest option that fits the language's own precedent |
| `throws T` / typed `catch` (§H) | (b) new syntax where the plan itself names a zero-syntax alternative (`Result<T,E>`) | The plan explicitly considered and rejected `Result<T,E>` with a stated, sound reason: it would create a second, parallel error-reporting convention next to the one every dependency already uses (`throw`). This is the *right* call — matching the ecosystem's actual dominant idiom is more cooperative than adding a competing one, even though it costs more to build | **Keep, justified** |
| Readonly redeclaration at every `extends`/`implements` narrowing a mutable property (§B.4, the Kotlin `val`-override rule) | (c) requires annotation of something arguably inferable | Council v2 measured zod at **+257 sites**. Every other major migration burden in the document (`!`→`assertDefined`, `obj.method`→`.bind(obj)`, `x!:T`→ctor init) gets an explicit codemod or mechanical migration path named. This one does not — no codemod is offered for the largest single annotation burden identified anywhere in the plan | **Keep the rule** (Kotlin's precedent is sound: silently inferring `readonly` risks hiding a real widening hazard), **but add a codemod** — matching the migration-tooling standard every other item in the document meets |
| Detached-`this` migration (`obj.method` → `.bind(obj)`/arrow/`this:void`, §G.1) | (c) requires annotation, but genuinely ambiguous | The checker cannot infer whether a bare method reference is meant to be bound or detached; annotation truly is the only sound resolution here, and a codemod is already named | **Keep** |
| `unsafeCast`/`@sound-unsafe` (§D.6) | (b), minimally | New intrinsic + file pragma, but explicitly a deliberately-visible, greppable escape hatch replacing the *ambient*, silent `any`/`as` pattern — new syntax in service of visibility, not a workaround for a solvable inference gap | **Keep** |
| `nominal interface`/`nominal type` opt-in (§A.3.1) | (b) | Small, explicitly optional, Phase 3, kept from v2 at low priority | **Keep** |
| `fresh` return marker (§M Q1) | (b) — but already resolved toward the cooperative choice | The plan's own recommendation is "lib-declared list only for v1; add user-facing syntax only if Phase 2 dogfooding shows a real need" — the document already prefers the no-new-syntax answer here by default | **No action needed — already the right call** |
| Array/tuple/Map/Set invariance (§B.1, §B.6, R4) | (d) changes meaning of previously-sound programs | Every changed answer is a genuinely unsound program being closed on purpose (a real crash witness exists for each), not a false positive by design. R4's own "+27 true positives, all `any`-element arrays" is explicitly defended, not hidden | **Keep — these are true positives, not the (d) failure mode** |
| Method-bivariance removal, R3 (§B.2.1) | (d), by design, justified | Closes a real crash (`DogShelter`/`Shelter<Animal>`); free (0.31s) on every dogfood project | **Keep** |
| The historical pattern itself: freshness (§B.3) drafted wrong twice, shipped array gate wrong once | (d), unintentional, already caught | Three separate rounds of "ship an under-measured strictness rule → dogfood/ledger review finds it's mostly false positives → fix" are visible in this document's own history. This is a *process* finding, not a single rule to fix: it means every one of the ~150 ledger items still scheduled for Phase 2-4, none of which has been dogfooded yet, carries the same latent risk with no additional empirical check currently scheduled between design and ship | **Process gap — see overall verdict, item 10** |

---

## 5. Missing areas

| Area | In scope? | Where it belongs |
|---|---|---|
| `using`/explicit resource management, `Symbol.dispose`/`Symbol.asyncDispose` | **Real hole, entirely absent** — not in the catalog, any ledger, or the plan | Section H: disposal during unwind interacts directly with the typed-throws design (does `[Symbol.dispose]()` get a throws type? is disposal checked soundly across a trust boundary?). Should be a named H subsection or an explicit out-of-scope entry with a reason |
| `--isolatedDeclarations` | **Real hole** — never evaluated | Belongs in §D.8's option-forcing table alongside `checkJs`/`isolatedModules`/`skipLibCheck`; directly relevant to §M Q9 (fork-vs-separate-checker architecture) |
| `--libReplacement` | **Real, valuable hole** — TypeScript already has a general lib-substitution mechanism, and §D.5's Tier B ("a fork of the lib text... real, continuing maintenance cost") never considers reusing it instead of bespoke lib-loading logic | §D.5, as the loading mechanism for Tier B — a genuine missed cooperation opportunity, not just an unnamed feature |
| `--verbatimModuleSyntax` | Real, moderate hole | §D.8/§D.9, alongside `import type`/`export =` (F78) |
| `--noUncheckedSideEffectImports` | Real, on-theme hole — this is literally a trust-boundary flag (an import that might not resolve) | §D.9, alongside the `types`/`exports` mismatch work |
| `Object.groupBy`/`Map.groupBy` (ES2024) | Real, specific hole — the return shape is exactly the presence/absence distinction §F.6/F84 already builds, unaddressed | §D.5 Tier A/B, as a direct interaction with F26 + F84 |
| `SharedArrayBuffer`/`Atomics`/Web Workers | Not a wholly new category — the sharpest concrete instance of the *already-named* permanent boundary in §A.1 ("aliasing without ownership") | §A.1, as an explicit example rather than left implicit |
| `Promise.withResolvers`, `Array.fromAsync` (ES2024) | Minor holes | §D.5 Tier A, same treatment as `structuredClone`/M23's thenable scrutiny |
| `structuredClone`'s `transfer` option | Real, small hole — a post-call state change (detachment) the type system doesn't track | Could fold into §C.2's existing "known-mutating call" list mechanism |
| Web Worker messaging types (`postMessage`, `MessageEvent<T>`) | Real, small hole, structurally identical to already-covered M32/M33 | §D.5 Tier B |
| `Iterator` helpers (`.map`/`.filter`/`.take`, TS 5.6+) | Minor — likely inherits whatever ships for the base `Iterable`/`Iterator` default fix (G26) | §F.10, note explicitly that it generalizes |
| `RegExp` `v`-mode sets, `Temporal`, `FinalizationRegistry`, `require.resolve` | Low priority, minimal soundness relevance | Not worth scheduling |
| `satisfies` on generics specifically | Not separately tested anywhere, but a natural composition of two already-covered mechanisms (bidirectional checking + generics) | Low risk; worth one regression program, not a design gap |
| Decorator metadata (`emitDecoratorMetadata`) | Already named (M76, "not probed... measure before scoping") | **Not missing** |
| `accessor` keyword, `import.meta`, `globalThis`, JSON modules, `Intl` (partially) | Already named | **Not missing** |

---

## 6. Overall verdict

**Not yet "realistic across the board," but closer than any prior version,
and the gaps are named, narrow, and mostly closable rather than structural
surprises.** The document's strongest parts — kept structural typing
instead of nominal-by-default, R3's near-free bivariance win, the five-tier
trust design, reusing `arethetypeswrong`'s algorithm, sequencing inference
fixes ahead of the `as` ban, rejecting `Result<T,E>` for a stated,
ecosystem-respecting reason — are genuine, well-reasoned cooperation with
the rest of the language, not hand-waving. But "realistic across the board"
requires the board to actually be covered, and several pieces of it are
either unresolved, unmeasured, or quietly assumed.

Ranked list of what must change:

1. **Resolve the zod secondary-performance gap**, or make the `--soundArrays`
   sub-flag a real, committed decision (§M Q2) rather than another
   "recommend: decide after item 8." Item 8 itself has no ship date.
2. **Re-verify the hono R1-R4 measurement on a clean checkout.** The current
   number underlying §A.3's headline performance table and §J.2/§J.3's
   true-positive claims is flagged as unreliable by its own source document
   (an accidental `skipLibCheck` change by another session), and the plan
   text never says so.
3. **Give Map/Set/Record invariance a committed phase.** A live,
   demonstrated crash with a cheap, designed (lib-only) fix should not have
   an open-ended "after item 8 is re-measured" timeline.
4. **Fix or retract the F10 claim** in the appendix reconciliation — either
   build a real fix for the excess-property bypass through a variable, or
   state plainly that this remains an accepted tradeoff of keeping
   structural typing, rather than claiming it is closed.
5. **Repair the F30→§F.4 citation** and the F3/F27/F28/F64 completeness gap
   in the appendix — small effort, and the appendix's credibility rests on
   its claim to be exhaustive.
6. **Give §C.2 (narrowing invalidation) and the Tier B lib fork an actual
   cost/ownership answer**, matching the rigor every comparable item gets.
7. **State the legacy-decorator and DefinitelyTyped-package project kinds
   as explicitly out of scope for now** in §J.8's own table, rather than
   leaving a reader to discover this only by cross-referencing §K.5/Phase 4.
8. **Add `using`/`Symbol.dispose` to §H's scope** (or explicitly exclude it
   with a reason) and **evaluate `--libReplacement`** as Tier B's loading
   mechanism before committing to bespoke lib-loading logic.
9. Evaluate `--isolatedDeclarations`, `--verbatimModuleSyntax`,
   `--noUncheckedSideEffectImports` in the option-forcing tables; name
   `Object.groupBy`'s interaction with F26/F84; extend §A.1's aliasing
   language to name `SharedArrayBuffer`/`Atomics`/Workers explicitly, since
   they are the sharpest real instance of a boundary the plan already
   accepts in principle.
10. **Schedule a second dogfood round against project kinds absent from the
    current five** (a decorator-heavy Angular/Nest app, a JSX/component-
    library-heavy app, a real monorepo) before Phase 2/3 rules ship. The
    document's own history shows three separate rounds of "ship an
    under-measured strictness rule → find it's mostly false positives →
    fix." The standing CI harness (§K.6) only protects the five already-
    measured codebases; a Phase 2/3 rule touching a pattern none of the
    five exercises (decorators, heavy JSX, workspace-level augmentation)
    ships with the same unmeasured risk the whole plan exists to prevent,
    and nothing currently commits to closing that gap.

None of these ten items requires reopening the architecture. All are within
the plan's own stated method (measure before shipping a stricter rule;
name a limit rather than assume it away). That is itself evidence the plan
is close, not evidence it is finished.

---

## 7. Confidence and unknowns

**High confidence** (direct text-against-text comparison, not inference):
mismatches 1-6 in Section 3 (F10/§E.4, F30/§F.4, the F3/F27/F28/F64
completeness gap, §C.2's missing cost estimate, Map/Set/Record's open-ended
timeline, Tier B's unresolved ownership question) — each is a direct quote
compared against a direct quote. The cooperation-audit findings in Section 4
are similarly grounded in the plan's own words.

**Very high confidence, and the most important finding overall**: mismatch 7
(the hono R1-R4 figures). `perf-design.md`'s own "Unknowns" section states
this in its own voice, unprompted; I am reporting what the source document
already says about itself, not inferring a gap.

**Medium confidence**: the monorepo, `allowJs`, and decorator-framework rows
of the project-kind grid, since none of the five dogfood projects represents
these kinds — my reasoning is grounded in the plan's own stated mechanisms
(trust tiers, `soundGlobals`, `checkJs` forcing) but not independently
verified against real code the way the other five project kinds are.

**Lower confidence**: the specific soundness materiality of the newer
ES2024+ built-ins in Section 5 (`Object.groupBy`, `Promise.withResolvers`,
`Array.fromAsync`). I did not build or run probes for these — that is
outside my read-only mandate for this pass — so their inclusion is a
plausible, on-theme extrapolation from already-covered patterns (M21's
`structuredClone`, F26/F84's presence/absence work), not a verified finding
the way the appendix mismatches are.

I did not have access to the other council members' current output and did
not read it, per my instructions to work independently on the grid angle.
