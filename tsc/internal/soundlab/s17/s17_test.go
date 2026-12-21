package s17_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s17"
)

func TestObligations(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `
Promise.reject("offline");
void Promise.reject("offline");
const lost = Promise.reject("offline");
async function handled() {
  await Promise.reject("offline");
  const pending = Promise.reject("offline");
  await pending;
  return Promise.reject("offline");
}
Promise.reject("offline").catch(() => {});
Promise.resolve(1).then(() => { throw "oops"; });
const chained = Promise.reject("offline");
chained.catch(() => { throw "new failure"; });
const detached = Promise.reject("offline");
void detached;
Promise.reject("offline").then(() => {});
`, "bug:2", "bug:3", "bug:4", "bug:12", "bug:14", "bug:16", "bug:17")
}

func TestUnknownAndAliases(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `
declare function external(): Promise<number>;
external();
const x = external();
const alias = x;
void alias;
external().catch(() => {});
async function ok() {
  const p = Promise.reject("x");
  await p;
}
`, "review:3", "review:6", "review:7")
}

func TestConditionalHandoff(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `
async function maybe(flag: boolean) {
  const pending = Promise.reject("offline");
  if (flag) await pending;
}
`, "review:3")
}

func TestPromiseGuards(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): string | Promise<string>;
declare function optional(): Promise<number> | undefined;
function forward() {
  const p = load();
  if (typeof p === "string") return p.trim();
  return p;
}
async function guarded() {
  const p = optional();
  p && await p;
  const q = optional();
  if (q == null) return;
  await q;
  const r = optional();
  r === undefined || await r;
}
function split(flag: boolean) {
  const value = flag ? Promise.reject("offline") : "sync";
  const copy = value;
  return !(copy instanceof Promise) ? copy.toUpperCase() : value;
}
function wrapped() {
  const p = Promise.resolve(load());
  if (p instanceof Promise) return p;
}
function nullable(flag: boolean) {
  const p = flag ? null : Promise.reject("offline");
  if (p instanceof Promise) return p;
  const q = flag ? Promise.reject("offline") : undefined;
  if (q instanceof Promise) return q;
}
function eitherRealm() {
  const p = load();
  const copy = p;
  if (p instanceof Promise) return p;
  if (!(copy instanceof Promise)) return p;
}`)
}

func TestPromiseGuardMutations(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function decorated() {
  const p = Promise.reject("forwarded");
  p.toString = () => "text";
  return p;
}
function changed() {
  const p = Promise.reject("lost");
  const copy = p;
  (copy as any).then = undefined;
  if (typeof p.then === "function") return p;
}
function indirect(key: string) {
  const p = Promise.reject("lost");
  (p as any)[key] = undefined;
  if (typeof p.then === "function") return p;
}
function discarded() {
  const p = void Promise.reject("lost");
  if (p != null) return p;
}`, "review:7", "review:13", "bug:18", "TS100093:3", "TS2571:9", "TS2571:14")
}

func TestImportedPromiseGuards(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/guards.ts": `export const isAsync = <T>(x: T | Promise<T>): x is Promise<T> =>
  typeof Promise !== "undefined" && x instanceof Promise;
export function isPromise(p: any): p is Promise<boolean> {
  return p !== null && typeof p === "object" && typeof p.then === "function";
}`,
		"/main.ts": `import { isAsync as asyncValue, isPromise } from "./guards";
declare function validate(): boolean | Promise<boolean>;
declare function store(value: Promise<boolean>): void;
async function work() { throw "failed"; }
function known() {
  const p = work();
  if (asyncValue(p)) return p;
}
function unknownSource() {
  const p = validate();
  if (asyncValue(p)) return p;
}
function check() {
  const result = validate();
  if (isPromise(result)) {
    const derived = result.then(x => x);
    store(derived);
  }
}
function sync() {
  const result = validate();
  if (isPromise(result)) throw "async input";
  return result;
}`,
	}, "review:10", "review:16", "review:21", "TS100091:1", "TS100091:3", "TS2339:4")
}

func TestUnprovedGuards(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function claimed(x: unknown): x is Promise<void>;
declare function external(): Promise<void>;
declare const flag: boolean;
function unverified() {
  const p = Promise.reject("lost");
  if (claimed(p)) return p;
}
function wrongValue(x: unknown) {
  const p = Promise.reject("lost");
  if (x instanceof Promise) return p;
}
function incomplete() {
  const p = Promise.reject("lost");
  if (p instanceof Promise && flag) return p;
}
function shadow(Promise: PromiseConstructor) {
  const p = work();
  if (p instanceof Promise) return p;
}
async function work() { throw "lost"; }
function mixed() {
  const p = flag ? work() : external();
  if (p instanceof Promise) return p;
}
function changed(x: unknown): x is Promise<void> {
  x = null;
  return x instanceof Promise;
}
function unreliable() {
  const p = work();
  if (changed(p)) return p;
}
function ignored() {
  const p = work();
  if (!(p instanceof Promise)) return p;
}`, "review:5", "review:9", "review:13", "review:17", "review:22", "review:30", "review:34", "TS100091:25")
}

func TestCompleteHandoffs(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): Promise<string>;
declare function raw(s: string): string;
async function render(flag: boolean) {
  const p = load();
  if (flag) return raw(await p);
  else return p;
}
async function split(flag: boolean) {
  const p = Promise.reject("covered");
  const alias = p;
  if (flag) { alias.catch(() => {}); return; }
  await p;
}
async function select(flag: boolean) {
  const p = load();
  await (flag ? p : Promise.resolve(p));
}
function forward(flag: boolean) {
  const p = load();
  return flag ? p : p.then(raw);
}
function both(flag: boolean) {
  const p = Promise.reject("covered");
  flag ? p.catch(() => {}) : p.catch(() => 0);
}`)
}

func TestBypassedHandlers(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function skipped(flag: boolean) {
  const p = Promise.reject("lost");
  if (flag) return;
  p.catch(() => {});
}
async function thrown(flag: boolean) {
  const p = Promise.reject("lost");
  if (flag) throw "other";
  await p;
}
function nested(flag: boolean) {
  const p = Promise.reject("lost");
  if (flag) { const later = () => p.catch(() => {}); return later; }
  return p;
}
function partial(flag: boolean) {
  const p = Promise.reject("lost");
  return flag ? p : Promise.resolve();
}
function dead() {
  const p = Promise.reject("lost");
  return;
  p.catch(() => {});
}`, "review:2", "review:7", "review:12", "review:17", "review:21")
}

func TestThrowingCallsBeforeHandoff(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/check.ts": `export function check(flag: boolean) { if (flag) throw "bad"; }
export async function later() { throw "async"; }`,
		"/main.ts": `import { check, later } from "./check";
function before(flag: boolean) {
  const p = Promise.reject("lost");
  check(flag);
  p.catch(() => {});
}
function rescued(flag: boolean) {
  const p = Promise.reject("covered");
  try { check(flag); } catch { return p; }
  p.catch(() => {});
}
function bypass(flag: boolean) {
  const p = Promise.reject("lost");
  try { check(flag); } catch { return; }
  return p;
}
function protectedByFinally(flag: boolean) {
  const p = Promise.reject("covered");
  try { check(flag); } finally { p.catch(() => {}); }
}
function replace(flag: boolean) {
  try { return Promise.reject("lost"); } finally { check(flag); }
}
function separate() {
  const p = Promise.reject("covered");
  later().catch(() => {});
  return p;
}`,
	}, "review:3", "review:13", "review:22")
}

func TestFinallyHandoffs(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function cleanup(flag: boolean) {
  const p = Promise.reject("covered");
  try { if (flag) return; throw "other"; }
  finally { p.catch(() => {}); }
}
function replace(flag: boolean) {
  const p = Promise.reject("lost");
  try { return p; } finally { if (flag) return; }
}
async function attached(flag: boolean) {
  const p = Promise.reject("covered");
  try { return await p; } finally { if (flag) return; }
}
function recovered(flag: boolean) {
  const p = Promise.reject("covered");
  try { if (flag) throw "other"; return p; }
  catch { p.catch(() => {}); }
}
async function delayed() {
  const p = Promise.reject("lost");
  try { return p; } finally { await pause(); }
}
declare function pause(): Promise<void>;
function caught(flag: boolean) {
  const p = Promise.reject("lost");
  try { if (flag) throw "other"; } catch { return; }
  return p;
}`, "review:7", "review:20", "review:25")
}

func TestDirectReturnThroughFinally(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function pause(): Promise<void>;
function overridden(flag: boolean) {
  try { return Promise.reject("lost"); }
  finally { if (flag) return; }
}
function thrown(flag: boolean) {
  try { return Promise.reject("lost"); }
  finally { if (flag) throw "other"; }
}
async function delayed() {
  try { return Promise.reject("late"); } finally { await pause(); }
}
function kept(flag: boolean) {
  try { return Promise.reject("kept"); }
  finally { try { if (flag) throw "other"; } catch {} }
}
async function observed(flag: boolean) {
  try { return await Promise.reject("caught"); }
  finally { if (flag) return; }
}
function replaced() {
  try { return Promise.reject("lost"); }
  finally { const x = 1; return x; }
}`, "review:3", "review:7", "review:11", "bug:22")
}

func TestBranchTiming(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function pause(): Promise<void>;
async function safe(flag: boolean) {
  const p = Promise.reject("covered");
  if (flag) {
    p.catch(() => {});
    await pause();
  } else {
    await p;
  }
}
async function late(flag: boolean) {
  const p = Promise.reject("late");
  if (flag) await pause();
  p.catch(() => {});
}
async function guarded(flag: boolean) {
  const p = Promise.reject("covered");
  if (flag) { p.catch(() => {}); await pause(); return; }
  await p;
}`, "review:12")
}

func TestSwitchAndLoopHandoffs(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function choices(n: number) {
  const p = Promise.reject("covered");
  switch (n) {
    case 0:
    case 1: p.catch(() => {}); break;
    default: return p;
  }
}
function missing(n: number) {
  const p = Promise.reject("lost");
  switch (n) { case 1: return p; }
}
function bypass(n: number) {
  const p = Promise.reject("lost");
  switch (n) { case 1: return; default: break; }
  return p;
}
function loop(n: number) {
  const p = Promise.reject("lost");
  while (n-- > 0) { p.catch(() => {}); }
}
function once(n: number) {
  const p = Promise.reject("covered");
  do { p.catch(() => {}); } while (n-- > 0);
}
function each(flags: boolean[]) {
  for (const flag of flags) {
    const p = Promise.reject("lost");
    if (flag) continue;
    p.catch(() => {});
  }
}`, "review:10", "review:14", "review:19", "review:28")
}

func TestHandoffTiming(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function wait(): Promise<void>;
async function delayed() {
  const p = Promise.reject("too late");
  const alias = p;
  await wait();
  await alias;
}
async function attached() {
  const p = Promise.reject("covered");
  const handled = p.catch(() => {});
  await wait();
  await handled;
}
async function separate() {
  const p = Promise.reject("covered");
  async function nested() { await wait(); }
  await p;
}
function* paused() {
  const p = Promise.reject("too late");
  yield 1;
  p.catch(() => {});
}
async function immediate() {
  const p = Promise.reject("covered");
  await Promise.resolve();
  await p;
}
`, "review:3", "review:20")
}

func TestLocalAsyncRejection(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `async function fail() { throw "offline"; }
fail();
fail().catch(() => {});
async function read() { await fail(); }
async function maybe(flag: boolean) { if (flag) throw "offline"; }
maybe(true);
read();
async function adopt() { return fail(); }
adopt();
`, "bug:2", "review:6", "bug:7", "bug:9")
}

func TestProjectImports(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/main.ts": `import start, { crash, ok, recover, relay, overloaded } from "./public";
import * as api from "./tasks";
const alias = crash;
start();
alias();
ok();
api.fail().catch(ok);
api.fail();
relay();
recover();
overloaded(1);
Promise.reject("first").catch(api.fail);
Promise.resolve().then(ok);
api.fail().catch(() => ok());
Promise.resolve().then(() => ok());
`,
		"/public.ts": `export { default, fail as crash } from "./tasks";
export * from "./wrapper";
export { ok, overloaded } from "./tasks";`,
		"/tasks.ts": `export default async () => { throw "offline"; };
export async function fail() { throw "error"; }
export const ok = async () => 1;
export function overloaded(n: number): Promise<number>;
export function overloaded(n: number) { return Promise.reject(n); }`,
		"/wrapper.ts": `import { fail } from "./tasks";
const call = fail;
export async function relay() { const p = call(); await p; }
export async function recover() { try { return await call(); } catch { return 1; } }`,
	}, "bug:4", "bug:5", "bug:8", "bug:9", "bug:11", "bug:12", "TS2345:7", "TS2345:12", "TS2345:13")
}

func TestImportedCallbacks(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/main.ts": `import { run, executor } from "./stream";
import { fail, ignore } from "./handlers";
run(fail, fail);
run(fail, ignore);
run(ignore, fail);
run(fail, async () => { throw "again"; });
declare const unknown: () => Promise<void>;
run(fail, unknown);
new Promise<void>(executor)
  .catch(ignore);
Promise.reject("handled").catch(() => ignore());
`,
		"/stream.ts": `export async function run(task: () => Promise<void>, onError: () => void) {
  try { await task(); } catch { await onError(); }
}
export const executor: () => void = async () => { throw "discarded"; };`,
		"/handlers.ts": `export const fail = async () => { throw "failed"; };
export async function ignore() {}`,
	}, "bug:3", "bug:6", "review:8", "bug:9", "TS2322:4", "TS2345:3", "TS2345:4", "TS2345:5", "TS2345:6", "TS2345:8", "TS2345:9", "TS2345:10")
}

func TestImportBoundaries(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","allowJs":true,"skipLibCheck":true},"files":["main.ts"]}`,
		"/main.ts": `import { loop, mutable } from "./cycle";
import { declared } from "./declarations";
import { foreign } from "pkg";
import { js } from "./unchecked.js";
import * as api from "./live";
import { fail } from "./facade";
loop();
mutable();
declared();
foreign();
js();
const other: typeof api = { fail: async () => {} };
other.fail();
fail();
`,
		"/cycle.ts": `import { again } from "./again";
export async function loop(): Promise<void> { await again(); }
export let mutable = async () => { throw "reassigned"; };`,
		"/again.ts": `import { loop } from "./cycle";
export async function again(): Promise<void> { await loop(); }`,
		"/declarations.d.ts":         `export declare function declared(): Promise<void>;`,
		"/node_modules/pkg/index.ts": `export async function foreign() { throw "external"; }`,
		"/unchecked.js":              `export async function js() { throw "unchecked"; }`,
		"/live.ts":                   `export async function fail(): Promise<void> { throw "bad"; }`,
		"/facade.d.ts":               `export * from "./live";`,
	}, "review:7", "review:8", "TS18046:9", "review:10", "TS18046:11", "review:13", "review:14")
}

func TestStarExportBoundaries(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s17.Analyze, map[string]string{
		"/main.ts": `import { fail } from "./public";
import * as api from "./public";
import { fail as local } from "./internal";
import { fail as external } from "./vendor";
fail();
api.fail();
local();
external();`,
		"/public.ts":                   `export * from "./facade";`,
		"/facade.d.ts":                 `export * from "./internal";`,
		"/internal.ts":                 `export * from "./second";`,
		"/second.ts":                   `export * from "./internal"; export * from "./impl";`,
		"/impl.ts":                     `export async function fail() { throw "bad"; }`,
		"/vendor.ts":                   `export * from "pkg";`,
		"/node_modules/pkg/index.d.ts": `export * from "../../impl";`,
	}, "review:5", "review:6", "bug:7", "review:8")
}

func TestHandlerInvocationAndAdoption(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `
Promise.resolve(1).catch(() => { throw "unreachable"; });
Promise.resolve(1).then(() => { const nested = () => { throw "not called"; }; return 1; });
Promise.reject("x").catch();
Promise.reject("x").catch(() => Promise.reject("other"));
Promise.reject("x").catch(() => { const nested = () => { throw "not called"; }; return 1; });
Promise.resolve(Promise.reject("x"));
Promise.resolve(Promise.resolve(1));
const lost = Promise.reject("x");
lost.catch();
Promise.reject("x").then(() => { throw "unreachable"; }, () => {});
Promise.reject("x").catch(() => { return Promise.reject("other"); });
`, "bug:4", "bug:5", "bug:7", "bug:10", "bug:12")
}

func TestCaughtAndConditionalHandlerFailures(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `
Promise.reject("x").catch(() => { try { throw "caught"; } catch {} });
Promise.reject("x").catch(() => { if (Math.random() > 0.5) throw "maybe"; });
Promise.reject("x").catch(() => { if (Math.random() > 0.5) return Promise.reject("maybe"); });
Promise.reject("x").catch(() => { try { throw "caught"; } catch { throw "escapes"; } });
`, "review:3", "review:4", "bug:5")
}

func TestDiamondAliasBudget(t *testing.T) {
	t.Parallel()
	var code strings.Builder
	code.WriteString("async function example() {\n  const p0 = Promise.reject('x');\n")
	for i := 1; i <= 16; i++ {
		fmt.Fprintf(&code, "  const p%d = p%d.catch(() => p%d);\n", i, i-1, i-1)
	}
	for i := range 16 {
		fmt.Fprintf(&code, "  await p%d;\n", i)
	}
	code.WriteString("  void p16;\n}\n")
	labtest.Check(t, s17.Analyze, code.String(), "review:35")
}

func TestSynchronousErrorsBecomeRejections(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function parse() { throw "invalid"; }
async function read() { const x = 1; parse(); return x; }
read();
read().catch(() => {});
async function caught() { try { parse(); } catch { return "fallback"; } }
caught();
function online() { return Promise.resolve(1); }
online();
Promise.resolve(1).then(() => parse());
Promise.reject("oops").catch(() => { parse(); });
async function clean() { return 1; }
clean();
`, "bug:3", "bug:9", "bug:10")
}

func TestReturnAndReturnAwait(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function load() { return Promise.reject("offline"); }
async function adopt() { try { return load(); } catch { return 1; } }
async function recover() { try { return await load(); } catch { return 1; } }
async function rethrow() { try { await load(); } catch (e) { throw e; } }
async function alias() { const p = load(); await p; }
async function cleanup() { try { await load(); } finally { return 1; } }
adopt();
recover();
rethrow();
alias();
cleanup();
load();
`, "bug:7", "bug:9", "bug:10", "bug:12")
}

func TestStreamingFailure(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `async function stream() { throw new Error("stream failed"); }
async function onError() { throw new Error("onError failed"); }
async function run() { try { await stream(); } catch { await onError(); } }
async function recovered() { try { await stream(); } catch { return; } }
run();
recovered();
run().catch(() => {});
async function withCallback(cb: () => Promise<void>) {
  try { await stream(); } catch { await cb(); }
}
withCallback(onError);
withCallback(async () => {});
declare const external: () => Promise<void>;
withCallback(external);
`, "bug:5", "bug:11", "review:14")
}

func TestCallbackHandoffs(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `const fail = async () => { throw "bad"; };
const ok = () => {};
const alias: () => void = fail;
Promise.reject("first").catch(alias);
Promise.reject("first").catch(ok);
Promise.resolve(1).then(fail, ok);
Promise.reject("first").then(fail, ok);
Promise.resolve(1).finally(fail);
Promise.reject("first").finally(ok);
Promise.reject("first").catch(undefined);
async function stream(cb: () => Promise<void>, onError: () => void) {
  try { await cb(); } catch { await onError(); }
}
async function start(handler: () => void) { await stream(fail, handler); }
start(alias);
start(ok);
stream(async () => {}, fail);
async function mutable(cb: () => Promise<void>) {
  cb = async () => {}; await cb();
}
mutable(fail);
`, "bug:4", "bug:6", "bug:8", "bug:9", "bug:10", "bug:15", "review:21", "TS2322:3", "TS2345:4", "TS2345:8", "TS2345:17")
}

func TestNativeRecovery(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function foreign(): Promise<void>;
declare const flag: boolean;
async function uncertain() { if (flag) throw "maybe"; }
uncertain().catch(() => {});
uncertain().catch(() => { throw "again"; });
uncertain().then(() => {}, () => {});
uncertain().finally(() => {});
Promise.resolve(foreign()).catch(() => {});
foreign().catch(() => {});
`, "review:5", "review:7", "review:9")
}

func TestCombinators(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `const p = Promise.reject("one");
Promise.allSettled([p]);
Promise.all([Promise.reject("two"), 1]);
Promise.all([1, Promise.resolve(2)]);
Promise.any([Promise.reject("three"), Promise.resolve(1)]);
Promise.any([Promise.reject("four")]);
Promise.race([Promise.reject("five"), Promise.resolve(1)]);
Promise.race([Promise.reject("six")]);
Promise.race([]).then(() => { throw "never"; });
Promise.any([]);
Promise.all([]);
Promise.allSettled([]);
async function handled() {
  const q = Promise.reject("seven");
  await Promise.race([q]);
  const r = Promise.reject("eight");
  return Promise.resolve(r);
}
declare const items: Promise<void>[];
const risky = Promise.reject("nine");
Promise.allSettled([...items, risky]).catch(() => {});
`, "bug:3", "bug:6", "review:7", "bug:8", "bug:10", "review:20")
}

func TestLocalPromiseArrays(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): Promise<number>;
async function batch(flag: boolean) {
  const a = load();
  const b = Promise.reject("two");
  const jobs: Promise<number>[] = [a];
  const copy = jobs;
  copy.push(b, load());
  if (flag) return Promise.all(jobs);
  await Promise.allSettled(copy);
}
function recovered() {
  const p = Promise.reject("one");
  const jobs = [p] as const;
  Promise.all(jobs).catch(() => {});
  Promise.allSettled(jobs);
}
function joined() {
  const p = Promise.reject("late");
  const jobs = [Promise.resolve(1), p];
  Promise.any(jobs);
  return Promise.race(jobs);
}
const done = [Promise.resolve(1)];
Promise.all(done);
`)
}

func TestDroppedAggregate(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `const p = Promise.reject("one");
const jobs: Promise<void>[] = [];
jobs.push(p);
void Promise.all(jobs);
const next = [Promise.reject("two")];
Promise.any(next);
const copy = next;
Promise.race(copy);
Promise.all(copy).catch(() => { throw "replacement"; });
declare function load(): Promise<void>;
const unknown = [load()];
Promise.all(unknown);
`, "bug:4", "bug:6", "bug:8", "bug:9", "review:12")
}

func TestArrayMembershipAtJoin(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function change(tasks: Promise<void>[]): void;
async function collect(flag: boolean) {
  const a = Promise.reject("removed");
  const first = [a];
  const alias = first;
  alias.pop();
  await Promise.all(first);
  const b = Promise.reject("escaped");
  const second: Promise<void>[] = [b];
  change(second);
  await Promise.all(second);
  const c = Promise.reject("conditional");
  const third: Promise<void>[] = [];
  if (flag) third.push(c);
  await Promise.all(third);
  const fourth: Promise<void>[] = [];
  await Promise.all(fourth);
  fourth.push(Promise.reject("after"));
  const fifth = [Promise.reject("truncated")];
  fifth.length = 0;
  await Promise.all(fifth);
  const sixth = [Promise.reject("unobserved")];
}
`, "review:3", "review:8", "review:12", "review:18", "review:19", "review:22")
}

func TestArrayHandoffPaths(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): Promise<void>;
function some(flag: boolean) {
  const jobs = [load()];
  if (flag) return Promise.all(jobs);
}
async function delay() {
  const jobs: Promise<void>[] = [];
  jobs.push(load());
  await load();
  await Promise.all(jobs);
}
async function gather(flag: boolean, values: number[]) {
  const jobs: Promise<void>[] = [];
  if (flag) jobs.push(load());
  for (const value of values) jobs.push(load());
  await Promise.all(jobs);
}
function conditional(flag: boolean) {
  const job = load();
  const jobs = [job];
  if (flag) return Promise.all(jobs);
  return job;
}
`, "review:3", "review:8")
}

func TestArraySnapshots(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function drop(input: Promise<number>) {
  const jobs = [input];
  jobs.pop();
}
async function batch() {
  const one = Promise.reject("one");
  const two = Promise.reject("two");
  const jobs = [one, two];
  jobs.pop();
  await Promise.all(jobs);
}
const list: Promise<void>[] = [Promise.resolve()];
Promise.all(list);
list.pop();
list.push(Promise.reject("second"));
Promise.all(list);
function rewrap() {
  const p = Promise.reject("observed");
  const jobs = [Promise.resolve(p)];
  return Promise.all(jobs);
}
`, "review:3", "review:7", "bug:16")
}

func TestUnprovedArrayJoins(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): Promise<void>;
declare function store(value: Promise<void[]>): void;
function deferred() {
  const jobs = [load()];
  return () => Promise.all(jobs);
}
function escape() {
  const p = Promise.reject("offline");
  const jobs: Promise<void>[] = [p];
  store(Promise.all(jobs));
}
async function changed() {
  const jobs = [load()];
  const other = jobs;
  other[0] = Promise.resolve();
  await Promise.all(jobs);
}
async function replaced() {
  const tasks = [load()];
  function mutate() { tasks.length = 0; }
  mutate();
  await Promise.all(tasks);
}
namespace Other {
  export declare const Promise: { all(v: unknown): void };
  const work = [load()];
  Promise.all(work);
}
`, "review:4", "review:10", "review:13", "review:19", "review:26")
}

func TestInterruptedArrayHandoffs(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `async function brokenProtocol() {
  const first = Promise.resolve();
  const alias = first;
  const jobs = [first, Promise.reject("unvisited")];
  alias.then = () => { throw "stop"; };
  await Promise.all(jobs);
}
function fail(): Promise<void> { throw "stop"; }
async function interrupted() {
  const jobs: Promise<void>[] = [];
  try { jobs.push(Promise.reject("lost"), fail()); } catch {}
  await Promise.all(jobs);
}
function replaced() {
  const jobs = [Promise.reject("abandoned")];
  try { return Promise.all(jobs); } finally { return undefined; }
}
function discard() {
  const jobs = [void Promise.reject("ignored")];
  return Promise.all(jobs);
}
`, "review:4", "review:11", "bug:16", "bug:19", "TS100093:5")
}

func TestUncertainTransfer(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare const flag: boolean;
declare function load(): Promise<void>;
const p = Promise.reject("lost");
flag && p.catch(() => {});
async function risky() {
  const pending = Promise.reject("lost");
  await Promise.all([pending, load()]);
}
namespace Other {
  export declare const Promise: { resolve(value: unknown): void };
  const q = globalThis.Promise.reject("lost");
  Promise.resolve(q);
}
const held = Promise.reject("held");
const storage = [held];
let saved: unknown;
Promise.all([load()]).catch(e => (saved = e));
`, "review:3", "review:6", "review:11", "review:14", "review:17")
}

func TestExecutorReturnIsDiscarded(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `async function fail() { throw "bad"; }
const run: () => void = fail;
new Promise<void>(run).catch(() => {});
new Promise<void>(resolve => { resolve(); return fail(); }).catch(() => {});
new Promise<void>(() => { throw "outer"; }).catch(() => {});
new Promise<void>(async resolve => { resolve(); await fail(); }).catch(() => {});
new Promise<void>(async resolve => { resolve(); }).catch(() => {});
new Promise<void>(resolve => { resolve(); }).catch(() => {});
declare function work(): Promise<void>;
function load() { return new Promise<void>(() => work()); }
`, "bug:3", "bug:4", "bug:6", "review:10", "TS2322:2", "TS2345:3", "TS2345:4", "TS2345:6", "TS2345:7", "TS2322:10")
}

func TestPendingAndMixedSettlement(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `async function pending() { await Promise.race([]); throw "unreachable"; }
pending();
Promise.reject("ignored").finally(() => Promise.race([]));
Promise.any([Promise.reject("one"), Promise.reject("two")]).catch(() => {});
Promise.reject().then(() => {});
async function failure() { await Promise.reject(); }
failure();
`, "bug:5", "bug:7", "TS2345:3")
}

func TestFirstSettlement(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `new Promise<void>((resolve, reject) => { resolve(); reject("late"); });
new Promise<void>((resolve, reject) => { reject("first"); resolve(); });
new Promise<void>(resolve => { resolve(); throw "late"; });
new Promise<void>(() => { throw "first"; });
new Promise<void>(resolve => resolve(Promise.reject("adopted")));
new Promise<void>(resolve => resolve(Promise.resolve()));
declare const flag: boolean;
new Promise<void>((resolve, reject) => { if (flag) resolve(); reject("maybe"); });
new Promise<void>((resolve, reject) => reject("first")).catch(() => {});
`, "bug:2", "bug:4", "bug:5", "review:8")
}

func TestExecutorForwardsFailures(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function external(): Promise<string>;
function load() {
  return new Promise<void>(async (resolve, reject) => {
    try {
`+strings.Repeat("      await external();\n", 40)+`
      resolve();
    } catch (err) {
      reject(err);
    }
  });
}`, "TS2345:3")
}

func TestOverriddenReturn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `function lose() {
  try { return Promise.reject("abandoned"); } finally { return; }
}
function keep() {
  try { return Promise.reject("kept"); } finally {}
}
async function recover() {
  try { return await Promise.reject("handled"); } finally { return; }
}
function replace() {
  try { return Promise.reject("abandoned"); } finally { throw "other"; }
}
function nested() {
  try { return () => { return Promise.reject("kept"); }; } finally { return; }
}
function lostAlias() {
  const p = Promise.reject("abandoned");
  const alias = p;
  try { return alias; } finally { return; }
}
function observed() {
  const p = Promise.reject("handled");
  p.catch(() => {});
  try { return p; } finally { return; }
}
`, "bug:2", "bug:11", "bug:19")
}

func TestErasedCallResult(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `const fail: () => void = async () => { throw "bad"; };
fail();
const ok: () => void = async () => {};
ok();
declare function other(): void;
other();
const sync: () => void = () => Promise.reject("bad");
sync();
const kept: () => Promise<void> = async () => {};
kept();
`, "bug:2", "bug:8", "TS2322:1", "TS2322:3", "TS2322:7")
}

func TestSingleObligationPerPromise(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `const p = Promise.reject("first");
const alias = p;
void alias;
p.catch(() => {});
const forgotten = Promise.reject("second");
const a = forgotten;
const b = forgotten;
void a;
void b;
const chained = Promise.reject("third");
const other = chained;
other.catch(() => {});
chained.then(() => {});
let changed: Promise<void> = Promise.reject("fourth");
changed = Promise.resolve();
changed.catch(() => {});
let replaced: Promise<void> = Promise.resolve();
replaced = Promise.reject("handled");
replaced.catch(() => {});
let forwarded: Promise<void> = Promise.resolve();
forwarded = Promise.reject("forwarded");
forwarded.then(() => {});
`, "bug:8", "bug:13", "review:14", "bug:22")
}

func TestReassignedChains(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare function load(): Promise<void>;
declare const flag: boolean;
function recover() {
  let p = load();
  if (flag) p = p.catch(() => {});
  return p;
}
let recovered: Promise<void> = Promise.reject("caught");
recovered = recovered.catch(() => {});
let lost: Promise<void> = Promise.reject("forwarded");
lost = lost.then(() => {});
let replaced: Promise<void> = Promise.reject("original");
replaced = Promise.resolve().catch(() => {});
replaced.catch(() => {});
`, "review:5", "bug:11", "review:12")
}

func TestUnknownPromiseOperands(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.Analyze, `declare const o: { pending: Promise<void> };
async function read() { await o.pending; }
async function create() { return new Promise<void>(() => {}); }
async function nested() { await (true ? o.pending : Promise.resolve()); }
read();
create();
nested();
`, "review:5", "review:6", "review:7")
}

func TestTypedRejectionHandlers(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.CheckRejectionContracts, `function bad(): Promise<string> {
  return Promise.reject("offline").catch(((reason: number) => reason.toFixed()) as any);
}
function control(): Promise<string> {
  return Promise.reject("offline").catch(((reason: string) => reason.toUpperCase()) as any);
}
function thenBad() {
  return Promise.reject("offline").then(undefined, ((reason: number) => reason.toFixed()) as any);
}
function thenGood() {
  return Promise.reject("offline").then(undefined, ((reason: string) => reason.toUpperCase()) as any);
}
const failed = Promise.reject("offline");
const alias = failed;
alias.catch(((reason: number) => reason.toFixed()) as any);
alias.catch(((reason: string) => reason.toUpperCase()) as any);
async function asyncFailure() { throw "offline"; }
asyncFailure().catch(((reason: number) => reason.toFixed()) as any);
asyncFailure().catch(((reason: string) => reason.toUpperCase()) as any);
Promise.all([Promise.reject("offline")]).catch(((reason: number) => reason.toFixed()) as any);
Promise.all([Promise.reject("offline")]).catch(((reason: string) => reason.toUpperCase()) as any);
`, "bug:2", "bug:8", "bug:15", "bug:18", "bug:20",
		"TS2345:2", "TS2345:5", "TS2345:8", "TS2345:11", "TS2345:15", "TS2345:16", "TS2345:18", "TS2345:19", "TS2345:20", "TS2345:21")
}

func TestPropagatedRejectionHandlers(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.CheckRejectionContracts, `function load() { return Promise.reject("offline"); }
load().catch(((reason: number) => reason.toFixed()) as any);
load().catch(((reason: string) => reason.toUpperCase()) as any);
Promise.reject("offline").catch(() => { throw "next"; }).catch(((reason: number) => reason.toFixed()) as any);
Promise.reject("offline").catch(() => { throw "next"; }).catch(((reason: string) => reason.toUpperCase()) as any);
Promise.reject("offline").finally(() => {}).catch(((reason: number) => reason.toFixed()) as any);
Promise.reject("offline").finally(() => {}).catch(((reason: string) => reason.toUpperCase()) as any);
declare function external(): Promise<string>;
external().catch(((reason: number) => reason.toFixed()) as any);
`, "bug:2", "bug:4", "bug:6", "review:9", "TS2345:2", "TS2345:3", "TS2345:4", "TS2345:5", "TS2345:6", "TS2345:7", "TS2345:9")
}

func TestReturnedPromiseVersusCaughtAwait(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.CheckRejectionContracts, `async function adopt() {
  try { return Promise.reject("offline"); } catch { return "fallback"; }
}
async function recover() {
  try { return await Promise.reject("offline"); } catch { return "fallback"; }
}
adopt().catch(((reason: number) => reason.toFixed()) as any);
recover().catch(((reason: number) => reason.toFixed()) as any);
`, "bug:7", "TS2345:7", "TS2345:8")
}

func TestSecondThenHandlerCannotCatchFirstFailure(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s17.CheckRejectionContracts, `Promise.resolve(1)
  .then(() => { throw "first"; }, () => "recovered")
  .catch(((reason: number) => reason.toFixed()) as any);
Promise.resolve(1)
  .then(() => { throw "first"; }, () => "recovered")
  .catch(((reason: string) => reason.toUpperCase()) as any);
Promise.resolve(1).catch(() => { throw "unreachable"; })
  .catch(((reason: number) => reason.toFixed()) as any);
`, "bug:3", "TS2345:3", "TS2345:6", "TS2345:8")
}

func TestInferredAsyncRejection(t *testing.T) {
	t.Parallel()
	labtest.Check(t, func(c *lab.Context) {
		lab.Walk(c.File.AsNode(), func(n *ast.Node) {
			if !ast.IsFunctionDeclaration(n) || n.Body() == nil {
				return
			}
			got := s17.InferredAsyncRejection(c, n)
			switch n.Name().Text() {
			case "fail":
				if got == nil || got.Flags() != c.Checker.GetTypeAtLocation(n.Body().Statements()[0].Expression()).Flags() ||
					!c.Checker.IsTypeAssignableTo(got, c.Checker.GetTypeAtLocation(n.Body().Statements()[0].Expression())) {
					t.Errorf("fail should infer its literal thrown value")
				}
			case "recover":
				if got != c.Checker.GetNeverType() {
					t.Errorf("caught await should infer never")
				}
			case "external":
				if got != c.Checker.GetUnknownType() {
					t.Errorf("unknown external rejection should remain unknown")
				}
			}
		})
	}, `async function fail() { throw "offline"; }
async function recover() {
  try { return await Promise.reject("offline"); } catch { return "fallback"; }
}
declare function source(): Promise<string>;
async function external() { return await source(); }
`)
}
