package compiler_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func soundProgram(code string, sound core.Tristate) *compiler.Program {
	return soundFiles(map[string]string{"/input.ts": code}, sound)
}

func soundFiles(files map[string]string, sound core.Tristate) *compiler.Program {
	fs := bundled.WrapFS(vfstest.FromMap(files, true))
	p := compiler.NewProgram(compiler.ProgramOptions{
		Host: compiler.NewCompilerHost("/", fs, bundled.LibPath(), nil, nil, nil),
		Config: &tsoptions.ParsedCommandLine{ParsedConfig: &tsoptions.ParsedOptions{
			FileNames: []string{"/input.ts"},
			CompilerOptions: &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Sound: sound, Strict: core.TSTrue, Declaration: core.TSTrue,
			},
		}},
	})
	p.BindSourceFiles()
	return p
}

func TestSoundPackageEffects(t *testing.T) {
	t.Parallel()
	const library = `type Person = { name?: string; other?: string };
function erase(p: Person) { delete p.name; }
export function clear(p: Person) { erase(p); }
export function identity(p: Person) { return p; }
export function dispatch(which: "first", work: () => void): void;
export function dispatch(which: "second", work: () => void): void;
export function dispatch(which: string, run: () => void) { run(); }
export const apply: (f: () => void) => void = cb => cb();
export const dual: { (n: 1, f: () => void): () => void; (n: 2, f: () => void): () => void } =
  function(n, cb) { return function() { return arguments.length ? cb() : cb(); }; };
export const run = (cb: () => void) => cb();
export function wrap(cb: () => void) { return () => cb(); }
export function wrapBlock(cb: () => void) { return () => { cb(); }; }
export function skip(cb: () => void, shouldRun: boolean) { if (shouldRun) cb(); }
export function restore(p: Person) { delete p.name; p.name = "restored"; }
export function read(p: Person) { return p.name; }
export function sometimes(p: Person, yes: boolean) { if (yes) delete p.name; }
export class Tool { clear(p: Person) { delete p.name; } }`
	const client = `import { clear as remove, run, wrap, wrapBlock, apply, dispatch, skip, restore, read, sometimes, Tool } from "helpers";
type Person = { name?: string };
function inspect(p: Person) {
  if (p.name) { read(p); p.name.toUpperCase(); }
  if (p.name) { remove(p); p.name.toUpperCase(); }
  if (p.name) { sometimes(p, false); p.name.toUpperCase(); }
  if (p.name) { restore(p); p.name.toUpperCase(); }
  if (p.name) { run(() => { delete p.name; }); p.name.toUpperCase(); }
  const tool = new Tool();
  if (p.name) { tool.clear(p); p.name.toUpperCase(); }
}
function start() {
  const later = wrap(() => text.toUpperCase());
  run(() => text.toUpperCase());
  dispatch("second", () => text.toUpperCase());
  apply(() => text.toUpperCase());
  skip(() => text.toUpperCase(), false);
  wrapBlock(() => text.toUpperCase())();
  later();
  const text = "ready";
  later();
}`
	for _, mode := range []core.Tristate{core.TSTrue, core.TSFalse} {
		producer := soundProgram(library, mode)
		producer.Options().RemoveComments = core.TSTrue
		if ds := producer.GetSemanticDiagnostics(t.Context(), nil); len(ds) > 0 {
			t.Fatal(ds)
		}
		files := map[string]string{}
		producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
			files[name] = text
			return nil
		}})
		decl := files["/input.d.ts"]
		if strings.Contains(decl, "identity(/* @sound returns") {
			t.Errorf("non-callable argument marked as a callback:\n%s", decl)
		}
		if mode == core.TSTrue && strings.Count(decl, "/* @sound deferred */") != 2 {
			t.Errorf("lost deferred callback on overloads:\n%s", decl)
		}
		if decl == "" || files["/input.js"] == "" || strings.Contains(files["/input.js"], "@sound") || mode == core.TSFalse && strings.Contains(decl, "@sound") {
			t.Fatal(files)
		}
		for _, consume := range []core.Tristate{core.TSTrue, core.TSFalse} {
			p := soundFiles(map[string]string{"/input.ts": client, "/node_modules/helpers/index.d.ts": decl}, consume)
			if ds := p.GetSyntacticDiagnostics(t.Context(), nil); len(ds) > 0 {
				t.Fatalf("%v\n%s", ds, decl)
			}
			var codes []int32
			for _, d := range p.GetSemanticDiagnostics(t.Context(), nil) {
				codes = append(codes, d.Code())
			}
			var want []int32
			if mode == core.TSTrue && consume == core.TSTrue {
				want = []int32{100076, 100076, 100076, 100080, 100080, 100080, 100080, 100080}
			}
			if !slices.Equal(codes, want) {
				t.Errorf("producer=%v consumer=%v: got %v, want %v\n%s", mode, consume, codes, want, decl)
			}
		}
	}
}

func soundDiagnostics(t *testing.T, code string, sound core.Tristate) []*ast.Diagnostic {
	t.Helper()
	p := soundProgram(code, sound)
	ctx := t.Context()
	if ds := p.GetSyntacticDiagnostics(ctx, nil); len(ds) != 0 {
		return ds
	}
	return slices.Concat(p.GetProgramDiagnostics(), p.GetGlobalDiagnostics(ctx), p.GetSemanticDiagnostics(ctx, nil))
}

func TestSoundEffectsThroughControlFlow(t *testing.T) {
	t.Parallel()
	const code = `type Person = { name?: string };
function erase(p: Person) { delete p.name; }
function upper(p: Person) {
  if (p.name === undefined) return;
  erase(p);
  return p.name.toUpperCase();
}
function indirect(run: (cb: () => void) => void) {
  run(() => text.toUpperCase());
  const text = "ready";
}
indirect(cb => queueMicrotask(cb));
indirect(cb => cb());
function convert(x: string): string;
function convert(x: number): number;
function convert(x: string | number): string | number {
  switch (typeof x) {
    case "string": return 42;
    default: return x;
  }
}`
	if ds := soundDiagnostics(t, code, core.TSFalse); len(ds) != 0 {
		t.Fatal(ds)
	}
	ds := soundDiagnostics(t, code, core.TSTrue)
	if len(ds) != 3 || ds[0].Code() != 100076 || ds[1].Code() != 100080 || ds[2].Code() != 100077 {
		t.Fatal(ds)
	}
}

func TestSoundContractEmit(t *testing.T) {
	t.Parallel()
	p := soundProgram(`export function fail<E>(error: E): never throws E { throw error; }
export type F = () => void throws "bad";
export const echo = (): void throws "arrow" => { throw "arrow"; };
type Failure = { kind: string };
export function failWithObject(): void throws Failure { throw { kind: "failed" }; }
export class Job { start(): void throws never {} }`, core.TSTrue)
	if ds := p.GetSyntacticDiagnostics(t.Context(), nil); len(ds) != 0 {
		t.Fatal(ds)
	}
	if ds := p.GetSemanticDiagnostics(t.Context(), nil); len(ds) != 0 {
		t.Fatal(ds)
	}
	files := map[string]string{}
	p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
		files[name] = text
		return nil
	}})
	js, declarations := files["/input.js"], files["/input.d.ts"]
	if strings.Contains(js, "throws") || !strings.Contains(js, "throw error;") {
		t.Fatal(files)
	}
	for _, clause := range []string{"throws E", `throws "bad"`, "throws never", `throws "arrow"`, "type Failure", "throws Failure"} {
		if !strings.Contains(declarations, clause) {
			t.Errorf("missing %s in %s", clause, declarations)
		}
	}
}

func TestSoundDeclarationConsumers(t *testing.T) {
	t.Parallel()
	producer := soundProgram(`export async function read() { return 42; }
export declare function load(): Promise<number, "offline"> throws never;
export function fail<E>(reason: E): never throws E { throw reason; }
export type Nested = Promise<Promise<string, "*/">, "outer">;
export class Task extends Promise<number, "network"> {}
export namespace Local {
  export type Promise<T, U> = [T, U];
  export type Pair = Promise<string, number>;
}`, core.TSTrue)
	producer.Options().RemoveComments = core.TSTrue
	if ds := producer.GetSemanticDiagnostics(t.Context(), nil); len(ds) != 0 {
		t.Fatal(ds)
	}
	var decl string
	producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
		if name == "/input.d.ts" {
			decl = text
		}
		return nil
	}})
	const client = `import { read, load, fail, Local, Nested, Task } from "lib";
const pair: Local.Pair = ["a", 1];
const value: Promise<number> = read();
declare const task: Task;
export const result: Promise<number> = task;
load().catch(() => 0);
export { pair, value };`
	for _, sound := range []core.Tristate{core.TSFalse, core.TSTrue} {
		code := client
		if sound == core.TSTrue {
			code += `
export const safe: Promise<number, never> = read();
export const typed: Promise<number, "network"> = task;
export const nested: Nested = null! as Promise<Promise<string, "*/">, "outer">;
load().catch(reason => { const s: "offline" = reason; return s; });
try { fail<"closed">("closed"); } catch (e: "closed") {}
load();`
		}
		p := soundFiles(map[string]string{"/input.ts": code, "/node_modules/lib/index.d.ts": decl}, sound)
		if ds := p.GetSyntacticDiagnostics(t.Context(), nil); len(ds) != 0 {
			t.Errorf("sound=%v: %v\n%s", sound, ds, decl)
			continue
		}
		ds := p.GetSemanticDiagnostics(t.Context(), nil)
		if sound == core.TSFalse && len(ds) != 0 || sound == core.TSTrue && (len(ds) != 1 || ds[0].Code() != 100079) {
			t.Errorf("sound=%v: %v\n%s", sound, ds, decl)
		}
	}
}

func TestSoundAsyncInference(t *testing.T) {
	t.Parallel()
	const code = `async function fail() { throw "offline"; }
async function recover() {
  try { return await fail(); } catch { return 0; }
}
async function adopt() { try { return fail(); } catch { return 0; } }
export const a: Promise<unknown, "offline"> = fail();
export const b: Promise<number | void, never> = recover();
export const c: Promise<number | void, "offline"> = adopt();
a.catch(() => {});
c.catch(() => {});
fail().catch(reason => { const s: "offline" = reason; return s; });`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
		t.Fatal(ds)
	}
}

func TestSoundInstantiatedErrors(t *testing.T) {
	t.Parallel()
	const code = `function fail<T>(reason: T): never throws T { throw reason; }
declare function externalFail<T>(reason: T): never throws T;
try { fail<"invalid">("invalid"); } catch (error: "invalid") {}
try { externalFail<"closed">("closed"); } catch (error: "closed") {}
declare const task: Promise<number, "offline">;
async function recover() {
  try { return await task; } catch (e: "offline") { return e.length; }
}
async function forward() { return task; }
async function call() { externalFail<"closed">("closed"); }
async function empty() { await Promise.reject(); }
export const a: Promise<number, never> = recover();
export const b: Promise<number, "offline"> = forward();
export const c: Promise<void, "closed"> = call();
export const d: Promise<void, undefined> = empty();
Promise.allSettled([a, b, c, d]);`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
		t.Fatal(ds)
	}
}

func TestSoundRecursiveEffects(t *testing.T) {
	t.Parallel()
	const code = `class Dispatcher {
  dispatch(again: boolean): string | Promise<string> {
    if (again) return (async () => String(await this.dispatch(false)))();
    return "done";
  }
}
function run(): string | (() => string) {
  return () => {
    try { run(); } catch (error) { return String(error); }
    return "done";
  };
}`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
		t.Fatal(ds)
	}
}

func TestSoundCallbackThrows(t *testing.T) {
	t.Parallel()
	const code = `function invoke<T, E>(work: () => T throws E): T throws E { return work(); }
function safe(): number throws "no" {
  return invoke((): number throws "no" => { throw "no"; });
}
function unsafe(): number throws never {
  return invoke((): number throws "no" => { throw "no"; });
}`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 1 || ds[0].Code() != 100078 {
		t.Fatal(ds)
	}
}

func TestSoundExpressionBody(t *testing.T) {
	t.Parallel()
	const code = `declare function risky(): number throws "broken";
const accepted: () => number throws "broken" = () => risky();
const rejected: () => number throws never = () => risky();`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 1 || ds[0].Code() != 2322 {
		t.Fatal(ds)
	}
}

func TestSoundDeclaredRejection(t *testing.T) {
	t.Parallel()
	const code = `declare function load(): Promise<string, "offline"> throws never;
declare function parse(text: string): number throws "invalid";
async function read(): Promise<number, "offline" | "invalid"> { return parse(await load()); }
read();
const handled = read();
handled.catch(() => {});
declare function safe(): Promise<number, never>;
safe();
new Promise<number, never>(() => { throw "bad"; }).catch(() => {});
new Promise<number, never>(resolve => { resolve(1); throw "ignored"; }).catch(() => {});`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 2 || ds[0].Code() != 100079 || ds[1].Code() != 100079 {
		t.Fatal(ds)
	}
}

func TestSoundPromiseChains(t *testing.T) {
	t.Parallel()
	const code = `declare const task: Promise<number, "network">;
const recover: Promise<number, never> = task.catch(() => 0);
const forward: Promise<number, "network"> = task.then(n => n + 1);
const replace: Promise<number, "replacement"> = task.catch(() => { throw "replacement"; });
const cleanup: Promise<number, "network" | "cleanup"> = task.finally(() => { throw "cleanup"; });
const adopted: Promise<number, "network" | "bad"> = task.then(() => Promise.reject("bad"));
const all: Promise<[number, number], "network" | "bad"> = Promise.all([task, adopted]);
new Promise<void>((_, reject) => reject()).catch(() => {});
Promise.allSettled([recover, forward, replace, cleanup, adopted, all]);`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
		t.Fatal(ds)
	}
}

func TestSoundDiscardedPromiseChains(t *testing.T) {
	t.Parallel()
	const code = `declare function fetchConfig(): Promise<string, "offline"> throws never;
async function loadPort(): Promise<number, "offline"> { return Number(await fetchConfig()); }
loadPort().catch(() => 8080);
loadPort().catch(() => { throw "fallback failure"; }).catch(() => 8080);
Promise.resolve(1).catch(() => { throw "unreachable"; });
`
	for _, expr := range []string{
		`loadPort().catch(() => { throw "fallback failure"; });`,
		`void loadPort().catch(() => Promise.reject("again"));`,
		`fetchConfig().then(text => text.length);`,
		`fetchConfig().finally(() => {});`,
		`loadPort().finally(() => {});`,
		`const task = loadPort(); task.catch(() => { throw "again"; });`,
		`function f(task: Promise<number, "offline">) { task.finally(() => {}); }`,
	} {
		if ds := soundDiagnostics(t, code+expr, core.TSTrue); len(ds) != 1 || ds[0].Code() != 100079 || ds[0].Pos() < len(code) {
			t.Errorf("%s: %v", expr, ds)
		}
	}
}

func TestSoundContracts(t *testing.T) {
	t.Parallel()
	const code = `function fail(): never throws "invalid" { throw "invalid"; }
function recovered(): number throws never {
  try { fail(); } catch (error: "invalid") { const v: "invalid" = error; return v.length; }
}
function inferred() { try { fail(); } catch (error) { const v: "invalid" = error; return v; } }
const accepts: () => void throws string = fail;
declare const task: Promise<number, "offline">;
const handled = task.catch(reason => { const v: "offline" = reason; return v; });
const plain: Promise<number> = task;
export { recovered, inferred, accepts, handled, plain };`
	if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
		t.Fatal(ds)
	}
	if ds := soundDiagnostics(t, code, core.TSFalse); len(ds) == 0 {
		t.Fatal("throws syntax leaked into ordinary TypeScript")
	}
}

func TestSoundContractViolations(t *testing.T) {
	t.Parallel()
	for _, code := range []string{
		`function bad(): void throws never { throw "offline"; }`,
		`declare function fail(): void throws "offline"; try { fail(); } catch (e: number) {}`,
		`declare function externalCall(): void; try { externalCall(); } catch (e: string) {}`,
		`declare function fail(): void throws string; const bad: () => void throws never = fail;`,
		`declare const p: Promise<number, string>; p.catch((e: number) => e.toFixed());`,
		`declare const p: Promise<number, string>; const q: Promise<number, never> = p;`,
	} {
		ds := soundDiagnostics(t, code, core.TSTrue)
		if len(ds) != 1 || ds[0].Code() < 2000 || ds[0].Code() == 2314 || ds[0].Code() == 2707 {
			t.Errorf("%s: expected one contract diagnostic, got %v", code, ds)
		}
	}
}

func TestSoundOverloadConstructor(t *testing.T) {
	t.Parallel()
	p := soundProgram(`
type Path<T> = null extends T ? Path<Exclude<T, null>> : T;
declare class Query<T, E = unknown> {
    filter(x: Path<T>): void;
    schema(): T extends string ? 1 : 2;
    readonly event: E;
}
function query<T>(s: T): Query<T, T extends object ? T : never>;
function query(s: any): Query<any> { return new Query(); }
const bad: number = query({ key: "ok" }).event;`, core.TSTrue)
	ds := p.GetSemanticDiagnostics(t.Context(), nil)
	ds = append(ds, p.GetGlobalDiagnostics(t.Context())...)
	if len(ds) != 1 || ds[0].Code() != 2322 {
		t.Fatalf("expected only the invalid assignment, got %v", ds)
	}
}

func TestSoundChecksInProgram(t *testing.T) {
	t.Parallel()
	const code = `function remove(p: { name?: string }) { delete p.name; }
function read(p: { name?: string }) { if (p.name !== undefined) { remove(p); p.name.toUpperCase(); } }
function convert(x: string): string;
function convert(x: number): number;
function convert(x: string | number): string | number { return 42; }
/** @throws {never} */
function fail() { throw "oops"; }
Promise.reject("oops");
function getText() { return text; }
getText();
const text = "ready";`
	if ds := soundDiagnostics(t, code, core.TSFalse); len(ds) != 0 {
		t.Fatal(ds)
	}
	ds := soundDiagnostics(t, code, core.TSTrue)
	var codes []int32
	for _, d := range ds {
		codes = append(codes, d.Code())
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int32{100076, 100077, 100078, 100079, 100080}) {
		t.Fatalf("%v: %v", codes, ds)
	}
}
