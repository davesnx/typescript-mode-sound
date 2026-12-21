package s18_test

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s18"
)

func TestCallbackBudget(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `declare function run(cb: () => string): void;
function read() { `+strings.Repeat("step();", 520)+` return text; }
declare function step(): void;
run(read);
const text = "ready";`, "review:4")
}

func TestDeclaredCallbackTiming(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s18.Analyze, map[string]string{
		"/lib.d.ts": core.SoundContractHeader + `
type F = () => void;
export function schedule(/* @sound deferred */ cb: F): void;
export function now(/* @sound calls */ cb: F): void;
export function broken(/* @sound calls */ /* @sound deferred */ cb: F): void;
export function opaque(cb: F): void;
export function dispatch(mode: "later", /* @sound deferred */ cb: F): void;
export function dispatch(mode: "now", /* @sound calls */ cb: F): void;`,
		"/main.ts": `import { schedule, now, broken, opaque, dispatch } from "./lib";
function use() {
  const read = () => { text.toUpperCase(); };
  schedule(read);
  now(read);
  broken(read);
  opaque(read);
  dispatch("later", read);
  dispatch("now", read);
  const text = "ready";
}`,
	}, "TS100094:1", "bug:5", "review:6", "review:7", "bug:9")
}

func TestStoredCallbackAndReplacement(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function early() {
  const job = { run: () => text.toUpperCase() };
  job.run();
  const text = "ready";
}
function ready() {
  const job = { run() { return text.toUpperCase(); } };
  const text = "ready";
  job.run();
}
function replaced() {
  const job = { run: () => text.toUpperCase() };
  job.run = () => "ok";
  job.run();
  const text = "ready";
}
function alias() {
  const read = () => text;
  const job = { read };
  const run = job.read;
  run();
  const text = "ready";
}`, "bug:3", "bug:21")
}

func TestImportedCallbackTiming(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s18.Analyze, map[string]string{
		"/helpers.ts": `export function run(cb: () => void) { cb(); }
export function forward(cb: () => void) { run(cb); }
export const later = (cb: () => void) => () => cb();
export function dual(n: number, cb: () => void) {
  switch (n) { case 2: return () => n ? cb() : (() => cb()); default: return cb; }
}
export function maybe(cb: () => void, apply: boolean) { if (apply) cb(); }`,
		"/main.ts": `import { forward, later, dual, maybe } from "./helpers";
function test(apply: boolean) {
  const read = () => { void text; };
  forward(read);
  const f = later(read);
  const g = dual(2, read);
  maybe(read, apply);
  const text = "ready";
  f(); g();
}`,
	}, "bug:4", "review:7")
}

func TestCallbackAtCaller(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function now(cb: () => string) { return cb(); }
function both() { now(() => "ready"); now(() => text); }
both();
const text = "late";
both();`, "bug:3")
	labtest.Check(t, s18.Analyze, `function now(cb: () => void) { cb(); }
function indirect(run: (cb: () => void) => void) {
  run(() => { text.toUpperCase(); });
  const text = "ready";
}
indirect(now);
indirect(cb => queueMicrotask(cb));`, "review:3", "bug:6")
}

func TestRecursiveCallbackFrames(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `declare function lookup(cb: () => string): string;
const context = (): string => {
  const values = lookup(context);
  return values;
};
function readsCaptured() {
  const read = () => value;
  read();
  const value = "ready";
}`, "bug:8")
}

func TestSuppliedCallbackDefault(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function invoke(fn: (s: string) => string) { return fn("ready"); }
function without(fn: (s?: string) => string) { return fn(); }
function test() {
  const read = (s: string = value) => s;
  invoke(read);
  without(read);
  const value = "ready";
}`, "bug:6")
}

func TestReplacedAndGuardedCallback(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function replace(cb: () => void) { cb = () => {}; cb(); }
function unless(cb: () => void, skip: boolean) { if (skip) return; cb(); }
function short(cb: () => void, apply: boolean) { apply && cb(); }
function test(skip: boolean) {
  const read = () => { void later; };
  replace(read);
  unless(read, skip);
  short(read, skip);
  const later = 1;
}`, "review:6", "review:7", "review:8")
}

func TestCallingReturnedWrappers(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s18.Analyze, map[string]string{
		"/factory.ts": `export const wrap = (cb: () => void) => () => cb();
export function keep(cb: () => void) { return cb; }
export const deferred = (cb: () => void) => () => queueMicrotask(cb);`,
		"/main.ts": `import { wrap, keep, deferred } from "./factory";
function run() {
  const read = () => { value.toUpperCase(); };
  const invoke = wrap(read);
  invoke();
  keep(read)();
  deferred(read)();
  const value = "ready";
  invoke();
}`,
	}, "bug:5", "bug:6")
}

func TestCapturedConstDirectCall(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `const read = () => value;
read();
const value = "ready";
read();
const delayed = () => later;
const later = "safe";
delayed();
function unused() { read(); }
const make = () => () => deferred;
make();
const deferred = 1;
`, "bug:2")
}

func TestLocalEarlyReadsThroughFunctionAndConstructorCallback(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Queue {
  constructor(run: () => void) { run(); }
}

function early() {
  const read = () => { message.toUpperCase(); };
  new Queue(read);
  const message = "ready";
}
function ready() {
  const read = () => { message.toUpperCase(); };
  const message = "ready";
  new Queue(read);
}
function observe() {
  read();
  function read() { return later; }
  const later = "late";
}
`, "bug:7", "bug:16")
}

func TestConditionalCallbackIsNotAProvenEarlyRead(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function maybe(callback: () => string) {
  if (false) callback();
}
function safe() {
  const read = () => later;
  maybe(read);
  const later = "ready";
}
class ConditionalStatic {
  static label: string;
  static { if (false) ConditionalStatic.label = "ready"; }
}`, "bug:10")
}

func TestUnknownCallbackBeforeInitializationNeedsReview(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `declare function transfer(callback: () => string): void;
function early() {
  const read = () => later;
  transfer(read);
  const later = "ready";
}
function ready() {
  const read = () => later;
  const later = "ready";
  transfer(read);
}`, "review:4")
}

func TestDeferredAndErasedReferences(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `const typesOnly = () => { type Value = typeof value; };
typesOnly();
const value = "safe";
const generator = function* () { yield later; };
generator();
const later = 123;
const deferred = async () => { await Promise.resolve(1); return eventual; };
deferred();
const eventual = 42;
`)
}

func TestCallsAcrossAwait(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function read() { return text; }
async function immediate() { return await read(); }
async function deferred() { await 1; return read(); }
immediate();
deferred();
const text = "ready";`, "bug:4")
}

func TestDefaultParameters(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `const ready: string = resolve("ok");
function resolve(value: string = ready) { return value; }
const missing: string = fallback();
function fallback(value: string = missing) { return value; }
const absent: string = explicit(undefined);
function explicit(value: string = absent) { return value; }`, "bug:3", "bug:5")
}

func TestStaticSequence(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Ready {
  static value: string;
  static { this.value = "ready"; this.read(); }
  static read() { return Ready.value.toUpperCase(); }
}
class Late {
  static read() { return this.value.toFixed(); }
  static result = this.read();
  static value = 1;
}
class Missing { static value: number; }
class Maybe { static value: number | undefined; }
class Complete {
  static value: string;
  static { Complete.value = "ready"; Complete.value.toUpperCase(); }
}`, "bug:8", "bug:11")
}

func TestConstructorDispatch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Base {
  constructor() { this.show(); }
  show() {}
}

class Derived extends Base {
  #text = "ready";
  override show() { this.#text.toUpperCase(); }
}
class Safe {
  value = "ready";
  constructor() { this.value.toUpperCase(); }
}`, "bug:2")
}

func TestConstructorCallbackEscapeAndDeferredBind(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function invoke(callback: () => void) { callback(); }
declare function unknown(callback: () => void): void;
class Base {
  constructor() {
    invoke(() => this.show());
    unknown(() => this.show());
    this.show = this.show.bind(this);
  }
  show() {}
}
class Derived extends Base {
  #value = "ready";
  override show() { this.#value.toUpperCase(); }
}
class Safe {
  constructor() { this.show = this.show.bind(this); }
  show() {}
}`, "bug:5", "review:6", "TS100093:7", "TS100093:16")
}

func TestConstructorNamedCallbackAndUnknownReceiver(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function invoke(callback: () => void) { callback(); }
declare const sink: { accept(callback: () => void): void };
class Base {
  constructor() {
    const callback = () => this.show();
    invoke(callback);
    sink.accept(() => this.show());
  }
  show() {}
}
class Child extends Base {
  #value = 1;
  override show() { void this.#value; }
}`, "bug:6", "review:7")
}

func TestUnresolvedVirtualDispatch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Open {
  constructor() { this.run(); }
  run() {}
}`, "review:2")
}

func TestPrivateHelpersAreNotOpenOverrides(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Example {
  constructor() { this.init(); this.#start(); }
  private init() {}
  #start() {}
}`)
}

func TestStaticInitialization(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Missing {
  static label: string;
}

class Ready {
  static label: string = "ready";
}
class Partial {
  static label: string | undefined;
  static subtitle?: string;
}
class MemberDeclaration {
  declare static label: string;
}
class Block {
  static label: string;
  static { Block.label = "ready"; }
}
declare class Declared {
  static label: string;
}
declare namespace Ambient {
  class Nested { static label: string; }
}`, "bug:2")
}

func TestStaticOrderingThroughMethodsAndBlocks(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Early {
  static read() { return Early.value.toUpperCase(); }
  static observed = Early.read();
  static value: string;
  static { Early.value = "ready"; }
}
class Safe {
  static value: string;
  static { Safe.value = "ready"; }
  static read() { return Safe.value.toUpperCase(); }
  static observed = Safe.read();
}
class MissingDespiteUnrelatedBlock {
  static label: string;
  static { const other = 1; }
}`, "bug:3", "bug:14")
}

func TestBodylessAndComputedMembers(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `class Overloaded {
  constructor(value: string);
  constructor(value?: string) { this.run(); }
  run() {}
}
abstract class Abstract {
  constructor() { this.run(); }
  abstract run(): void;
}
abstract class AbstractChild extends Abstract {
  abstract override run(): void;
}
const key = "run";
class Computed {
  constructor() { this.run(); }
  [key]() {}
}
class Child extends Computed {
  value = "ready";
  override [key]() { this.value.toUpperCase(); }
}`, "review:3", "review:7", "review:15")
}

func TestUnnamedClassAndDeferredConstructorCall(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `export default class {
  constructor() {
    const later = () => this.run();
    later;
    this.run();
  }
  run() {}
}`, "review:5")
}

func TestDecoratedDerivedNestedSuper(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function decorated(value: unknown) {}
class Base {}
@decorated
class Derived extends Base {
  constructor() { if (true) { super(); } }
}
class Plain extends Base {
  constructor() { super(); }
}`, "bug:5")
}

func TestReassignedClosureIsNotProvenEarly(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s18.Analyze, `function safe() {
  let read = () => later;
  read = () => "safe";
  read();
  const later = "ready";
}`)
}
