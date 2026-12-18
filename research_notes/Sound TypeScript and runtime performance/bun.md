# Bun: TypeScript types and runtime performance (17 December 2026)

## What does Bun do when running TypeScript, and which engine does it use?

### Takeaway
Ordinary `bun run` transpiles TypeScript into JavaScript without type checking; a type error need not stop execution. Bun runs JavaScriptCore, **not V8**, so an improvement attributed to Bun cannot by itself establish an improvement in V8.

### Cited Findings
- Bun explicitly says it runs TypeScript without checking types; its runtime transpiles files on the fly before executing them. [Bun TypeScript docs](https://bun.sh/docs/typescript); [runtime docs](https://bun.sh/docs/runtime)
- Its transpiler produces vanilla JavaScript with TypeScript annotations removed, e.g. `function Home(props: {title: string})` becomes `function Home(props)`. [Bun transpiler docs](https://bun.sh/docs/runtime/transpiler)
- Bun's engine is JavaScriptCore. The team's own explanation explicitly contrasts this with V8; supporting V8 APIs does not make V8 its engine. [Bun's V8 compatibility explanation](https://bun.com/blog/how-bun-supports-v8-apis-without-using-v8-part-1.md); [single-file executable docs](https://bun.sh/docs/compiler/executables#what-do-these-flags-do)
- The official AOT example has `const port: number = "3000";`: `bun run` removes the type and never checks it, whereas `bun compile` stops at this type error. Another AOT example passes a string from JSON to a `number` parameter and both `bun run` and compiled output print `6`, illustrating no runtime type enforcement. **These examples describe development-branch functionality, not the latest release.** [AOT docs](https://bun.sh/docs/compiler/aot#type-errors-stop-the-build); [types docs](https://bun.sh/docs/compiler/types#when-a-value-doesnt-match-its-type)

### Inferences
- Running erroneous TypeScript is a consequence of erased annotations and no default check; JavaScript operations still behave dynamically. Optional checking is a pre-execution gate, not proof that inputs always satisfy their declared types. [Bun TypeScript docs](https://bun.sh/docs/typescript); [checker docs](https://bun.sh/docs/runtime/check#check-before-you-run-build-or-test)

### Gaps
- `command -v bun` returned no path in this environment on 17 December 2026. No Bun binary was installed or downloaded, so there is **no local versioned scratch execution**; the execution conclusion above is from Bun's documentation.

## Do build, bytecode, executable, or strict checking change the answer in released Bun?

### Takeaway
The latest published stable release found is **Bun v1.4.5** (19 November 2026). Normal `bun build`, `bun build --compile`, and `--bytecode` do not turn TypeScript annotations into enforced runtime types or type-guided V8 optimizations; explicit `--check` invokes a static checker before the run/build/test.

### Cited Findings
- GitHub marks v1.4.5 as the latest published, non-prerelease release, published 19 November 2026; its release note describes a security release. [GitHub latest release](https://github.com/oven-sh/bun/releases/tag/bun-v1.4.5); [v1.4.5 release notes](https://bun.com/blog/bun-v1.4.5.md)
- Bun's bundler converts `.ts` and `.tsx` to plain JavaScript; it checks types only with `--check`/`check: true`, which fails the build before output. [Bundler docs](https://bun.sh/docs/bundler); [checker docs](https://bun.sh/docs/runtime/check#bun-build)
- In v1.4.5's **tag-pinned documentation**, `bun build --compile` embeds bundled code and the Bun runtime in a standalone executable. `--bytecode` moves JavaScriptCore's parsing/bytecode work to bundle time to improve startup, rather than using TypeScript type guarantees; its build-time bytecode optimizations are JavaScriptCore passes. [v1.4.5 executable docs](https://github.com/oven-sh/bun/blob/bun-v1.4.5/docs/bundler/executables.mdx)
- Bun shipped a built-in `bun check` in v1.4.3 (10 October 2026), described as a port of `typescript-go`; it only type-checks, does not emit JavaScript or declarations, and is not a sound/type-enforcing runtime. `bun run --check`, `bun build --check`, and `bun test --check` stop before execution/build/test on errors. [v1.4.3 release notes](https://bun.com/blog/bun-v1.4.3.md#bun-check-a-typescript-type-checker-built-into-bun); [checker docs](https://bun.sh/docs/runtime/check)
- Bun's suggested `tsconfig.json` includes `"strict": true`; this is TypeScript static checking configuration, not a Bun sound-runtime mode. `bun check` reads `tsconfig.json` and uses strict defaults if none exists. [TypeScript docs](https://bun.sh/docs/typescript#suggested-compileroptions); [checker docs](https://bun.sh/docs/runtime/check#without-a-tsconfigjson)

### Inferences
- Keep checker speed distinct from runtime speed: v1.4.3's comparisons of `bun check` versus `tsc` concern **static analysis time and memory**, not application execution speed. [v1.4.3 release notes](https://bun.com/blog/bun-v1.4.3.md#bun-check-a-typescript-type-checker-built-into-bun)
- A separate forked checker or build plugin could make type errors fail CI, but would not make JavaScriptCore or V8 trust TS annotations at runtime; Bun already includes an opt-in checker for that gate. [Bun checker docs](https://bun.sh/docs/runtime/check); [Bun transpiler docs](https://bun.sh/docs/runtime/transpiler)

### Gaps
- No binary available to independently test v1.4.5's rejection of `--aot` or default build output. Do not infer availability of a feature merely because it appears in the live, `main`-tracking docs.

## Is Bun implementing type-directed optimization or a TypeScript “sound mode”?

### Takeaway
**Yes, there is a real experimental type-guided AOT compiler in Bun's `main` branch**, but as of the latest published stable v1.4.5 it should **not be presented as a released feature**. It is not a sound TypeScript mode: it preserves JS behavior by guarding assumptions and falling back to slower code when the actual value disagrees with a type.

### Cited Findings
- Maintainer PR #45631, “Compile TypeScript to machine code ahead of time,” merged into `main` on **27 October 2026**. It says `bun build --compile --aot` / `bun compile` compiles to machine code without a JIT and reads TS types; the engine half is in `oven-sh/WebKit`. Its own description calls the feature experimental and says TypeScript is unsound on purpose (`any`, assertions, JSON, declarations); an unexpected value takes a guarded slow path rather than throwing for a type mismatch. [Maintainer PR #45631](https://github.com/oven-sh/bun/pull/45631)
- Current live documentation calls AOT experimental, explains that `bun compile` is shorthand for `bun build --compile --aot`, type-checks before writing an executable, and targets machine code at build time. Normal `bun run` and normal `bun build --compile` instead use the interpreter/JIT. [AOT docs](https://bun.sh/docs/compiler/aot)
- AOT does not enforce runtime types or convert values. Its compiler may use fixed-layout objects and direct property loads where it can prove them; a bad type can take a slower JS-equivalent path. It can use flow/inference on JavaScript too, so a soundness guarantee is neither its syntax nor its prerequisite. [Types and guards](https://bun.sh/docs/compiler/types); [maintainer PR #45631](https://github.com/oven-sh/bun/pull/45631)
- The maintainer's measurements **do not support an unconditional application-speed claim**: in seven server examples AOT improved first-second throughput, but warm JIT won by 7.1–22.9% on four of them and was about level on three; the author flags untyped npm dependencies, runtime-generated code, longer builds, and AOT compatibility differences. These are Bun/JavaScriptCore observations, not V8 benchmarks. [Maintainer PR #45631, “Servers” and “Where it loses”](https://github.com/oven-sh/bun/pull/45631); [AOT compatibility docs](https://bun.sh/docs/compiler/compatibility)
- **Release boundary:** GitHub's comparison `bun-v1.4.5...main` lists the #45631 AOT merge commit `8d5672c552` among commits ahead of v1.4.5; v1.4.5's tag-pinned executable docs have the bytecode section but no AOT section, whereas live docs do. Thus documentation on `main` is ahead of the latest stable release. [GitHub tag-to-main comparison](https://github.com/oven-sh/bun/compare/bun-v1.4.5...main); [v1.4.5 executable docs](https://github.com/oven-sh/bun/blob/bun-v1.4.5/docs/bundler/executables.mdx); [live executable docs](https://bun.sh/docs/compiler/executables#ahead-of-time-compilation)
- AOT's limits matter for any “sound mode” analogy: its docs say ordinary TS checking follows the project's config and that unreachable functions, JavaScript files, excluded files, and some computed imports can escape build-stopping TS errors; `bun test --aot` treats type errors as warnings. [AOT checking coverage](https://bun.sh/docs/compiler/aot#type-errors-stop-the-build); [AOT test docs](https://bun.sh/docs/compiler/debugging#run-your-tests-compiled)

### Inferences
- The accurate answer is “not in released Bun's normal runtime; a genuine opt-in, experimental type-informed AOT compiler is merged on `main`, but it guards unsound input instead of promising sound TypeScript.” Do not conflate `bun build --compile` (JIT-containing executable), `--bytecode` (precompiled JSC bytecode), `--check` (static gate), and `--aot` (type-informed machine code). [AOT docs](https://bun.sh/docs/compiler/aot); [v1.4.5 executable docs](https://github.com/oven-sh/bun/blob/bun-v1.4.5/docs/bundler/executables.mdx); [checker docs](https://bun.sh/docs/runtime/check)

### Gaps
- Date of a future stable release containing AOT, and its eventual performance/compatibility, are unknown; a merged PR and live docs do not promise a shipping date. No installed Bun was available to validate a canary/nightly binary locally.
