# TypeScript "sound" mode prototype

Status: 2026-09-19 10:10 WORK MOVED TO `main` at the user's instruction ("always work on main in this repo"). The fork's main had advanced 14 upstream commits to d6ed14a0dcf; the 15 sound commits (Phase 1 gates, examples, A-E, W48-W55) were rebased onto it with one trivial conflict (both sides added Checker struct fields); main head 65b6be07cb6 PUSHED by the user on 2026-09-19 (origin/main d6ed14a0dcf..65b6be07cb6, 15 commits; remote head confirmed). `sound-mode` stays as an old pointer. Verification of the rebased tree: go build/vet ok; go test: every package ok except `internal/fswatch` (and `lsp/lspwatcher` inside the sandbox), whose inotify tests fail with `inotify_add_watch ... no space left on device`, a host limit that reproduces identically on the untouched upstream base d6ed14a0dcf in this container; hereby lint 0 issues; dprint on all 86 touched sources ok; gofmt ok; corpus with sound on identical to pre-rebase on 11 projects; examples unchanged (13 rejected); non-sound differential PASS at the new base (545 = 545). Upstream-base worktree kept, moved to d6ed14a0dcf. The new base needed `go mod download` once, unsandboxed. Never push to the gist. 2026-09-19 13:40: post draft presenting sound mode (opening A: 'TypeScript accepts this program, and it crashes'; thesis 'what it enables'; closing section 'Are sound type systems better for LLMs?') committed as 69bbc20de49 at examples/sound-mode-post-draft.md, with four placeholders for the user (keynote speaker, credits, fork visibility before the install line, Reason-to-mlx URL). The user decided to keep the repo private for now and think about what to do with the project; `git push origin main` (1 commit) is theirs to run. Effect case list for analysis: ledger/13. 2026-09-19 13:55: the user asked to push everything into main, so the design documents (.workplace/docs, incl. the 31 scratchpad measurement reports copied to docs/scratch-reports), this plan, and the dogfood harness scripts and configs are now TRACKED in the repo, force-added in place under .workplace/ (the global gitignore still hides new untracked files there). Excluded: .workplace/dogfood/results (14 MB raw JSON), .workplace/tools (Go toolchain), .workplace/worktrees (other checkouts).
Repository: /home/me/workplace/davesnx/typescript-mode-sound (fork of microsoft/TypeScript; remotes: `upstream` = microsoft/TypeScript, `origin` = github.com/davesnx/typescript-mode-sound)
Branch: main (since 2026-09-19; `sound-mode` is an old pointer) (from upstream/main 5c2f7abf17 "Update to Go 1.27 (#63902)", 2026-09-17)
Worktree: main checkout; no task worktrees

## Objective

Prototype a `sound` compiler mode, stricter than `strict`: Hindley-Milner style
inference with nominal records and enums, implemented in Go inside `tsc/`, with
accurate tests. Sound mode may reject code that `strict` accepts.

## Decisions

- 2026-09-17 pivot (user): the HM-first design (`sound-mode-design.md`, council
  memo `sound-mode-council-decision.md`) was too rigid for TypeScript. Study
  the unsoundness topics first with a council, then one designer proposes a
  sound plan taking the opposite trade-off from TypeScript's recorded design
  decisions. Implementation waits for that plan.

- Fork target is microsoft/TypeScript main, not microsoft/typescript-go. Module path is `github.com/microsoft/TypeScript/tsc` (go.work with `tools/`). The
  Go compiler (TypeScript 7) lives in `tsc/` of the main repo; typescript-go is
  closed and archived in September 2026.
- Blobless partial clone (`--filter=blob:none`): full history, blobs on demand.
- Go 1.27.1 lives in `.workplace/tools/go`; caches in `.workplace/tools/`.
  Source `.workplace/tools/env.sh` before any `go` command.
- Only the parent session performs Git writes. Nothing is committed yet.
- Sandbox quirks: `$TMPDIR` is unset in sandboxed shells; the dcg hook blocks
  `rm -rf` and `mv` under `$HOME`; the sandbox masks `.vscode`/`.gitmodules`
  in the cwd, so a few git commands need to run unsandboxed.

## Work items

| ID | Item | State | Owner | Owned paths | Depends on |
|----|------|-------|-------|-------------|-----------|
| W0 | Fork + Go toolchain + green `go build ./...` in tsc | verified | parent | repo root, `.workplace/tools` | - |
| W1 | Literature research: HM + subtyping + nominal types for TS soundness | verified | child research-lit | `.workplace/docs/research-hm-sound.md` | W0 |
| W2 | Codebase survey: option plumbing, checker entry, diagnostics, tests, lint | verified | child tsgo-survey | `.workplace/docs/tsgo-integration-survey.md` | W0 |
| W3 | TS feature catalog vs. soundness, library impact | verified | child ts-features | `.workplace/docs/ts-features-soundness.md` | W0 |
| W4 | Design doc synthesis | ready-for-verification | child design | `.workplace/docs/sound-mode-design.md` | W1-W3 |
| W5 | Council review of design v1; revise | verified | parent + council | design doc | W4 |
| W6 | Go implementation `tsc/internal/sound/` + option + tests | queued (deferred: scope set by W9) | child(ren) impl | `tsc/internal/sound/`, option decl files | W5 |
| W7 | Parent verification (build, vet, fmt, lint, tests) | queued | parent | - | W6 |
| W8 | Unsoundness council: 5 studies (mutation/variance incl. #33911, escape hatches any/as, spread/intersection #28234 #50559, inference, typed exceptions) | verified | 5 children | `.workplace/docs/unsoundness/0[1-5]-*.md` | - |
| W9 | Design v2: sound plan with the opposite trade-offs, not bound to HM | verified (revised after council v2, 1276 lines) | child designer2 | `.workplace/docs/sound-plan-v2.md` | W8 |
| W10 | Council review of plan v2 (soundness, implementation, adoption); revise | verified (memo `sound-plan-v2-council-decision.md`; one follow-up correction pending) | parent + 3 children | plan v2, decision memo v2 | W9 |
| W11 | Phase 1 implementation: step 1 option plumbing (`Sound Tristate`, parse arm, decl entry, `c.sound`, strict family forced, help baseline) | verified (go build, vet, go test ./... 0 FAIL, dprint clean; hereby lint 0 issues) | child impl-plumbing + parent | `tsc/internal/core/compileroptions.go`, `tsc/internal/tsoptions/{parsinghelpers,declscompiler}.go`, `tsc/internal/checker/checker.go` (NewChecker flags only), `tsc/internal/diagnostics/extraDiagnosticMessages.json` + generated, `tsc/testdata/baselines/reference/tsc/commandLine/help-all.js`, `tsc/internal/tsoptions/*_test.go` | W10 |
| W12 | Phase 1 gates: trust boundary rule, method contravariance, array invariance, union-write intersection, `as never`, `catch (e: any)`, `Spread<L,R>`; paired `// @sound: true,false` tests | verified (parent: go build, go vet, go test ./... exit 0, dprint clean, hereby lint 0 issues, e2e probe) | child impl-gates | `tsc/internal/checker/{relater,checker}.go` gate sites, `tsc/testdata/tests/cases/compiler/sound*.ts`, baselines | W11, W10 revision |
| W14 | Soundness ledger: complete inventory of TypeScript unsoundness with verified probes and cooperative fixes, 4 slices + real-project dogfood of the current `--sound` binary | verified (5 docs, all probes verified by authors; parent read summaries) | 5 children | `.workplace/docs/ledger/*.md` | W12 |
| W15 | Sound plan v3: every hole fixed or explicitly justified, realism assessment across the board | verified as v3.10 (6028 lines; final) | child designer3 | `.workplace/docs/sound-plan-v3.md` | W14 |
| W16 | Council on plan v3; iterate until realistic | verified (v3.1 written, 2594 lines; memo `sound-plan-v3-council-decision.md`) | parent + 3 children | plan v3 | W15 |
| W17 | Root-cause zod 1386 s / 209 GB under `--sound` (read-only, pprof) | verified (scratchpad/perf-zod.md: amplifier is the invariance error-elaboration fallback relater.go:3363-3374 plus type-name rendering; suppressing it gives 9.2 s / 3.97 GB with all gates; 2x budget needs an invariant type-argument pre-check) | child perf | scratchpad only | W12 |
| W18 | Performance design spike: make method contravariance and array invariance affordable on zod-class libraries, or quantify the sub-flag trade-off (scratch builds only) | verified (scratchpad/perf-design.md: R1-R4 give zod 2.21 s / 812 MB, 0 new TS2589/TS2859 on all five; method gate free in R3 form; array gate is the cost and the value) | child perf-design | scratchpad only | W17 |
| W19 | Council v4 on plan v3.2: realism across the board, adversarial witnesses, adoption | verified (memo `sound-plan-v4-council-decision.md`; verdict: not yet realistic; v3.3 after W20) | parent + council | plan | W18, user doc |
| W20 | Spike: syntactic declaration-site variance under sound (closes the R3 store.ts hole?) + tuple-to-array fix; measured on five projects | verified (scratchpad/perf-variance.md: synvar closes store.ts, G3/G5, Box<T>, fluent builders; 0 false positives; zod 0.17 s vs 0.18 s base; replaces R3; tuple-to-array fix included) | child perf-variance | scratchpad only | W19 attack |
| W21 | Council round 5 on plan v3.3: adoption re-measured on the synvar build, adversary round 2, realism judgment | verified (memo `sound-plan-v5-council-decision.md`; Node/React/CLI met; libraries close; v3.4 next) | parent + 3 children | plan | W20 |
| W22 | Dogfood round 2 on unmeasured kinds (monorepo with project references, allowJs-heavy, Nest/Angular) + final judge pass | verified (ledger 06: monorepo 1.9/1000; JS/JSDoc 45-49/1000 from strict family; arrid stack overflow on 4/45 packages; decorators fine; types-only no-op) | child dogfood2 | scratchpad + `.workplace/docs/ledger/06-*.md` | W15 v3.4 |
| W23 | Spike: R4 identity stack overflow + array-gate cost on monorepo packages (zod-validator, capnweb, zod-openapi) | verified (scratchpad/perf-arrid.md: fresh-Relater bypass of all guards; bounded nested identity + Array out of variance table + variance work budget; 0 crashes, 44/45 in budget; any[] exemption withdrawn) | child perf-arrid | scratchpad only | W22 |
| W24 | Plan v3.6 done; final judge pass (round 7) | verified (memo `sound-plan-v7-council-decision.md`: not yet; six implementation/measurement gaps) | designer3 + judge | plan | W22, W23 |
| W25 | v3.7 text fixes (hono 125; item 9 relabeled emulated; status note) | verified (v3.7, 5278 lines) | designer3 | plan | W24 |
| W26 | Spike: build the value-flow relation (sixth relation) in the scratch compiler; measure zod, hono, 45 packages, five projects; then per-file level and Increment 2 value-flow half | verified (scratchpad/spike-sixth.md: built, 17 sites; zod 44, hono 57, fastify 2, redux 14, zx 8; spec 153 to 66; zod-openapi spec regresses; Increment 2 +20 with 11 FP from nested freshness) | child spike-sixth | scratchpad only | W24 |
| W27 | Spike: zod-openapi lever one (array invariance only for sound-reachable element types) + eOPT scoping through mapped types | verified (spike-reach.md: redux 19 to 8 via syntheticOrigin + symmetric scoping; neither lever recovers zod-openapi spec; lever one retracted) | child spike-reach | scratchpad only | W26 |
| W28 | Spike: relation-keyed maybeKeys/relationCount + per-level freshness flag (Increment 2 prerequisite) | verified (spike-fresh.md: widening at checker.go:20690 strips freshness; 86-line memoised-copy carrier; Increment 2 +12, 0 FN; cache keying not needed) | child spike-fresh | scratchpad only | W26 |
| W29 | Plan v3.9; round 9 judge verified (memo `sound-plan-v10-council-decision.md`: realistic for everything built and measured; four scoped remainders) | designer3 | plan | W26 |
| W30 | v3.10 housekeeping (seven-sites leftovers, F.10 cross-ref, generator question in §0, zx 7) | verified (v3.10, 6028 lines) | designer3 | plan | W29 |
| W31 | Review the user's design (gist 8c5801f9c04342bcb51053dab4bd76b1, copy at `.workplace/docs/user-design-gist.md`) against plan v3.10: soundness verification, cost measurement, coherence mapping | verified (three reviews; memo `sound-plan-v11-council-decision.md`) | 3 children | scratchpad, `.workplace/docs/user-design-review/` | user doc |
| W32 | Plan v4 on the user's 15-point spine, folding v3.10 evidence and mechanisms; challenge where evidence says so | verified as v4.1 | designer3 | `.workplace/docs/sound-plan-v4.md` | W31 |
| W33 | Judge plan v4 against the gist, memo v11 and the cost review (sentence preservation, decision fidelity, numbers, pasteable text) | verified (judge-v4.md: six text fixes; memo v11 S12 corrected) | child judge-v4 | scratchpad | W32 |
| W34 | Plan v4.1: six judge fixes | verified (1016 lines; parent byte-check of the 15 code blocks and S-paragraphs) | designer3 | `.workplace/docs/sound-plan-v4.md` | W33 |
| W35 | Review the user's design v2 (23 rule groups, 69-source coverage; snapshot `.workplace/docs/user-design-v2/`, source worktree `.workplace/worktrees/sound-mode-contract/`, another session's; do not touch its git) | verified (three reviews; memo `sound-plan-v12-council-decision.md`) | 3 children | `.workplace/docs/user-design-review-v2/` | user docs |
| W36 | Plan v5 on the user's 23-point spine | verified as v5.1 | designer3 | `.workplace/docs/sound-plan-v5.md` | W35 |
| W37 | Judge plan v5 against revision 2, memo v12 and the reviews | verified (judge-v5.md: close; five text fixes) | child judge-v5 | scratchpad | W36 |
| W38 | Plan v5.1: five judge fixes (eOPT/checkJs/skipLibCheck paragraph restored, headline totals, item 12 blockquote, S19 attribution, S21 fields) | verified (v5.1, 2160 lines; parent byte-check passed) | designer3 | `.workplace/docs/sound-plan-v5.md` | W37 |
| W39 | Examples: `examples/sound-tour` (feature tour + rejected forms), `examples/effect` (Effect library), `examples/react-todo` (Vite + React); each type-checks under `sound: true` with `built/local/tsc`; commit and push after verification | verified; committed as a563c7aed9a; pushed to origin/sound-mode 2026-09-18 19:53Z | 3 children + parent | `examples/` | fbb1721b4f |
| W40 | Dogfood Effect's own source (Effect-TS/effect, packages/effect) under sound with the Phase 1 binary and the final scratch build; classify diagnostics; answer "does Effect itself compile under sound?" | verified (parent re-ran: 3 off / 1264 on / 2628 with synvar, no crash, 2 s; report ledger/07) | dogfood-effect | `.workplace/docs/ledger/07-dogfood-effect.md` | - |
| W41 | Increment A: array gate rework (Array out of variance table, element identity inside the asking Relater with nesting bound 1, fresh array-literal exemption); 6 new paired cases; wildcard-type decline (Finding A) added; `c.currentNode` order dependence through the relation cache remains (Finding B, documented in soundArrayDtsBoundary.ts, fixed by W47's value-flow relation) | verified; committed 5c96c0e23c4 (Unmeasurable site restored to upstream; identity bound only in the array rule) | impl-checker | `tsc/internal/checker/**`, `tsc/testdata/.../sound*` | a563c7aed9a |
| W42 | Spike: rule excluding phantom optional members from syntactic variance (D-EFFECT-1); measured on Effect, zod, hono, commander, preact in a scratch copy; phantom rules rejected (0-4 relief, unsound); R-d + condany + condtuple adopted (D-CONDVAR); propagate link rejected in every form (one-level variant: zod 0.19 s to 20 s with a TS2589 capacity failure); port notes in ledger/08 §13 | verified (parent read §0/§11-13; numbers to be re-verified at the W46 port through the harness) | spike-phantom | `scratchpad/phantom/`, `.workplace/docs/ledger/08-spike-phantom-variance.md` | - |
| W43 | Dogfood harness: `.workplace/dogfood/measure.ts`, `compare.ts`, corpus pins (15 projects), reference labels phase1-off/phase1-on/r5-final; strict typecheck exit 0; all recorded numbers reproduce (Effect 3/1264/2698, zod 115, hono 86 shipped / 82 r5, 45 build configs 38, 44 spec configs 47) | verified (parent inspected files and results) | harness | `.workplace/dogfood/` | - |
| W44 | Increment B: R1 bounded elaboration fallback and R2 cached-failure reuse (reach `structfallback`, `recheckfailures`), always on under sound; acceptance: zod finishes under the 600 s harness limit (Phase 1 times out; r5 gives 122 with these two alone) | running | impl-checker | checker | - |
| W45 | Increment C: eOPT scoping by property origin (`syntheticOrigin`, reach `eoptorigin`, `eoptscope`), with the self-set guard (D-EOPT) | verified; committed d136f46424f (two paired cases; parent applied one lint fix) | impl-checker | checker | - |
| W46 | Increment D: syntactic declaration-site variance (synvar.go), variance work budget 500 (`varhard`), conditional check-clause treatment per D-CONDVAR (adopted: unmeasurable + condany + condtuple; port notes in ledger/08 §13); reference label `phantom-incD` from the spike binary | verified; committed 033e9796e7d (synvar.go 640 lines; 11 paired cases incl. the 8 decision cases under plain --sound; parent applied 3 mechanical lint fixes; budget must be charged on entry, before the relation cache probe, or it is not a bound) | impl-checker | checker | - |
| W47 | Increment E: E1 value-flow relation per call site (soundvf.go; resolves Finding B, target-declaration boundary), E2 freshness carrier (fresh tree), E3 mutable property invariance (Increment 2, `propinv`); three commits; references phantom-incE1/E3 and a fresh-tree build | E1 verified and committed 4c03d834c57 (soundvalueflow.go 230 lines; 13 sites; second reporting pass for arguments; `arrreach` kept on soundness-precision grounds; `eoptspread` ported but measured inert, to be kept or removed by a targeted case in E2; parent applied 5 mechanical lint fixes); E3 verified and committed 0787f6ec960 (relater.go +69; four paired cases; `any`-only pass; seven variance baselines and three elaboration baselines changed in chain text only); E2 verified and committed 38f41dd3a1d (carrier as a memoised copy with ObjectFlagsSoundFreshReturn bit 31; three paired cases; hono 84 to 81, nothing added elsewhere); E2b verified and committed ecfd17cf9e1 (messages 100074 property, 100075 array; 25 baselines chain text only; tuple rule has no element pair to name) | impl-checker | checker | - |
| W48 | Increment F: `inferred` trust tier for JS files (D-JS-TIER: site-level exemption; boundary half already true; strict half documented as a limitation) | verified; committed 645b3c6cacf (commander 204 to 195, preact 487 to 477, all removals in .js files and all sound-gate codes; the 686 estimate was the ceiling, 19 the effect) | impl-checker | checker | - |
| W49 | Update `examples/sound-tour` and READMEs for the new gates (all seven increments; TS100074/100075; trust boundary paragraph; vendor.d.ts boundary side; 13 rejected sites) | verified (parent re-ran with the final binary: accept 0, 13 rejected matching the README table, baseline 0, effect/react 0, dprint 0); committed 8276eebf1d8 | examples-update | `examples/` | - |
| W50 | Read-only classification of Effect's 32 property-invariance additions (E3): 5 true positives (Node.onNodeRemoved public hook, two OTLP encoders writing a frozen array into a mutable slot, BigInt.between writing an unbranded bigint), 21 false positives (18 phantom variance markers `(_: never) => A`, 3 freshness shapes), 6 cascades; Rule P lifts 18, Rule S 3, Rule A 1; all maintainer changes take Effect 2,050 to 2,019 | verified | classify-effect | `.workplace/docs/ledger/09-effect-property-invariance.md` | - |
| W51 | Property-rule refinements: Rule P (uninhabited-parameter exemption, sound: an uncallable function's type argument is unobservable), D-OPT-INV (optional `missing` vs `undefined` normalised), measured Effect −19 (18 markers + Brand.checks? via D-OPT-INV) and hono-middleware −1 (session), nothing added, true positives and cascades untouched | verified; committed 8beee40b4ae (relater.go +46; two paired cases; the optional case pins the accepted direction, red on the W48 binary with TS100074, green after) | impl-checker | checker | 8276eebf1d8 |
| W52 | Read-only investigation: esbuild-transpiler node.ts(12,7)/wasm.ts(33,7) reject with identically printed generic signatures; cause: not the identity check; (Cause 2) inference-instantiated source signature binds T to the whole parameter type when a mapped-type alias is declared twice, so invariance fires on `TransformResult.mangleCache`, a type no value holds; (Cause 1, latent) eOPT scoping gives `X | missing` inside and `X | undefined` from .d.ts, so identity never holds for optional properties at depth; four `readonly` keywords clear both sites on the maintainer side | verified | classify-effect | ledger/09 §6 or ledger/11 | - |
| W53 | Fix the two ledger/11 defects: (A) under sound, try the positional type-parameter mapping as an accepting witness before upstream's inference for same-arity generic signatures (adds a witness, never removes one); (B) in the identity relation under sound, normalise optional properties' `undefined`/`missing` at every depth; expected hono-middleware −2, nothing else | running: both fixes written by impl-checker (positional witness via `instantiateSignatureEx(eraseTypeParameters: true)` in signatureRelatedTo; optional `undefined` stripped in compareProperties under sound); verified; committed 0484819f806 (three paired cases; parent edit: the witness returns the comparison's own Ternary). The two esbuild sites did NOT lift and that is correct: the package's vendored esbuild types are stale (no `absPaths`, no `mangleCache`), so the twin `transform` types genuinely differ; ledger/11's Cause 2 describes upstream's inference path, not the identity question the property rule asks. Reclassified as true positives by rule (maintainer fix: four `readonly`) | impl-checker, impl-checker-2 | checker | 8beee40b4ae |
| W54 | Candidate (not started): mechanical non-sound differential. Build the upstream base (5c2f7abf173) and run the harness with sound OFF on the full corpus for both binaries; the (file,line,col,code) sets must be identical. Motivation: two ungated paths were caught only by review (Increment A's Unmeasurable site, Increment D's `any` pass); the baseline suite did not cover them. PASS at 8beee40b4ae (ledger/12): upstream 5c2f7abf173 (sha 33497b5d) vs fork (sha 535e44fd), sound off, 15 projects + 4 examples: 552 diagnostics each side, zero unique keys, zero capacity/crash/timeout, no slowdown (medians of 3 on the four largest deltas: −0.4 to +2.9 percent). Only difference: upstream rejects tsconfigs that set `"sound"` (TS5023), the option itself. Worktree `.workplace/worktrees/upstream-base` (detached at 5c2f7abf173) kept for re-runs; removal needs the user's say-so. Re-run at W53 (0484819f806) and at W55 (fab3d53e151): PASS both times, 14 projects, 545 each side, zero unique keys | verified | nonsound-diff | `.workplace/dogfood/`, ledger/12 | - |
| W55 | HOLE: writable property is a covariant occurrence in the syntactic variance table (synvar.go:335), so `Box<Dog>` into `Box<Animal>` with writable `value` is accepted (found by W53's hazard-control construction). Fix: writable data property = invariant occurrence; readonly/accessor/method unchanged; uncallable marker property counts as readonly (Rule P at the table level); `.d.ts` generics keep the probe. Measure cost (perf-variance §6 recorded +8 on hono for `synvarprop`); measured: hono 81 to 84 (websocket.ts(34,3) writable private `#init: WSContextInit<T>`; context.ts(735,7) and (746,31) writable optional `status` in `ResponseInit<T>`: all true positives by the rule, maintainer fix `readonly`), Effect 2,031 to 2,043 (+17 −5, all read: Pool.ts 8 true positives, `PoolItem<A,E>` is a mutable linked list with writable `availablePrevious/Next` passed as `PoolItem<unknown, unknown>`; arbitrary/schema.ts 2 true positives, writable function-typed `Compiled<A>.generate`; Queue.ts 2 TS2636 plus the 5 column-moved sites in Channel.ts/EventLogRemote.ts share one cause: `Enqueue.Variance._A: Types.Contravariant<A>` is `(_: A) => void`, writable AND callable, so Rule P cannot exempt it; true by rule, phantom in practice; maintainer fix `readonly _A` clears all seven, and Effect already writes `readonly` on the enclosing `[EnqueueTypeId]` property), effect-tests 6,502 to 6,514, wall times unchanged (zod 0.17 to 0.18 s, Effect 2.18 to 2.23 s), zod and all others unchanged; index signatures left covariant (the structural rule has no index-signature gate: remaining gap); marker exemption via `soundPropUninhabitedMarker` on the resolved property type behind a syntactic candidate filter | verified; committed fab3d53e151 (synvar.go +57/−14; two new paired cases; W53's accepted control now rejected as intended) | impl-checker-2 | checker | 0484819f806 |
| W13 | Increment 2: mutable property invariance (fresh-literal and .d.ts exemptions, methods non-writable, readonly-override rule, `T[K]` writes) + seven-idiom regression | queued | child | `tsc/internal/checker/relater.go`, tests | W12 |

## Findings from W40 (Effect dogfood, 2026-09-18, `.workplace/docs/ledger/07-dogfood-effect.md`)

- D-EFFECT-1 (revised 2026-09-18 22:40, ledger/08): the cause is NOT the phantom optional members. Syntactic variance marks a type parameter invariant when it occurs in a conditional type's check or extends clause, and invariant is definite (no structural fallback); Effect's `EffectUnify<A>`/`ChannelUnify<A>` helpers have exactly that shape, so every `[Unify.unifySymbol]` and `Symbol.iterator` diagnostic and 42 TS2636 follow. Phantom rules R-a/R-b/R-c remove 0 to 4 of 2,698 and are unsound against one witness (c8: a `.d.ts` factory promises the member). `synvarcondskip` (skip such occurrences) removes 1,364 but is unsound (c3/c4/c8 accepted). Under evaluation: R-d, mark the parameter Unmeasurable so the relater falls back to structural comparison, which is TypeScript's own treatment of conditional types in variance measurement; expected to reject c3/c4/c8 and clear the TS2636.
- D-HARNESS (2026-09-18 23:06): the final measured design depends on two env values the reach scripts always set and the scratch binary defaults do not: `SOUND_ARRID_DEPTH=1` (array identity nesting bound; binary default 3) and `SOUND_VARCAP=500` (variance work budget; default 2000). With the defaults fastify-demo and redux-app give 2/2 instead of 1/8. Port these as named constants with those values. Recipe to reproduce r5-final: `SOUND_OFF=structfallback,recheckfailures SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard,vf,tuparr,eoptscope,eoptorigin,eoptspread,arrreach SOUND_ARRID_DEPTH=1 SOUND_VARCAP=500`. Also: a reused `--tsBuildInfoFile` path replays and falsifies timings (Effect 2.18 s to 0.33 s); the harness now uses a unique path per invocation.
- D-CONDVAR (DECIDED 2026-09-18 23:30, ledger/08 §11-§13): a type parameter occurring in a conditional type's check or extends clause is Unmeasurable (structural fallback, with the Independent-to-Bivariant lift so `typeArgumentsRelatedTo` does not skip the argument); `any` keeps its free pass in the unmeasurable branch (`condany`); a tuple wrapper `[T]` inside a check clause is not a storage slot (`condtuple`). Rejects witnesses c3/c4/c8, which plain TypeScript accepts (its conditional relation accepts check types related in either direction; new unsoundness source for the user's list). Measured: hono 82 to 79, Effect 2,698 to 2,019, zod 115, commander 2, preact 486 unchanged, no timing cost. Plan §F.4's skip position withdrawn. Remaining known cost: 21 TS2636 on Effect's iterator helpers, cleared only by propagating the fallback flag through referenced variances, which is rejected: it hangs zod (four non-recursive one-line helpers each hang alone; one-level variant is a 130x slowdown plus a TS2589). Root cause is relater-side: the structural-fallback path has no work budget, so one widely referenced flagged helper turns every comparison into a structural walk. A budget there is a separate future spike (would be worth about 550 Effect diagnostics). W46 ports the adopted package.
- D-ACCEPT (2026-09-18 23:50): acceptance policy for the port. Each intermediate increment is gated on the reference scratch binary run at the increment's own switch set (harness label `r5-<inc>`): identical (file,line,col,code) sets on every project that finishes, and no new crash, capacity diagnostic or timeout against `phase1-on`. Counts may rise against Phase 1 by construction (Increment A: hono 86 to 112, zx 9 to 13; identity rejects more than the mutual-assignability table did) and come back down in the later increments (r5-final hono 82). Only the last increment is gated on `r5-final`. zod is not measurable before R1/R2 (times out on every build without them; with them alone 122 with 5 capacity diagnostics, 6.5 s).
- D-R2 (2026-09-19 00:30): R1 (no forced structural re-comparison after a variance failure under sound) ported as is; it removes no elaboration because a re-walk that passes under `varianceCheckFailed` is discarded anyway. R2 as measured in the reach tree (cached failure authoritative, no re-walk when reporting) strips the elaboration chain from nearly every sound-mode report, because the reporting pass is always a cache hit; rejected for message quality. R1-only gives zod 120 entries in 10.4 s versus 122 in 9.0 s with R2; the 2 extra entries are DUPLICATE emissions at two sites (an elaborated copy plus a bare copy, a reach-tree defect that r5-incB also shows), not verdict flips: key sets are identical. Adopted anyway: R2', cached verdict authoritative under sound (closes the in-principle false-accept when a reporting re-walk passes where the cache said fail), re-walk still run for elaboration text only. Expected: key sets identical to r5-incB, 120 entries on zod (duplicates gone), chains as in Phase 1, zod about 10 s. Fallback if R2' misbehaves: R1-only, which passes the gate. R2' measured 2026-09-19 00:45: key sets identical to r5-incB, zod 120 entries (duplicates gone), 6.8 to 9.5 s; parent re-verified (suite 0 FAIL, examples, corpus). Then R1's message cost surfaced: the chain for `Inv<Dog>` to `Inv<Animal>` loses the member path (`Types of property 'consume'...`). R1b adopted: explanation walk allowed at the outermost level only (Relater flag `soundExplaining`), nested explanations take the early exit; full member path restored on the headline diagnostic, nested case pinned in `soundElaborationNested.ts`; zod 8.7 s, same five capacity sites. Committed in 3445addb1fe.
- D-EOPT (2026-09-19 01:30, W45): exactOptionalPropertyTypes under sound is forced program-wide and then SCOPED by property origin: a property whose origin declaration (following mapped-type origins through `syntheticOrigin`) is in a `.d.ts` behaves as with the option off, symmetrically (add `undefined` instead of `missing`, and `-?` strips `undefined` too); an unreadable origin counts as sound-tier. Guard the reach tree lacks: scoping applies only when sound mode is what turned the option on (`soundScopedExactOptional`); a project that sets eOPT itself keeps TypeScript's ordinary rule everywhere. `eoptspread` not ported (measured inert, spike-reach §2). Worth: 18 eOPT diagnostics removed, 1 added (two-sided read cost, hono context.ts) on the corpus; Effect unchanged because it sets eOPT itself (the reference, lacking the guard, gains 1 there). Effect's 4 code differences against the reference (TS2739 instead of TS2322) come from Increment B's fuller elaboration, confirmed by measuring the B build.
- D-EOPTSPREAD (2026-09-19 03:00): the object-spread half of eOPT scoping (`eoptspread`, in the recorded r5-final switch set) is not shipped. Measured inert by spike-reach §2 (five projects, 45 configs) and by three targeted constructions in E1/E2 (lib-origin optional spread written back; reads through spreads; spread that itself creates the optionality): identical diagnostics with and without it. A mechanism with no observable effect does not ship; the recorded r5-final numbers are unaffected because it never changed any of them.
- D-E2E3-ORDER (2026-09-19 03:00): the freshness carrier's flag has exactly one reader, E3's property-invariance rule, so E2 alone is unobservable. Order swapped: E3 first with the plain fresh-literal exemption, then E2 with tests that show which rejections the carrier lifts (spike-fresh §5.1: eight of eleven false positives).
- D-UNKNOWN-PROP (2026-09-19 03:20, E3 review): the reach tree's property-invariance check passes `any` OR `unknown` on either side ("the ordinary any-escape"). For `unknown` that is the S3 widening hole itself (`{x: string}` into a mutable `{x: unknown}`, then `t.x = 42`, then `s.x.length`): no `any`, no `as`, no `.d.ts`. Decision: only `any` passes; `unknown` is subject to the rule. Deviates from the measured design; cost measured at the E3 port (movement against the incE3-on run reported per project with verdicts). Also approved: plan §B.7's dedicated invariance diagnostic for the property and array rules (E2), since the invariance failure now stops the chain at "Types of property 'x' are incompatible" without a reason.
- D-JS-TIER (2026-09-19 05:10, W48): the `inferred` tier (plan v3.10 §A.2) was never built in the scratch trees; first implementation from plan text. (1) Boundary half stands and needs no code: a `.js` declaration consumed from `.ts` is governed like a checked declaration (a `.ts` site passing `Dog[]` into a JSDoc `Animal[]` parameter is rejected). (2) Inside-the-file half is a SITE choice, not a gate read: a value-flow site located in a JavaScript file selects the ordinary assignable relation regardless of the target, and the source-side syntactic gates (100070-100073) do not fire on JS nodes; the relater stays a pure function of (relation, types), so E1's purity is kept. (3) Strict-family half NOT implemented: strict options are checker-wide and shape every type; under sound a `checkJs` project's JS files get the strict family exactly as `strict: true` + `checkJs` gives them in TypeScript today; remedy is the project's. Corpus coverage exists: commander (202 of 204 diagnostics in .js) and preact (484 of 487); the exemption removes the sound-gate share, the strict-family share stays.
- D-RULE-P (2026-09-19 06:10, ledger/09): adopted. Property invariance does not apply when the target property's type has only call signatures, each with a `never` parameter (Effect's `Variance._A: (_: never) => A`, Channel's `_OutDone`). Unobservable type argument; `never` cannot be produced except by `as never` (banned), ambient `declare` (trust boundary) or unreachable narrowing. Future candidates, not built: Rule S (freshness through `Object.assign(<fresh>, ...)` and a fresh literal in a covariant type argument; 3 sites), Rule A (`any` at depth in the identity walk; 1 cascade site).
- D-GENSIG-WITNESS (2026-09-19 07:10, ledger/11): assignability of generic signatures is existential over the source's instantiation; upstream tries one candidate found by inference, which can mis-bind when a mapped-type alias is declared twice. Under sound, the positional type-parameter mapping is tried first as a second accepting witness; suppressing invariance during inference-unified comparisons was rejected because `<T>() => Box<T>` into `<T>() => Box<T | undefined>` with a writable property is a real hazard. Shipped in 0484819f806; it fixes the assignability path (ledger/11's exact-copy repro passes) but not the hono-middleware sites, whose vendored esbuild types are a stale snapshot; identity there is a true positive (ledger/11 §7).
- D-OPT-INV-DEPTH (2026-09-19 07:10, ledger/11): D-OPT-INV generalised into the identity relation so `X | missing` versus `X | undefined` on an optional property is not a difference at any depth; latent on this corpus (hono-middleware sets eOPT itself), active for a project that does not.
- D-EFFECT-2 (open): method contravariance on a sound-compiled interface whose methods take the self type (`annotate(a: Bottom<this["Type"]>)`) makes `out T` invariant and breaks the `Top` supertype pattern: 1205 diagnostics in Effect's Schema hierarchy, mostly cascades of one declaration (`Schema.ts:156`). No local rewrite; a major-version API change or an `UnsafeVariance<T>`-style opt-out is needed. Consumers are exempt through the `.d.ts` trust boundary (platform/browser via shipped declarations: 2 diagnostics). Effect<A,E,R> itself, being pipeable with free-function operators, is untouched.
- Small true positives a maintainer would fix: `pollUpTo`/`Struct.keys` return mutable arrays (return ReadonlyArray); 7 `Array.from` sites need an element type; 5 spread-into-generic returns need an honest return type; 8 `as never` sites in the generator driver need a documented opt-out.
- Not measured: platform/node, sql/*, ai/* (need the full pnpm workspace); Effect v3.

## Final gate (2026-09-19 05:40, binary sha 6ac5a04e = HEAD 645b3c6cacf, label `final-w48` vs `r5-final`)

| project | r5-final | final | attribution |
|---|---|---|---|
| zod | 115 | 116 | +3 property invariance (Increment 2, recorded); 0 capacity (r5 had 0 too); 0.18 s |
| hono | 82 | 81 | D-CONDVAR 79, +5 property invariance, −3 freshness carrier |
| fastify-demo | 1 | 1 | identical |
| redux-app | 8 | 8 | identical |
| zx | 10 | 11 | +1 property invariance (recorded) |
| hono-middleware (45 build configs) | 38 | 41 | +3 property invariance: esbuild-transpiler node.ts(12,7), wasm.ts(33,7) (`typeof import("esbuild")` into a sound-declared `EsbuildLike` whose `transform` prints identical on both sides: identity precision to check), session index.ts(85,15) (`maxAge?: number` vs `maxAge?: number | undefined`: `missing` vs `undefined` on an optional property, cannot cause a wrong-typed read: D-OPT-INV candidate) |
| commander | 204 | 195 | −9 inferred tier (all .js) |
| preact | 486 | 477 | −10 inferred tier, +1 property invariance, 23 code differences (Increment B elaboration: TS2740/2741 instead of TS2322/2345) |
| nest-starter, class-validator, dt-semver | 0, 59, 0 | 0, 59, 0 | identical |
| effect | 2,698 | 2,050 | −683 D-CONDVAR, +32 property invariance (W50 classifying), 4 code differences (B), 1 key eOPT self-set guard |
| effect-tests | 8,294 | 6,521 | −1,960 D-CONDVAR family, +187 (property invariance and B code differences; not individually classified) |
| effect-platbrowser-dts | 22 | 22 | 1 code difference (eOPT guard) |
| hono-middleware-spec (opt-in canary, 45 spec configs) | 47 + 1 timeout (zod-openapi) | 52 + the same 1 timeout | 0 crashes, 0 capacity; +5 property invariance: the 3 build-config sites above plus mcp memory.test.ts(285,68) and (362,59), a test mock `{ send: Mock<Procedure> }` bound to a variable and passed where a sound-declared `send: (eventId, message) => Promise<void>` is writable (true positive by rule; the mock pattern is Increment 2's known test-code cost). zod-openapi stays the one permanent named exception |

Zero crashes, zero capacity diagnostics, 14.8 s for the 14 projects (Phase 1: zod alone timed out at 600 s).

## Checks (canonical, from CONTRIBUTING.md and .github/workflows/ci.yml)

- `npx hereby build`, `npx hereby test`, `npx hereby lint`, `npx hereby check:format`
  (need `npm ci`; not yet installed).
- Raw equivalents used so far: in `tsc/`: `go build ./...` (passed, 2026-09-17,
  commit 5c2f7abf17, clean tree).
- Canonical checks that ran green on 2026-09-17 with the plumbing: in `tsc/`
  `go build ./...`, `go vet ./...`, `go test ./...` (0 FAIL); repo root
  `dprint check` on touched files (DPRINT_CACHE_DIR must point at a writable
  dir); `npx hereby lint` (0 issues; needs unsandboxed run, scratch TMPDIR,
  GOFLAGS=-p=16 because of a fork limit).

## Evidence, Phase 1 gates (2026-09-17, parent run)

Built `tsgo` from the working tree; probe `scratchpad/e2e-parent/headline.ts`
holds six programs that crash at runtime today. `--noEmit --strict`: exit 0,
no diagnostics. `--noEmit --strict --sound`: exit 2 with TS100070 (union
write), TS2345 (array invariance), TS2322 (method contravariance), TS2322
(generic spread via `Omit`), TS100071 (`as never`), TS100072 (`catch (e: any)`).

## Performance finding (2026-09-17, scratchpad/perf-zod.md)

- Bisection on zod: method contravariance (relater.go:1574) is dominant,
  array invariance (relater.go:1326) secondary (200x); the other seven gates
  together cost 0.65 s. `c.currentNode` cache misses, variance probing,
  conditional-type instantiation and `exactOptionalPropertyTypes` are ruled out
  by measurement.
- Amplifier: relater.go:3363-3374 forces a full structural comparison when an
  invariant type argument fails while reporting errors (a heuristic from
  `strictFunctionTypes`, where invariance is rare); each failure renders both
  type names (83% of live heap). Suppressing the branch: 9.2 s / 3.97 GB, 113
  diagnostics; other four projects unchanged.
- Design requirement: invariant type-argument comparison must decide from the
  arguments alone and report them; the elaboration fallback must be bounded.
  Gate: TS2589/TS2859 must not appear under `--sound` when absent at baseline.

## Performance design (2026-09-17, scratchpad/perf-design.md)

- Under method contravariance alone, 81% of relation work is one variance
  measurement of `ZodType` (relater.go:1379) that now yields Invariant and
  compares every nested type argument in both directions; the gate decides
  the same questions with 15x the work.
- R1 bound the elaboration fallback (answer-preserving, relater.go:4098-4107
  discards a successful forced comparison anyway); R2 reuse cached failures
  while reporting; R3 method contravariance applies to relations, never
  inside `getVariancesWorker` marker comparisons (loses only ledger 03 G3,
  G5a, G5b, witnessed solely through a type parameter of the same generic);
  R4 mutable array/tuple invariance by element-type identity (stricter and
  cheaper; +27 true positives on zod, +4 on zx, all `any`-element arrays).
- Measured R1-R4, median of five: zod 2.21 s / 812 MB (base 0.29 s / 84 MB),
  hono 0.17 s, fastify 0.42 s, redux 0.72 s, zx 0.16 s; no new capacity
  diagnostics anywhere. Primary gate passes; 2x passes on the four
  applications, fails on zod (7.6x).
- Superseded 2026-09-18 by W20: syntactic declaration-site variance replaces R3; zod meets the 2x budget (0.17 s / 40 MB vs 0.18 s / 52 MB base); R1 and R2 remain required (69 s without them).
- If a sub-flag is ever needed it belongs on array/tuple invariance
  (`--soundArrays`, default on), not on the method gate. Land the sixth
  relation (value-flow sites only) and re-measure before deciding.

## Known gaps after Phase 1 gates (decide in Increment 2)

- Tuple invariance is enforced only on the inference path; concrete
  tuple-to-tuple assignability still goes through per-index structural
  comparison (child measured a 2-tuple write-through compiles with sound on).
- The array gate scopes the trust boundary by `c.currentNode`'s file, not by
  a target declaration like the method and union gates; needed to reach 0
  lib errors on an empty file (112 without it).
- Generic spread uses `Omit<L, keyof R> & R`; an optional key in a generic
  `R` is fully omitted from `L` (study 03 gap 1). Concrete spreads are exact.

## Verified state (2026-09-17 17:25)

- HEAD 5c2f7abf17 (upstream/main), branch `sound-mode`, all work uncommitted.
- Tracked diff sha256 3e7e19da3fdc10d7cce63d23ba2c41d8fc8e0915f4d0c37072f26130f10b8104;
  10 tracked files modified, 1 new Go test, 7 new compiler test cases, 50 new
  baselines (`git status --short` lists 69 paths).
- Checks on that exact state, in `tsc/`: `go build ./...` 0; `go vet ./...` 0;
  `go test ./...` 0 FAIL; root: `dprint check` on all touched Go/JSON files 0;
  `npx hereby lint` 0 issues in tsc and tools; `tsgo --strict --sound` rejects
  the six headline programs that `--strict` accepts.
- Committed as fbb1721b4f on 2026-09-18 after re-running every check on the identical tree.

## Remaining work

- Never push to the user's gist (user instruction 2026-09-18); the scratch clone has its push URL disabled.
- 2026-09-18: the user asked to push. Commit fbb1721b4f "Add sound mode: option plumbing and seven Phase 1 checker gates" (68 files, tsc/ only) pushed to origin/sound-mode after fresh go build, go vet, go test ./... (0 FAIL), dprint check and `npx hereby lint` (0 issues) on that exact tree. Documents under `.workplace/` remain local by the user's choice.
- Next-step options for the user (2026-09-18): (a) build the two unbuilt
  mechanisms as scratch spikes and start the production implementation of
  Phase 1' and Increment 2 in the working tree, uncommitted; (b) a Section H
  build-and-dogfood pass first; (c) stop at the design.
- W13 Increment 2: mutable property invariance per plan v2 §B row 2 and the
  seven-idiom regression file; decide tuple assignability invariance and the
  array gate's `c.currentNode` scoping.
- Plan v2 Phase 2 and 3 items (`.workplace/docs/sound-plan-v2.md` §I).
- Manual cleanup: remove the stray `ts-probe` directory at the repo root.

## Leftovers to clean manually

- `ts-probe/` at repo root: stray blobless probe clone; dcg blocked its removal.
  Excluded via `.git/info/exclude`. Remove with `rm -rf ts-probe`.

## Session references

- Claude Code session 28ed5a66-1169-4020-b407-317eee72d53a (2026-09-17)
