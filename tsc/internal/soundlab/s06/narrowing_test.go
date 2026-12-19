package s06_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s06"
)

func TestGuardExitAndRecheck(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type Person = { name?: string };
function clear(p: Person) { delete p.name; }
function early(p: Person) {
  if (p.name === undefined) return;
  clear(p);
  p.name.toUpperCase();
  if (!p.name) return;
  p.name.toUpperCase();
}
function negative(p: Person) {
  if (!p.name) throw Error();
  const alias = p;
  clear(alias);
  p.name.toUpperCase();
}
function skipped(p: Person, flag: boolean) {
  if (p.name) {
    if (flag) { clear(p); return; }
    p.name.toUpperCase();
  }
}`, "bug:6", "bug:14")
}

func TestImportedEffects(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s06.Analyze, map[string]string{
		"/helpers.ts": `type P = { name?: string, age?: number };
export function clear(q: P) { delete q.name; }
export function forward(q: P) { clear(q); }
export function clearAge(q: P) { delete q.age; }
export function run(cb: () => void) { cb(); }
export function defer(cb: () => void) { return () => cb(); }`,
		"/main.ts": `import { run, forward, defer, clearAge } from "./helpers";
type P = { name?: string, age?: number };
function use(p: P) {
  if (!p.name) return;
  clearAge(p);
  p.name.toUpperCase();
  forward(p);
  p.name.toUpperCase();
}
function callback(p: P) {
  if (p.name) {
    defer(() => { delete p.name; });
    p.name.toUpperCase();
    run(() => { delete p.name; });
    p.name.toUpperCase();
  }
}`,
	}, "bug:8", "bug:15")
}

func TestDeclaredPropertyEffects(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s06.Analyze, map[string]string{
		"/lib.d.ts": core.SoundContractHeader + `
type P = { name?: string; other?: string };
export function check(/* @sound reads */ p: P): void;
export function other(/* @sound deletes other */ p: P): void;
export function update(/* @sound writes name */ p: P): void;
export function clear(/* @sound deletes name */ p: P): void;
export function opaque(p: P): void;
export function broken(/* @sound deletes name unexpected */ p: P): void;`,
		"/main.ts": `import * as lib from "./lib";
function use(p: { name?: string; other?: string }) {
  if (p.name) { lib.check(p); p.name.toUpperCase(); }
  if (p.name) { lib.other(p); p.name.toUpperCase(); }
  if (p.name) { lib.update(p); p.name.toUpperCase(); }
  if (p.name) { lib.clear(p); p.name.toUpperCase(); }
  if (p.name) { lib.opaque(p); p.name.toUpperCase(); }
  if (p.name) { lib.broken(p); p.name.toUpperCase(); }
}`,
	}, "TS100094:1", "review:5", "bug:6", "review:7", "review:8")
}

func TestLoopAndSwitchPaths(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type P = {name?: string};
function clear(p: P) { delete p.name; }
function loop(p: P, active: boolean) {
  if (!p.name) return;
  while (active) { clear(p); break; }
  p.name.toUpperCase();
}
function branch(p: P, n: number) {
  if (!p.name) return;
  switch (n) {
    case 1: clear(p); break;
    default: return;
  }
  p.name.toUpperCase();
}
async function pause(p: P) {
  if (!p.name) return;
  await 1;
  p.name.toUpperCase();
}`, "review:6", "bug:14", "review:19")
}

func TestDeleteAfterNarrowing(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(person: { name?: string }) { delete person.name; }
function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    clear(person);
    person.name.toUpperCase();
  }
}`, "bug:5")
}

func TestLoopBackedgeAndFinally(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type P = { name?: string };
function clear(p: P) { delete p.name; }
function repeat(p: P, n: number) {
  if (!p.name) return;
  while (n-- > 0) {
    p.name.toUpperCase();
    clear(p);
  }
  p.name.toUpperCase();
}
function checked(p: P, n: number) {
  while (n-- > 0 && p.name) {
    p.name.toUpperCase();
    clear(p);
  }
}
function cleanup(p: P, leave: boolean) {
  if (!p.name) return;
  try { if (leave) { clear(p); return; } }
  finally { p.name = "safe"; }
  p.name.toUpperCase();
}
function stale(p: P) {
  if (!p.name) return;
  try { p.name.toUpperCase(); } finally { clear(p); }
  p.name.toUpperCase();
}`, "review:6", "review:9", "bug:26")
}

func TestReadOnlyAndTypeofRecheck(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type P = { name?: string };
function read(p: P) { return p.name; }
declare function external(p: P): void;
function safe(p: P) {
  if (!p.name) return;
  read(p);
  p.name.toUpperCase();
  external(p);
  if (typeof p.name === "string") p.name.toUpperCase();
}
function check(p: P) {
  if (typeof p.name !== "string") return;
  external(p);
  p.name.toUpperCase();
}`, "review:14")
}

func TestConditionalEffectsInCallees(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type P = { name?: string };
const wrap = (cb: () => void) => () => cb();
function change(p: P, skip: boolean) { if (skip) return; delete p.name; }
function redirect(p: P) { p = {}; delete p.name; }
function replace(cb: () => void) { cb = () => {}; cb(); }
function use(p: P, skip: boolean) {
  if (!p.name) return;
  const job = wrap(() => { delete p.name; });
  p.name.toUpperCase();
  job();
  p.name.toUpperCase();
  if (!p.name) return;
  change(p, skip);
  p.name.toUpperCase();
  if (!p.name) return;
  redirect(p);
  p.name.toUpperCase();
  if (!p.name) return;
  replace(() => { delete p.name; });
  p.name.toUpperCase();
}`, "bug:11", "review:14", "review:17", "review:20")
}

func TestTruthyAndNullishGuards(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function greet(p: { name?: string }) {
  if (p.name) {
    clear(p);
    return p.name.toUpperCase();
  }
}
function upper(p: { name?: string }) {
  if (p.name != null) {
    clear(p);
    const name = p.name.toUpperCase();
    return name;
  }
}`, "bug:5", "bug:11")
}

func TestUnknownCallAndSafeRecheck(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `declare function change(): void;
function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    change();
    person.name.toUpperCase();
    if (person.name !== undefined) person.name.toUpperCase();
  }
}`, "review:5")
}

func TestCopiedPrimitiveAndUnrelatedCall(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(person: { name?: string }) { delete person.name; }
function greet(person: { name?: string }, other: { name?: string }) {
  if (person.name !== undefined) {
    const name = person.name;
    clear(other);
    name.toUpperCase();
    clear(person);
    name.toUpperCase();
  }
}`)
}

func TestDeferredAndConditionalDeletesAreUncertain(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function later(person: { name?: string }) {
  const deferred = () => { delete person.name; };
  return deferred;
}
function conditional(person: { name?: string }, shouldClear: boolean) {
  if (shouldClear) delete person.name;
}
function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    later(person);
    person.name.toUpperCase();
    conditional(person, true);
    person.name.toUpperCase();
  }
}`, "review:11", "review:13")
}

func TestOptionalUseAndRestoringAssignment(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(person: { name?: string }) { delete person.name; }
function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    clear(person);
    person.name?.toUpperCase();
    person.name = "restored";
    person.name.toUpperCase();
  }
}`)
}

func TestLaterCallBreaksProofOfDeletion(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
declare function change(p: { name?: string }): void;
function greet(p: { name?: string }) {
  if (p.name !== undefined) {
    clear(p);
    change(p);
    p.name.toUpperCase();
  }
}`, "review:7")
}

func TestConditionalInvocationIsUncertain(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(person: { name?: string }) { delete person.name; }
function greet(person: { name?: string }, shouldClear: boolean) {
  if (person.name !== undefined) {
    shouldClear && clear(person);
    person.name.toUpperCase();
  }
}`, "review:5")
}

func TestDeferredReadAfterRestore(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function greet(p: { name?: string }) {
  if (p.name !== undefined) {
    clear(p);
    queueMicrotask(() => {
      if (p.name !== undefined) p.name.toUpperCase();
    });
    p.name = "restored";
  }
}`)
}

func TestAwaitedDeleteThroughCatchAndSnapshot(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type Person = { name?: string };
async function reload(person: Person): Promise<void> {
  delete person.name;
  throw "offline";
}
async function stale(person: Person) {
  if (person.name !== undefined) {
    try {
      await reload(person);
    } catch {
      return person.name.toUpperCase();
    }
  }
}
async function snapshot(person: Person) {
  if (person.name !== undefined) {
    const name = person.name;
    try { await reload(person); }
    catch { return name.toUpperCase(); }
  }
}`, "bug:11")
}

func TestCatchOnlySeesMutationsBeforeThrow(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type P = { name?: string };
function clear(p: P) { delete p.name; }
function fail() { throw "offline"; }
declare function maybe(): void;
function read(p: P) {
  if (!p.name) return;
  try { fail(); clear(p); }
  catch { p.name.toUpperCase(); }
}
function mixed(p: P) {
  if (!p.name) return;
  try { maybe(); clear(p); throw "after"; }
  catch { p.name.toUpperCase(); }
}
function after(p: P) {
  if (!p.name) return;
  try { clear(p); fail(); p.name = "restored"; }
  catch { p.name.toUpperCase(); }
}`, "review:13", "bug:18")
}

func TestAliasedDeleteAndIndirectGenerator(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    const alias = person;
    function clearAlias() { delete alias.name; }
    clearAlias();
    person.name.toUpperCase();
  }
}
function resume(person: { name?: string }) {
  if (person.name !== undefined) {
    const alias = person;
    function* later() { delete alias.name; yield; }
    const it = later();
    it.next();
    person.name.toUpperCase();
  }
}`, "bug:6", "bug:15")
}

func TestImmediateCallbackAndExceptionPath(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function invoke(run: () => void) { run(); }
function clear(p: { name?: string }) { delete p.name; }
function callback(person: { name?: string }) {
  if (person.name !== undefined) {
    invoke(() => { delete person.name; });
    person.name.toUpperCase();
  }
}
function caught(person: { name?: string }) {
  if (person.name !== undefined) {
    try {
      clear(person);
      throw "offline";
    } catch {
      person.name.toUpperCase();
    }
  }
}`, "bug:6", "bug:15")
}

func TestGetterAndSuspension(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `class Person {
  private count = 0;
  get name(): string | undefined {
    return this.count++ === 0 ? "Ada" : undefined;
  }
}
function getter(person: Person) {
  if (person.name !== undefined) {
    person.name.toUpperCase();
  }
}
async function pending(person: { name?: string }, task: Promise<void>) {
  if (person.name !== undefined) {
    await task;
    person.name.toUpperCase();
  }
}
async function safe(person: { name?: string }, task: Promise<void>) {
  await task;
  const name = person.name;
  if (name !== undefined) name.toUpperCase();
}`, "review:9", "review:15")
}

func TestReadonlyAliasAndRecheck(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function greet(p: { name?: string }) {
  const view: { readonly name?: string } = p;
  if (view.name !== undefined) {
    clear(p);
    view.name.toUpperCase();
    if (view.name !== undefined) view.name.toUpperCase();
  }
}`, "bug:6")
}

func TestArgumentAliasAndSuspensionRecheck(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function alias(p: { name?: string }) {
  if (p.name !== undefined) {
    const same = p;
    clear(same);
    p.name.toUpperCase();
  }
}
async function suspension(p: { name?: string }, task: Promise<void>) {
  if (p.name !== undefined) {
    await task;
    p.name.toUpperCase();
    if (p.name !== undefined) p.name.toUpperCase();
  }
}
function copy(p: { name?: string }) {
  if (p.name !== undefined) {
    const name = p.name;
    clear(p);
    name.toUpperCase();
    if (p.name !== undefined) p.name.toUpperCase();
  }
}`, "bug:6", "review:12")
}

func TestConditionalMutationAndUnrelatedCall(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function unrelated(): void {}
function greet(p: { name?: string }, shouldClear: boolean) {
  if (p.name !== undefined) {
    if (shouldClear) clear(p);
    p.name.toUpperCase();
    unrelated();
    p.name.toUpperCase();
  }
}`, "review:6", "review:8")
}

func TestUndefinedAssignmentAndGetterEffect(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `type Person = { name: string | undefined };
function erase(p: Person) { p.name = undefined; }
function assign(p: Person) {
  if (p.name !== undefined) {
    const alias = p;
    erase(alias);
    p.name.toUpperCase();
  }
}
function read(p: Person) {
  const other = { get value() { p.name = undefined; return 0; } };
  if (p.name !== undefined) {
    other.value;
    p.name.toUpperCase();
  }
}`, "bug:7", "bug:14")
}

func TestGeneratorStopsAtFirstYield(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function greet(p: { name?: string }) {
  if (p.name !== undefined) {
    function* deferred() { yield; delete p.name; }
    const it = deferred();
    it.next();
    p.name.toUpperCase();
  }
}`, "review:6")
}

func TestBracketDeleteThroughAlias(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p["name"]; }
function greet(p: { name?: string }) {
  if (p.name !== undefined) {
    const alias = p;
    clear(alias);
    p.name.toUpperCase();
  }
}`, "bug:6")
}

func TestReassignedAliasIsNotDefinite(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function clear(p: { name?: string }) { delete p.name; }
function greet(p: { name?: string }, other: { name?: string }) {
  const view: { readonly name?: string } = p;
  p = other;
  if (view.name !== undefined) {
    clear(p);
    view.name.toUpperCase();
  }
}`, "review:7")
}

func TestUninitializedLocalInGuard(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s06.Analyze, `function greet(p: { name?: string }) {
  if (p.name) {
    let result: string;
    result = p.name.toUpperCase();
    return result;
  }
}`)
}
