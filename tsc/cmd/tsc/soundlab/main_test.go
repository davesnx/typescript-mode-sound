package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func project(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	for file, text := range map[string]string{
		"tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true,"sound":false,"noCheck":true},"files":["index.ts"]}`,
		"index.ts":      source,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFiveRules(t *testing.T) {
	t.Parallel()
	dir := project(t, `function clear(p: { name?: string }) { delete p.name; }
function greet(p: { name?: string }) {
  if (p.name !== undefined) {
    clear(p);
    p.name.toUpperCase();
  }
}
function convert(x: number): number;
function convert(x: string): string;
function convert(x: number | string): number | string { return 42; }
function fail() { throw "offline"; }
/** @throws {never} */
function load() { fail(); }
Promise.reject("offline");
const read = () => value;
read();
const value = "ready";
declare function external(): Promise<void>;
external();
`)
	var out, stderr bytes.Buffer
	code := run(t.Context(), dir, "S6,S11,s16,S17,S18,S6", &out, &stderr)
	if code != 1 || stderr.Len() != 0 {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
	for _, want := range []string{
		"index.ts:5:5 S6 bug:", " S11 bug:", " S16 bug:", " S17 bug:", " S18 bug:", " S17 review:",
		"Rules: 5, bugs: 5, reviews: 1, TypeScript diagnostics: 0",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "index.js")); !os.IsNotExist(err) {
		t.Fatalf("expected no output file, got %v", err)
	}
}

func TestReviewOnlyAndInvalidInputs(t *testing.T) {
	t.Parallel()
	dir := project(t, `declare function external(): Promise<void>;
external();
const read = () => value;
read();
const value = "ready";`)
	var out, stderr bytes.Buffer
	config := filepath.Join(dir, "tsconfig.json")
	if code := run(t.Context(), config, "S17", &out, &stderr); code != 0 || !strings.Contains(out.String(), " S17 review:") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
	if run(t.Context(), config, "S24", &out, &stderr) != 2 || !strings.Contains(stderr.String(), "unknown rule") {
		t.Fatal("unknown rule must fail explicitly")
	}
	if run(t.Context(), config+".missing", "", &out, &stderr) != 2 || !strings.Contains(stderr.String(), "TS5083") {
		t.Fatalf("expected a missing config error, got %s", stderr.String())
	}
}

func TestAllRulesOnComputedNamesAndPatterns(t *testing.T) {
	t.Parallel()
	dir := project(t, `const key = "method";
class Base { method(): number { return 42; } }
class Child extends Base { override [key](): number { return 1; } }
interface Child { [key](): number; }
const method = new Base().method;
method();
function numeric({ id }: { id: number }, x: number): x is number { return Number.isFinite(x); }
const trap = "get";
new Proxy({ run() {} }, { [trap]() { return () => {}; } }).run();`)
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "", &out, &stderr); code != 0 || !strings.Contains(out.String(), "Rules: 23, bugs: 0") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestCompilerDiagnosticsStaySeparate(t *testing.T) {
	t.Parallel()
	dir := project(t, `const x: string = 42;`)
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "", &out, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "TS2322") || !strings.Contains(out.String(), "Rules: 23, bugs: 0, reviews: 0, TypeScript diagnostics: 1") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestRejectedCallbackLocation(t *testing.T) {
	t.Parallel()
	dir := project(t, `async function run(cb: () => Promise<void>, onError: () => Promise<void>) {
  try { await cb(); } catch {
    await onError();
  }
}
declare function task(): Promise<void>;
run(task, task);
declare const worker: {start(): Promise<void>};
async function start() { await worker.start(); }
start();`)
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "S17", &out, &stderr); code != 0 || stderr.Len() != 0 ||
		!strings.Contains(out.String(), "index.ts:7:1 S17 review:") || !strings.Contains(out.String(), "await onError() on line 3") ||
		!strings.Contains(out.String(), "await worker.start() on line 9") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestBypassedHandoffLocation(t *testing.T) {
	t.Parallel()
	dir := project(t, `declare function render(): string | Promise<string>;
function sync() {
  const result = render();
  if (typeof result !== "string") {
    throw new Error("async result");
  }
  try { throw "caught"; } catch {}
  return result;
}
function partial(flag: boolean) {
  const p = Promise.reject("lost");
  if (flag) return;
  p.catch(() => {});
}
async function later() {
  const p = Promise.reject("late");
  await render();
  await p;
}`)
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "S17", &out, &stderr); code != 0 || stderr.Len() != 0 ||
		!strings.Contains(out.String(), "index.ts:3:9 S17 review: throw on line 5") ||
		!strings.Contains(out.String(), "index.ts:11:9 S17 review: return on line 12") ||
		!strings.Contains(out.String(), "index.ts:16:9 S17 review: await on line 17") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestPromiseGuardLocation(t *testing.T) {
	t.Parallel()
	dir := project(t, `declare function load(): string | Promise<string>;
const isAsync = (x: unknown): x is Promise<string> => x instanceof Promise;
function render() {
  const result = load();
  return isAsync(result) ? result : result.toUpperCase();
}
function sync() {
  const result = load();
  if (isAsync(result)) throw "async result";
  return result;
}
function partial(flag: boolean) {
  const result = load();
  if (result instanceof Promise && flag) return result;
}`)
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "S17", &out, &stderr); code != 0 || stderr.Len() != 0 ||
		!strings.Contains(out.String(), "index.ts:4:9 S17 review: guard on line 5 uses instanceof Promise and can miss a Promise from another realm") ||
		!strings.Contains(out.String(), "index.ts:8:9 S17 review: throw on line 9") ||
		!strings.Contains(out.String(), "index.ts:13:9 S17 review: Promise handoff is not proved on every path") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestStoredPromiseLocations(t *testing.T) {
	t.Parallel()
	dir := project(t, `declare function load(): Promise<string>;
async function stream() {
  const callbacks: Promise<string>[] = [];
  const add = () => callbacks.push(load());
  callbacks.push(load().then(value => { add(); return value; }));
  await Promise.all(callbacks);
}
async function save() {
  const saves: Promise<string>[] = [];
  const add = () => saves.push(load().catch(e => e));
  add();
  for (const save of saves) await save;
}
async function late() {
  const jobs: Promise<string>[] = [];
  await Promise.all(jobs);
  jobs.push(load());
}`)
	var out, stderr bytes.Buffer
	code := run(t.Context(), dir, "S17", &out, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "index.ts:10:32 TS2345") ||
		!strings.Contains(out.String(), "index.ts:4:36 S17 review: Promise.all(callbacks) on line 6 may run before this insertion") ||
		!strings.Contains(out.String(), "index.ts:10:32 S17 review: loop over saves on line 12 may leave later rejections unhandled") ||
		!strings.Contains(out.String(), "index.ts:17:13 S17 review: Promise.all(jobs) on line 16 does not include this later insertion") ||
		!strings.Contains(out.String(), "Rules: 1, bugs: 0, reviews: 3, TypeScript diagnostics: 1") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}

func TestImportedRejectionLocation(t *testing.T) {
	t.Parallel()
	dir := project(t, `import { load, fail } from "./work";
load();
fail();`)
	source := `declare function fetchData(): Promise<number>;
export async function load() {
  await fetchData();
}
export async function fail() {
  throw "offline";
}`
	if err := os.WriteFile(filepath.Join(dir, "work.ts"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run(t.Context(), dir, "S17", &out, &stderr); code != 1 || stderr.Len() != 0 ||
		!strings.Contains(out.String(), "index.ts:2:1 S17 review:") || !strings.Contains(out.String(), "work.ts:3:3") ||
		!strings.Contains(out.String(), "index.ts:3:1 S17 bug:") || !strings.Contains(out.String(), "work.ts:6:3") {
		t.Fatalf("exit %d: %s%s", code, stderr.String(), out.String())
	}
}
