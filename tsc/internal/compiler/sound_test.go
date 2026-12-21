package compiler_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/execute/incremental"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/testutil/jstest"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func soundProgram(code string, sound core.Tristate) *compiler.Program {
	return soundFiles(map[string]string{"/input.ts": code}, sound)
}

func soundFiles(files map[string]string, sound core.Tristate) *compiler.Program {
	return soundProject(files, []string{"/input.ts"}, &core.CompilerOptions{
		Target: core.ScriptTargetES2022, Sound: sound, Strict: core.TSTrue, Declaration: core.TSTrue,
	})
}

func soundProject(files map[string]string, roots []string, opts *core.CompilerOptions) *compiler.Program {
	fs := bundled.WrapFS(vfstest.FromMap(files, true))
	p := compiler.NewProgram(compiler.ProgramOptions{
		Host: compiler.NewCompilerHost("/", fs, bundled.LibPath(), nil, nil, nil),
		Config: &tsoptions.ParsedCommandLine{ParsedConfig: &tsoptions.ParsedOptions{
			FileNames: roots, CompilerOptions: opts,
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
type Person = { name?: string; other?: string };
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
  const later = wrap(() => { text.toUpperCase(); });
  run(() => { text.toUpperCase(); });
  dispatch("second", () => { text.toUpperCase(); });
  apply(() => { text.toUpperCase(); });
  skip(() => { text.toUpperCase(); }, false);
  wrapBlock(() => { text.toUpperCase(); })();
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
			input := client
			if mode == core.TSFalse {
				input = "/* @sound assume helpers */\n" + input
			}
			p := soundFiles(map[string]string{"/input.ts": input, "/node_modules/helpers/index.d.ts": decl, "/node_modules/helpers/index.js": files["/input.js"]}, consume)
			if ds := p.GetSyntacticDiagnostics(t.Context(), nil); len(ds) > 0 {
				t.Fatalf("%v\n%s", ds, decl)
			}
			var codes []int32
			for _, d := range p.GetSemanticDiagnostics(t.Context(), nil) {
				codes = append(codes, d.Code())
			}
			var want []int32
			if consume == core.TSTrue {
				if mode == core.TSTrue {
					want = []int32{100076, 100076, 100076, 100076, 100076}
				} else {
					want = []int32{2345, 100076, 2345, 100076, 2345, 100076, 2345, 100076, 100076, 2345, 100076}
				}
				want = append(want, 100080, 100080, 100080, 100080, 100080, 100080)
			}
			if !slices.Equal(codes, want) {
				t.Errorf("producer=%v consumer=%v: got %v, want %v\n%s", mode, consume, codes, want, decl)
			}
		}
	}
}

func soundDiagnostics(t *testing.T, code string, sound core.Tristate) []*ast.Diagnostic {
	t.Helper()
	return soundProgramDiagnostics(t, soundProgram(code, sound))
}

func soundProgramDiagnostics(t *testing.T, p *compiler.Program) []*ast.Diagnostic {
	t.Helper()
	ctx := t.Context()
	if ds := p.GetSyntacticDiagnostics(ctx, nil); len(ds) != 0 {
		return ds
	}
	return slices.Concat(p.GetProgramDiagnostics(), p.GetGlobalDiagnostics(ctx), p.GetSemanticDiagnostics(ctx, nil))
}

func TestSoundLibraryInheritance(t *testing.T) {
	t.Parallel()
	const source = `const nodes = document.querySelectorAll("input");
const elements: NodeListOf<HTMLInputElement> = nodes;
function widen(it: ArrayIterator<HTMLInputElement>) {
  const alias: ArrayIterator<Element> = it;
  alias.toArray().push(document.body);
}`
	p := soundProject(map[string]string{"/input.ts": source}, []string{"/input.ts"}, &core.CompilerOptions{
		Target: core.ScriptTargetESNext, Sound: core.TSTrue, Strict: core.TSTrue,
	})
	checkSoundRejection(t, p, 2375, "alias:")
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
  run(() => { text.toUpperCase(); });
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
	if len(ds) != 4 || ds[0].Code() != 100076 || ds[1].Code() != 100080 || ds[2].Code() != 100080 || ds[3].Code() != 100077 {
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
type Cell = { a?: string; b?: string };
export function first(cell: Cell, n: number) {
  if (n > 0) second(cell, n - 1);
  delete cell.a;
}
export function second(cell: Cell, n: number) {
  if (n > 0) first(cell, n - 1);
  delete cell.b;
}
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
	if !strings.HasPrefix(declarations, "/* @sound contract */\n") {
		t.Fatalf("missing sound contract header: %s", declarations)
	}
	if strings.Count(declarations, "/* @sound writes a,b */") != 2 {
		t.Errorf("expected both recursive exports to include both writes: %s", declarations)
	}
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
	var decl, js string
	producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
		if name == "/input.d.ts" {
			decl = text
		} else if name == "/input.js" {
			js = text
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
declare const source: Promise<Promise<string, "*/">, "outer">;
export const nested: Nested = source;
load().catch(reason => { const s: "offline" = reason; return s; });
try { fail<"closed">("closed"); } catch (e: "closed") {}
load();`
		}
		p := soundFiles(map[string]string{"/input.ts": code, "/node_modules/lib/index.d.ts": decl, "/node_modules/lib/index.js": js}, sound)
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
		`declare const p: Promise<number, string>; const q: Promise<number, never> = p;`,
	} {
		ds := soundDiagnostics(t, code, core.TSTrue)
		if len(ds) != 1 || ds[0].Code() < 2000 || ds[0].Code() == 2314 || ds[0].Code() == 2707 {
			t.Errorf("%s: expected one contract diagnostic, got %v", code, ds)
		}
	}
	ds := soundDiagnostics(t, `declare const p: Promise<number, string>; p.catch((e: number) => e.toFixed());`, core.TSTrue)
	if len(ds) != 2 || ds[0].Code() != 100079 || ds[1].Code() != 2345 {
		t.Fatalf("expected an unhandled rejection and an incompatible handler, got %v", ds)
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

func checkSoundRejection(t *testing.T, p *compiler.Program, code int32, site string) {
	t.Helper()
	checkSoundRejections(t, p, soundRejection{"/input.ts", code, site})
}

type soundRejection struct {
	file string
	code int32
	site string
}

func checkSoundRejections(t *testing.T, p *compiler.Program, expected ...soundRejection) {
	t.Helper()
	ds := soundProgramDiagnostics(t, p)
	if len(ds) != len(expected) {
		t.Fatalf("want %v, got %v", expected, ds)
	}
	for _, want := range expected {
		i := slices.IndexFunc(ds, func(d *ast.Diagnostic) bool {
			return d.File() != nil && d.File().FileName() == want.file && d.Code() == want.code &&
				strings.HasPrefix(d.File().Text()[d.Pos():], want.site)
		})
		if i < 0 {
			t.Fatalf("want TS%d in %s at %q, got %v", want.code, want.file, want.site, ds)
		}
		ds = slices.Delete(ds, i, i+1)
	}
}

const vectorLibrary = `export function take<T>(/* @sound requires dense */ xs: readonly T[], /* @sound requires split xs; returns parts */ k: number) {
  return [Object.freeze(xs.slice(0,k)), Object.freeze(xs.slice(k))] as const;
}
export function cat<T>(/* @sound requires dense */ xs: readonly T[], /* @sound requires append xs; returns concat */ ys: readonly T[]) {
  return Object.freeze([...xs, ...ys]);
}
export function packetOf<T>(/* @sound requires dense */ xs: readonly T[], /* @sound requires length xs; returns packet */ n: number) {
  return [n, xs] as const;
}
`

func TestSoundGuarantees(t *testing.T) {
	t.Parallel()
	t.Run("04-recursive-constraint", func(t *testing.T) {
		t.Parallel()
		const constraint = `type Check<T, U extends Job<T>> = U; type Alias<T> = Check<T, Ref<T>>;
`
		const base = `interface Job<T> { readonly result: T; get(): Cursor<Job<T>> }
interface Key<T> extends Job<T> { readonly key: string }
interface Cursor<in out T> { next(): IteratorResult<T, T extends Job<infer X> ? X : never> }
`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			const types = base + `interface Ref<T> extends Key<T> { readonly name: string; get(): Cursor<Job<T>> }`
			for _, source := range []string{constraint + types, types + constraint} {
				checkSoundRejections(t, soundProgram(source, core.TSTrue))
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			const types = base + `interface Ref<T> extends Key<T> { readonly name: string; get(): Cursor<Ref<T>> }`
			sites := map[int]string{2344: "Ref<T>>;", 2430: "Ref<T> extends"}
			for _, source := range []string{constraint + types, types + constraint} {
				ds := soundDiagnostics(t, source, core.TSTrue)
				if len(ds) != 2 || ds[0].Code() == ds[1].Code() {
					t.Fatal(ds)
				}
				for _, d := range ds {
					if site := sites[int(d.Code())]; site == "" || !strings.HasPrefix(source[d.Pos():], site) {
						t.Fatal(d)
					}
					for len(d.MessageChain()) == 1 {
						d = d.MessageChain()[0]
					}
					if !strings.Contains(d.String(), "name, key") {
						t.Fatal(d)
					}
				}
			}
		})
	})
	t.Run("04-recursive-diagnostic", func(t *testing.T) {
		t.Parallel()
		const declarations = `interface Job<T> { readonly result: T; get(): Cursor<Job<T>> }
interface Key<T> extends Job<T> { readonly key: string }
interface Ref<T> { readonly key: string; readonly name: string; readonly result: T; get(): Cursor<Ref<T>> }
interface Cursor<in out T> { next(): IteratorResult<T, T extends Job<infer X> ? X : never> }
declare function consume<X>(x: Key<X>): void;
`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkSoundRejections(t, soundProgram(declarations+`declare const ref: Key<number>; consume(ref); consume(ref);`, core.TSTrue))
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			source := declarations + `declare const ref: Ref<number>; consume(ref); consume(ref);`
			ds := soundDiagnostics(t, source, core.TSTrue)
			if len(ds) != 2 || ds[0].Pos() == ds[1].Pos() {
				t.Fatal(ds)
			}
			var messages [2][]string
			for i, d := range ds {
				if d.Code() != 2345 || !strings.HasPrefix(source[d.Pos():], "ref)") {
					t.Fatal(d)
				}
				for {
					messages[i] = append(messages[i], d.String())
					if len(d.MessageChain()) != 1 {
						break
					}
					d = d.MessageChain()[0]
				}
			}
			if !slices.Equal(messages[0], messages[1]) || !strings.Contains(messages[0][len(messages[0])-1], "this: never") {
				t.Fatalf("first: %v\nsecond: %v", messages[0], messages[1])
			}
		})
	})
	const firstChild = `export {};
const proto = { toString() { return "base"; } };
const one = Object.defineProperty(Object.assign(Object.create(proto), { toString() { return "first"; } }),
  "label", { get() { return "one"; } });
`
	const secondChild = `const two = Object.assign(Object.create(proto), { label: "two", toString() { return "second"; } });`
	const secondWrite = `Object.assign(Object.create(proto), { label: "two"`
	const entry = `Object.assign(Object.create({}), { n: 1 })`
	const printable = `interface Printable { toJSON(): unknown; toString(): string }
function format(x: unknown) { return typeof x; }
const base = { toJSON(): unknown { return {}; }, toString(): string { return format(this.toJSON()); } };
`
	const printableEntry = printable + `const proto = { ...base, toJSON(this: { readonly name: string; readonly path?: string }) {
  return { name: this.name, path: this.path };
} };
`
	const addressView = `interface View {
  readonly address: string;
  readonly prefix: number;
  toString(): string;
  toJSON(): string;
}
const inspect = Symbol.for("inspect");
const proto = {
  toString(this: View): string { return format(this); },
  toJSON(this: View): string { return this.toString(); },
  [inspect](this: View): string { return this.toJSON(); }
};
`
	const addressFormatter = addressView + `const render = (s: string) => s.toUpperCase();
const format = (x: View) => ` + "`${render(x.address)}/${x.prefix}`" + `;
`
	const formatted = `String(Object.assign(Object.create(proto), { address: "host", prefix: 8 }));`
	const byteView = `interface View { readonly bytes: Uint8Array }
const proto = { toString(this: View) { return format(this); } };
const hex = (bytes: Uint8Array) => bytes.join(":");
`
	const byteFormatter = byteView + `const format = (x: View) => hex(x.bytes);
`
	const fieldGetter = `interface Field { readonly text: string }
interface View { readonly address: Field }
const render = (s: Field) => s.text;
const format = (x: View) => render(x.address);
const proto = { toString(this: View) { return format(this); } };
const field = { get text() { return late; } };
`
	const formatBytes = `String(Object.assign(Object.create(proto), { bytes: new Uint8Array(4) }));`
	largeParser := `function parse(n: number) {` + strings.Repeat(`if (n < 0) n = 0;`, 80) + `return n + offset; }`
	repeatedHelper := `function step(n: number = offset) { return n; }
function check() { ` + strings.Repeat(`step(1);`, 16) + ` }
function run() { ` + strings.Repeat(`check();`, 32) + ` step(); }`
	const divide = `function divide(n: number, /* @sound requires finite nonzero */ d: number) { return n / d; }
`
	const lookup = `function lookup(xs: string, /* @sound requires index xs */ i: number): string { return xs[i]; }
`
	const router = `interface Named { readonly name: string }
interface Router extends Named { readonly match: (path: string) => string }
function match(this: Named, path: string) { return this.name.toUpperCase() + path; }
class Concrete { name = "hi"; match = match; }
const router = new Concrete();
`
	const detached = router + `function detached<R extends Router>(r: R) { const f = r.match; return f("/"); }
const bound = { name: router.name, match: router.match.bind(router) };
`
	const routes = `class A { name = "hi"; run() { return this.name.toUpperCase(); } }
class B { id = 1; run() { return this.id.toFixed(); } }
`
	const child = `class A<T> { constructor(public value: T) {} run<R>(f: (v: T) => R) { return f(this.value); } }
class B extends A<number> {}
`
	const animals = `class Animal {}
class Dog extends Animal { bark() {} }
`
	const factory = animals + `interface Factory<T> { produce(): T }
const dogs: Factory<Dog> = { produce(): Dog { if (this !== dogs) this.produce().bark(); return new Dog(); } };
const other: Factory<Animal> = { produce: () => new Animal() };
`
	const jobs = animals + `interface Cursor<J, A> { next(): IteratorResult<J, A> }
interface Job<out A> { [Symbol.iterator](): Cursor<Job<A>, A> }
const dogs: Job<Dog> = { [Symbol.iterator](): Cursor<Job<Dog>, Dog> {
  if (this !== dogs) {
    const step = this[Symbol.iterator]().next();
    if (step.done) step.value.bark();
  }
  return { next: () => ({ done: true, value: new Dog() }) };
} };
const other: Job<Animal> = { [Symbol.iterator]() { return { next: () => ({ done: true, value: new Animal() }) }; } };
`
	const makeJob = jobs + `function make<T>(value: T): Job<T> {
  return { [Symbol.iterator]() { return { next: () => ({ done: true, value }) }; } };
}
function lazy<T>(f: () => T): Job<T> { return make(f()); }
`
	const jobCursor = jobs + `const cursor: Cursor<Job<Dog>, Dog> = { next(): IteratorResult<Job<Dog>, Dog> {
  if (this !== cursor) {
    const step = this.next();
    if (step.done) step.value.bark();
  }
  return { done: true, value: new Dog() };
} };
const source: Job<Dog> = { [Symbol.iterator]: () => cursor };
`
	const yielding = jobs + `const source: Job<Dog> = { [Symbol.iterator]() { return { next: () => ({ done: false, value: dogs }) }; } };
`
	const consumeJob = yielding + `function run<T extends Job<Animal>>(f: () => Generator<T, void, never>) {
  const step = f().next();
  if (!step.done) step.value[Symbol.iterator]();
}
`
	consumeJobMove := strings.Replace(consumeJob, "step.value[Symbol.iterator]()", "step.value[Symbol.iterator].call(other)", 1)
	const success = jobs + `interface Success<A> { readonly _tag: "Success"; readonly value: A }
const exit: Success<Job<Dog>> = { _tag: "Success", value: dogs };
`
	const resume = success + `type Steps<A> = Generator<Success<Job<Dog>>, void, Job<A>>;
function consume(it: Steps<Dog>) {
  const state = it.next();
  if (!state.done && state.value._tag === "Success") it.next(state.value.value);
}
function* precise(): Steps<Dog> { const job = yield exit; job[Symbol.iterator](); }
function* wide(): Steps<Animal> { const job = yield exit; job[Symbol.iterator](); }
`
	resumeMove := strings.Replace(resume, "Steps<Animal> { const job = yield exit; job[Symbol.iterator](); }", "Steps<Animal> { const job = yield exit; job[Symbol.iterator].call(other); }", 1)
	const asyncResume = success + `type Steps<A> = AsyncGenerator<Success<Job<Dog>>, void, Job<A>>;
export async function consume() {
  const it = run();
  const state = await it.next();
  if (!state.done) await it.next(state.value.value);
}
`
	const single = `type Steps<A, B> = Generator<Success<A>, B, NoInfer<A>>;
interface Success<A> { readonly value: A; [Symbol.iterator](): Steps<A, A> }
function succeed<A>(value: A): Success<A> {
  return { value, *[Symbol.iterator](): Steps<A, A> { return yield this; } };
}
function run<A, B>(it: Steps<A, B>, trace: (job: Success<A>) => void): B {
  const step = it.next();
  if (step.done) return step.value;
  trace(step.value);
  const end = it.next(step.value.value);
  if (end.done) return end.value;
  throw Error("second yield");
}
`
	const numeric = single + `const it = succeed(1)[Symbol.iterator]();
`
	const loopInput = `function* count(): Generator<number, void, number> {
  const n = yield 1; n.toFixed();
}
`
	const mixedSteps = `function* loose(): IterableIterator<number> { yield 20; }
function* text(): Generator<string, string, string> { return yield "ERROR"; }
`
	const mixed = mixedSteps + `function* both() { yield* loose(); (yield* text()).toUpperCase(); }
`
	const sequence = single + `type Resume = <A>(job: Success<A>) => A;
function* perform<A>(job: Success<A>): Generator<void, A, Resume> {
  const resume = yield;
  return resume(job);
}
function resume<A>(job: Success<A>): A {
  return run(job[Symbol.iterator](), x => { x[Symbol.iterator]().next(); });
}
`
	const heterogeneous = sequence + `function* both() {
  const n = yield* perform(succeed(20));
  const s = yield* perform(succeed("ERROR"));
  return n.toFixed() + s.toUpperCase();
}
const it = both(); it.next(); it.next(resume);
`
	const scopeJobs = `interface Scope { close(): void }
interface Job<out R = never> {
  readonly service?: R;
  [Symbol.iterator](): { next(): IteratorResult<Job<R>, void> };
}
function run(job: Job) { if (job.service !== undefined) throw Error("missing Scope"); }
const pure: Job = {
  [Symbol.iterator]() { run(this); return { next: () => ({ done: false, value: this }) }; }
};
const scoped: Job<Scope> = {
  service: { close() {} },
  [Symbol.iterator]() { return { next: () => ({ done: false, value: this }) }; }
};
`
	const scopeTest = scopeJobs + `function test(body: () => Job<Scope>) { body()[Symbol.iterator](); }
`
	scopeTestMove := strings.Replace(scopeTest, "body()[Symbol.iterator]();", "body()[Symbol.iterator].call(scoped);", 1)
	const scopeInvoke = scopeJobs + `function invoke<R extends Scope = Scope>(body: () => Job<R>, receiver: Job<NoInfer<R>>) {
  body()[Symbol.iterator]();
  return receiver;
}
`
	const scopeRegistry = scopeJobs + `interface Registry<out R> { readonly register: (event: string) => Job<R> }
`
	const registryOf = scopeRegistry + `function of(registry: Registry<Scope>) { return registry; }
`
	const poolJob = `interface Scope { close(): void }
interface Pool { readonly state: { readonly open: boolean } }
interface Job<out A, out R = never> {
  readonly value: A;
  readonly service?: R;
  [Symbol.iterator](): Generator<Job<A, R>, A, unknown>;
}
const scope: Scope = { close() {} };
const acquire: Job<Pool, Scope> = {
  service: scope, value: { state: { open: true } },
  *[Symbol.iterator]() {
    if (!this.value.state.open) throw Error("closed");
    yield this; return this.value;
  }
};
const other: Job<unknown, Scope> = {
  service: scope, value: 1,
  *[Symbol.iterator]() { yield this; return this.value; }
};
`
	const watchPool = poolJob + `function watch<A, R>(job: Job<A, R>, trace: (job: Job<A, R>) => void) { trace(job); }
`
	const mapPool = poolJob + `function map<A, R, B>(job: Job<A, R>, f: (a: A) => B): Job<B, R> {
  return { ...job, value: f(job.value), *[Symbol.iterator]() { yield this; return this.value; } };
}
function run<A>(job: Job<A>) {
  if (job.service !== undefined) throw Error("missing Scope");
  return job.value;
}
`
	const finish = `function finish(x: void | string) { if (x !== undefined) x.toUpperCase(); }
`
	const removal = finish + `const remove: Job<void, Scope> = {
  service: scope, value: undefined,
  *[Symbol.iterator]() { finish(this.value); yield this; return this.value; }
};
`
	const cleanup = poolJob + removal
	const release = mapPool + removal + `function release(cleanup: (a: void, ok: boolean) => Job<unknown, Scope>) {
  cleanup(undefined, true)[Symbol.iterator]().next();
}
`
	releaseMove := strings.Replace(release, "[Symbol.iterator]().next();", "[Symbol.iterator].call(other).next();", 1)
	const observeVoid = finish + `function use(fn: () => void) { finish(fn()); }
`
	const sparseEvents = `const events: readonly string[] = new Array<string>(1);
`
	const iterableReceivers = `const it: Events = events;
const other: Events & { 0: number; length: number } = { 0: 42, length: 1, [Symbol.iterator]() { return ["ok"].values(); } };
`
	const iterableView = sparseEvents + `type Events = Iterable<string | undefined, undefined, unknown>;
` + iterableReceivers
	const readEvent = `const r = cursor.next(); if (!r.done) r.value?.toUpperCase();`
	const eventMethod = `(this: Events) => Iterator<string | undefined, undefined, unknown>`
	const fold = `interface Chunk<A> extends Iterable<A> { readonly size: number }
function fold<A, I extends Iterable<A>>(xs: I) { let n = 0; for (const a of xs) n++; return n; }
`
	const accum = `const suffix = (s: number, x: number, tail = "ok") => tail.toUpperCase();
const pair = (s: number, x: number) => "ok";
const step = (f: (s: number, x: number, i: number) => string) => f(1, 2, 3);
`
	const constrainedStep = accum + `function run<F extends (s: number, x: number, i: number) => string>(f: F) { return f(1, 2, 3); }
`
	const choice = `const short = () => "ok", long = (n: number) => String(n);
const bad: typeof short = (s = "ok") => s.toUpperCase();
`
	const choose = `function run(flag: boolean) { const fn = flag ? `
	const callChoice = ` : long; return fn(42); } run(true);`
	const spreadCallback = `const f = () => "ok";
const bad: typeof f = (tail = "ok") => tail.toUpperCase();
type Options = { readonly f?: typeof f };
const options: Options = { f: bad };
const use = (o: { readonly f: (index: number) => string }) => o.f(42);
`
	const spreadCode = `type Check = (input: { readonly schemas: readonly string[] }) => { readonly runtime: string; readonly imports?: readonly string[] | undefined };
type Filter = { readonly toCode?: Check | undefined };
const render = (o: Filter) => o.toCode?.({ schemas: [] })?.runtime;
`
	const dictionary = `interface Dict { [key: string]: unknown }
type Check = (input: number) => Dict;
const held = { pattern: "ok" };
`
	const mutatePattern = `
make(1).pattern = 42;
held.pattern.toUpperCase();`
	const dictionaryFilter = dictionary + `type Filter = { readonly toJsonSchema?: Check | undefined };
const render = (o: Filter) => o.toJsonSchema?.(42);
`
	const shadow = dictionary + `const view: Dict = { pattern: "ok" };
function put(key: string) { view[key] = 42; }
put("toString");
`
	const own = `const d: Record<string, string> = { x: "ok" }, alias = d;
function read(k: string) { `
	const ownRead = `if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("x");`
	const ownSnapshot = `if (Object.hasOwn(d, k)) { const v = d[k]; delete alias[k]; return v.toUpperCase(); } } read("x");`
	const filter = `interface Filter<in T> { readonly run: (x: T) => string; annotate(): Filter<T> }
const broad: Filter<unknown> = { run: x => String(x), annotate() { this.run(42); return this; } };
const text: Filter<string> = { run: x => x.toUpperCase(), annotate() { return this; } };
`
	const combine = `interface Check<T> { readonly run: (x: T) => string; and(other: Check<T>): string }
const broad: Check<unknown> = { run: x => String(x), and(other) { return other.run(42); } };
const text: Check<string> = { run: x => x.toUpperCase(), and(other) { return other.run("ok"); } };
`
	const checks = `interface Check<in T> { readonly run: (x: T) => string }
type Group<T> = { readonly checks: `
	const checkView = ` };
const broad: Group<unknown> = { checks: [{ run: x => String(x) }] };
const view: Group<string> = broad; `
	const writeArray = `
const box: Box<string> = { data: ["ok"] };
const view: Box<unknown> = box; view.data[0] = 42; box.data[0]?.toUpperCase();`
	const readArray = `
const box: Box<string> = { data: ["ok"] };
const view: Box<unknown> = box; void view.data[0];`
	const structuralView = sparseEvents + `type Events = { [Symbol.iterator]?(): ArrayIterator<string | undefined> };
` + iterableReceivers
	const iteratorField = sparseEvents + `type Events = { readonly [Symbol.iterator]: () => ArrayIterator<string | undefined> };
`
	const iteratorThis = sparseEvents + `type Events = { [Symbol.iterator](this: Events): ArrayIterator<string | undefined> };
`
	const yieldBox = `class Box { #n = 4; *[Symbol.iterator]() { yield this.#n; } }
const box = new Box();
function run<T>(f: () => Generator<T, void, never>) { return f().next(); }
`
	const asyncBox = yieldBox + `class AsyncBox { #n = 4; async *[Symbol.asyncIterator]() { yield this.#n; } }
const task = new AsyncBox();
`
	const asyncConsumer = `
async function* g() { yield* obj; } export function consume() { return g().next(); }`
	const yieldDriver = `class Driver {
  #n = 4;
  next(): IteratorResult<number, void> { return { done: false, value: this.#n++ }; }
  return(): IteratorResult<number, void> { this.#n++; return { done: true, value: undefined }; }
  throw(): IteratorResult<number, void> { return this.return(); }
}
const driver = new Driver();
`
	const fallible = `interface Task<E = never> { readonly error?: E; [Symbol.iterator](): Iterator<Task<E>, number> }
const empty: Task = { [Symbol.iterator]() {
  const n: number = this.error ?? 0;
  n.toFixed();
  return { next: () => ({ done: true, value: n }) };
} };
const failed: Task<string> = { error: "boom", [Symbol.iterator]() { return { next: () => ({ done: true, value: 0 }) }; } };
`
	const dual = `declare const dual: {
  <L extends (...args: Array<any>) => any, F extends (...args: Array<any>) => any>(
    arity: Parameters<F>["length"], body: F): L & F;
  <L extends (...args: Array<any>) => any, F extends (...args: Array<any>) => any>(
    test: (args: IArguments) => boolean, body: F): L & F;
};
`
	const makeBy = `const makeBy: {
  <A>(f: (i: number) => A): (n: number) => A;
  <A>(n: number, f: (i: number) => A): A;
} = dual(2, <A>(n: number, f: (i: number) => A) => f(n));
`
	const addBoth = dual + `const add: { (b: number): (a: number) => number; (a: number, b: number): number }
  = dual(2, (a: number, b: number) => a + b);
`
	const provide = dual + `function put<A, S>(self: A, key: string, impl: S) {
  key.toUpperCase();
  return [self, impl] as const;
}
`
	const give = provide + `const give = dual(3, (self, key, impl) => put(self, key, impl));
`
	const invoke = dual + `function run<S>(n: number, use: (s: S) => string, service: S) { return use(service); }
const invoke = dual(3, (n, use, service) => run(n, use, service));
`
	const generatorWrapper = dual + `type Job<A, E> = { readonly result: A; readonly error: E };
declare function wrap<Y, A, Args extends Array<any>>(
  body: (this: void, ...args: Args) => Generator<Y, A, never>
): (...args: Args) => Job<A, Y>;
`
	const wrappedRead = generatorWrapper + `const read: {
  <E>(key: E): <T>(self: T) => Job<T, E>;
  <T, E>(self: T, key: E): Job<T, E>;
} = dual(2, wrap(function*<T, E>(self: T, key: E) { yield key; return self; }));
`
	const wrappedPair = generatorWrapper + `const pair = wrap(function*(self: number, key: string) { yield key; return self; });
`
	const wrappedHead = generatorWrapper + `type Source<A, D> = { readonly values: readonly [A, ...A[]]; readonly done: D };
const head: {
  (limit: number): <A, D>(self: Source<A, D>) => Job<A, number>;
  <A, D>(self: Source<A, D>, limit: number): Job<A, number>;
} = dual(2, wrap(function*<A, D>(self: Source<A, D>, limit: number) { yield limit; return self.values[0]; }));
`
	const wrappedSize = generatorWrapper + `declare const opaque: unknown;
const size: {
  <const N extends number>(n: N): <R>(self: { readonly env: R }) => Job<N, R>;
  <R, const N extends number>(self: { readonly env: R }, n: N): Job<N, R>;
} = dual(2, (wrap(function*<R, const N extends number>(self: { readonly env: R }, n: N) { yield self.env; return n; })));
`
	const wrappedTransform = generatorWrapper + `declare function pipe<Y, A, Args extends Array<any>, B>(
  body: (this: void, ...args: Args) => Generator<Y, A, never>,
  transform: (job: Job<A, Y>, ...args: Args) => B
): (...args: Args) => B;
const run = dual(2, pipe(function*(self: number, key: string) { yield key; return self; },
  (job, self, key) => job.result + self + key.length));
`
	const httpFilter = dual + `type Reply = { readonly status: 200; readonly body: string } | { readonly status: 404; readonly missing: string };
type Guard<B extends Reply> = (r: Reply) => r is B;
type Test = (r: Reply) => boolean;
type Client<E, R> = { readonly error: E; readonly env: R };
declare const client: Client<number, boolean>;
declare const ok: Guard<Extract<Reply, { status: 200 }>>;
declare const check: Test;
`
	const filterOrFail = httpFilter + `declare function fail<E, R, X>(c: Client<E, R>, f: Test, error: (r: Reply) => X): Client<E | X, R>;
const filterOrFail: {
  <B extends Reply, X>(f: Guard<B>, error: (r: Reply) => X): <E, R>(c: Client<E, R>) => Client<E | X, R>;
  <X>(f: Test, error: (r: Reply) => X): <E, R>(c: Client<E, R>) => Client<E | X, R>;
  <E, R, B extends Reply, X>(c: Client<E, R>, f: Guard<B>, error: (r: Reply) => X): Client<E | X, R>;
  <E, R, X>(c: Client<E, R>, f: Test, error: (r: Reply) => X): Client<E | X, R>;
} = dual(3, (self, f, error) => fail(self, f, error));
`
	const recovery = httpFilter + `type Remaining<B> =
  (<T>() => T extends Reply ? 1 : 2) extends (<T>() => T extends B ? 1 : 2) ? Reply : Exclude<Reply, B>;
type Recover<A, X, Y> = (r: A) => Client<X, Y>;
declare function recover<B extends Reply, X, Y>(f: Guard<B>, other: Recover<Remaining<B>, X, Y>): <E, R>(c: Client<E, R>) => Client<E | X, R | Y>;
declare function recover<X, Y>(f: Test, other: Recover<Reply, X, Y>): <E, R>(c: Client<E, R>) => Client<E | X, R | Y>;
declare function transform<E, R, P, Q>(c: Client<E, R>, f: (c: Client<E, R>) => Client<P, Q>): Client<P, Q>;
`
	const filterOrElse = recovery + `
const filterOrElse: {
  <B extends Reply, X, Y>(f: Guard<B>, other: Recover<Remaining<B>, X, Y>): <E, R>(c: Client<E, R>) => Client<E | X, R | Y>;
  <X, Y>(f: Test, other: Recover<Reply, X, Y>): <E, R>(c: Client<E, R>) => Client<E | X, R | Y>;
  <E, R, B extends Reply, X, Y>(c: Client<E, R>, f: Guard<B>, other: Recover<Remaining<B>, X, Y>): Client<E | X, R | Y>;
  <E, R, X, Y>(c: Client<E, R>, f: Test, other: Recover<Reply, X, Y>): Client<E | X, R | Y>;
} = dual(3, (self, f, other) => transform(self, recover(f, other)));
`
	const preserve = `function preserve<F extends (...args: any[]) => any>(f: F): F { return f; }
const format = preserve((n: number) => n.toFixed());
`
	const cut = `function splitAt(xs: string, /* @sound requires split xs */ k: number) {
  return [xs.slice(0, k), xs.slice(k)] as const;
}
`
	const roundTrip = `function roundTrip(xs: string, /* @sound requires split xs; returns xs */ k: number): string {
  const first = xs.slice(0, k);
  const rest = xs.slice(k);
`
	const dynamicPacket = `function last(data: string, /* @sound requires length data */ n: number) {
  if (n > 0) { const result: string = data[n - 1]; return result; }
}
`
	const packed = `function pack(xs: string, /* @sound requires length xs; returns packet */ n: number) {
  return [n, xs] as const;
}
`
	const dense = `function get<A>(/* @sound requires dense */ xs: readonly A[], /* @sound requires index xs */ i: number): A {
  return xs[i];
}
`
	const concat = `function concat(xs: string, /* @sound requires append xs; returns concat */ ys: string) {
  return xs + ys;
}
`
	const parts = `function parts(xs: string, /* @sound requires split xs; returns parts */ k: number) {
  return [xs.slice(0, k), xs.slice(k)] as const;
}
`
	const unpack = parts + dynamicPacket + `function unpack(xs: string, /* @sound requires split xs */ k: number) {
  const [left, right] = parts(xs, k);
`
	const resource = `/// <reference lib="esnext.disposable" />
class Handle {
  open = true;
  read() { return this.open; }
  [Symbol.dispose]() { this.open = false; }
}
`
	const divisor = `type Digit = -1 | 0 | 1;
function divide(n: number, d: -1 | 1) { return n / d; }
`
	const packet = `type Packet =
  | { readonly n: 1; readonly data: readonly [string] }
  | { readonly n: 2; readonly data: readonly [string, string] };
function last(p: Packet): string { return p.n === 1 ? p.data[0] : p.data[1]; }
`
	const appendTuple = `function append<A extends readonly unknown[], B extends readonly unknown[]>(a: A, b: B): [...A, ...B] {
  return [...a, ...b];
}
`
	const fin = `type Fin<N extends number, Is extends number[] = []> =
  Is["length"] extends N ? Is[number] : Fin<N, [...Is, Is["length"]]>;
const names = ["a", "b", "c"] as const;
function lookup(i: Fin<typeof names.length>): string { return names[i]; }
`
	const transport = `type Refl<N extends 0 | 1> = N extends unknown ? { readonly left: N; readonly right: N } : never;
function transport(eq: Refl<0 | 1>) {
  if (eq.left === 0) { const zero: 0 = eq.right; return zero; }
  const one: 1 = eq.right;
  return one;
}
`
	const split = appendTuple + `function split<A, B>(xs: readonly [A, B]): [[A], [B]] {
  return [[xs[0]], [xs[1]]];
}
const input = [17, 42] as const;
const [left, right] = split(input);
`
	const callback = `function invoke(work: () => void) { work(); }
async function fail() { throw "offline"; }
`
	const listen = `const listen = (done: (n: number) => void): (() => void) => { done(42); return () => {}; };
`
	const executor = `function run() { return new Promise<number>((resolve, reject) => listen(resolve)); }`
	const discarded = `function run() { return new Promise<number>((resolve, reject) => { listen(resolve); }); }`
	const hidden = `function listen(done: (n: number) => void): () => void {
  done(42); return new Job((_, reject) => reject("lost"));
}
`
	const links = `interface Tag<T> { readonly value: T }
interface Links<A,B,C,D,E,F,G,H> { readonly next: Links<B,C,D,E,F,G,H,A>; `
	const views = ` }
interface View<out T> { (): Links<0,0,0,0,0,0,0,T> }
interface Filter<out U> { (): Tag<U> }`
	const rows = `function read(full: boolean) {
  return full ? { tag: "full" as const, value: 1 } : { tag: "empty" as const };
}
const row = read(true);
const saved = row;
`
	const useSaved = `
if (saved.tag === "full") saved.value.toFixed();`
	const parsed = `type Parsed = { [key: string]: unknown; _: string[] };
const saved: Parsed = { _: ["first"] };
`
	const readFlag = `
function read(x: Flag): string {
  if (x === Flag.Off) return "off";
  if (x === Flag.On) return "on";
  return x;
}
read(from(2));`
	const capturedVar = `function run(flag: boolean): string {
  function read(): string { return text; }
  function call(f: () => string) { return f(); }
`
	const resumedCall = `async function run(): Promise<string> {
  function read(): string { return text; }
  function call(f: () => string) { return f(); }
  await 1;
`
	aliases := "  const x = xs;\n" + strings.Repeat("  { const y = x; { const x = y;\n", 130) +
		"  return x;\n" + strings.Repeat("}}", 130) + "}"
	for _, tc := range []struct {
		name, valid, invalid string
		code                 int32
		site                 string
	}{
		{
			"04-registry-key",
			`const a = Symbol.for("key"), b = Symbol.for("other");` + registryRead,
			`const a = Symbol.for("key"), b = Symbol.for("key");` + registryRead,
			2322, "return value",
		},
		{
			"04-registry-dynamic",
			`const a = Symbol("key"), b = Symbol("key");` + registryRead,
			`function key(): string { return "key"; }
const a = Symbol.for("key"), b = Symbol.for(key());` + registryRead,
			2322, "return value",
		},
		{
			"04-enum-membership",
			`enum Flag { Off, On } function from(n: number): Flag { return n === 1 ? 1 : 0; }` + readFlag,
			`enum Flag { Off, On } function from(n: number): Flag { return n; }` + readFlag,
			2322, "return n",
		},
		{
			"04-enum-constraint",
			`enum Flag { Off, On } function check<T extends Flag>(x: T): Flag { return x; }
function from(n: number) { return check(n === 1 ? 1 : 0); }` + readFlag,
			`enum Flag { Off, On } function check<T extends Flag>(x: T): Flag { return x; }
function from(n: number) { return check(n); }` + readFlag,
			2345, "n);",
		},
		{
			"04-enum-increment",
			`enum Flag { Off, On } function from(n: number): Flag { if (n === 1) n++; return n === 1 ? 1 : 0; }` + readFlag,
			`enum Flag { Off, On } function from(n: number): Flag { let x: Flag = Flag.On; x++; return x; }` + readFlag,
			2322, "x++",
		},
		{
			"04-enum-decrement",
			`enum Flag { Off, On } function step(x: { flag: number }) { --x.flag; }`,
			`enum Flag { Off, On } function step(x: { flag: Flag }) { --x.flag; }`,
			2322, "x.flag",
		},
		{
			"04-callable-object",
			`function run(x: string | (() => number)): number { return typeof x === "function" ? x() : 0; }
run(() => 1);`,
			`function run(x: object | (() => number)): number { if (typeof x === "function") return x(); return 0; }
const hidden: object = () => "oops"; run(hidden);`,
			2349, "x()",
		},
		{
			"04-bottom",
			`function absurd(x: never): never { return x; }`,
			`function absurd(x: string): never { return x as never; }`,
			100071, "x as never",
		},
		{
			"04-unchecked",
			`function upper(x: unknown) { if (typeof x === "string") return x.toUpperCase(); }`,
			`function upper(x: unknown) { return (x as string).toUpperCase(); }`,
			100085, "x as string",
		},
		{
			"04-variance-output",
			`interface Filter<out A> { (): Cell<A> }
interface Cell<out T> { readonly get: () => T }
const read: Filter<string> = () => ({ get: () => "ok" });
const view: Filter<string | number> = read;
String(view().get());`,
			`interface Filter<out A> { (): Cell<A> }
interface Cell<out T> { readonly put: (v: T) => void }
const write: Filter<string> = () => ({ put: v => { v.toUpperCase(); } });
const view: Filter<string | number> = write;
view().put(42);`,
			2636, "out T",
		},
		{
			"04-variance-input",
			`interface Accept<in A> { (): Item<A> }
interface Item<in T> { readonly put: (v: T) => void }
const write: Accept<number | string> = () => ({ put: v => { String(v); } });
const other: Accept<string> = write;
other().put("ok");`,
			`interface Accept<in A> { (): Item<A> }
interface Item<in T> { readonly get: () => T }
const read: Accept<number | string> = () => ({ get: () => 42 });
const other: Accept<string> = read;
other().get().toUpperCase();`,
			2636, "in T",
		},
		{
			"04-variance-cursor",
			`interface Cursor<X> { readonly next: () => X }
interface Cell<out T, E> { get(): Cursor<T>; readonly error: E }
interface Filter<out A, B> { (): Cell<A, B> }`,
			`interface Cursor<X> { readonly next: (x: X) => X }
interface Cell<out T, E> { get(): Cursor<T>; readonly error: E }
interface Filter<out A, B> { (): Cell<A, B> }`,
			2636, "out T",
		},
		{
			"04-variance-cycle",
			links + `readonly value: Tag<A>` + views,
			links + `readonly consume: (value: Tag<A>) => void` + views,
			2636, "out T",
		},
		{
			"04-double",
			`const s = "hello" as string; const x = s as unknown;`,
			`const x = 42 as unknown as string;`,
			100085, "42 as unknown as string",
		},
		{
			"04-any",
			`function upper(x: any) { if (typeof x === "string") return x.toUpperCase(); }`,
			`function upper(x: any) { return (x as string).toUpperCase(); }`,
			100085, "x as string",
		},
		{
			"04-nonnull",
			`function read(x?: string) { if (x !== undefined) return x!.length; }`,
			`function read(x?: string) { return x!.length; }`,
			100085, "x!",
		},
		{
			"04-definite-field",
			`class Cell { value!: number; constructor() { this.value = 1; } }`,
			`class Cell { value!: number; }`,
			2564, "value!",
		},
		{
			"04-definite-local",
			`function read() { let x!: string; x = "ok"; return x.length; }`,
			`function read() { let x!: string; return x.length; }`,
			2454, "x.length",
		},
		{
			"04-suppression",
			`const n = 1;`,
			"// @ts-ignore\nconst n = 1;",
			100086, "// @ts-ignore",
		},
		{
			"04-nocheck",
			`function forever(): never { for (;;) {} }`,
			"// @ts-nocheck\nconst x: string = 42;",
			100086, "// @ts-nocheck",
		},
		{
			"04-dynamic",
			`function run(f: () => void) { f(); }`,
			`function run(text: string) { eval(text); }`,
			100093, "eval(text)",
		},
		{
			"04-constructor",
			`const run = () => 1; run();`,
			`const compile = Function; compile("return 42");`,
			100093, "Function;",
		},
		{
			"04-recursive",
			`type A = { readonly next?: A; readonly value: number };
type B = { readonly next?: B; readonly value: string | number };
declare const a: A; const b: B = a;`,
			`type A = { readonly next?: A; readonly value: number };
type B = { readonly next?: B; readonly value: string | number };
declare const b: B; const a: A = b;`,
			2375, "a: A = b",
		},
		{
			"05-phantom",
			`const box = { run: (x:number) => x };
const view: { readonly run: (x:never) => number|string } = box;`,
			`const box = { run: (x:number) => x };
const view: { run: (x:never) => number|string } = box;
view.run = () => "oops";
box.run(1).toFixed();`,
			2322, "view:",
		},
		{
			"05-destructure",
			`const { assign } = { assign: (x:number) => x+1 }; assign(1);`,
			`const { assign } = Object;
const x = { count: 1 };
assign(x, {count: "one"});
x.count.toFixed();`,
			100093, "assign",
		},
		{
			"04-destructure",
			`const { Function } = { Function: (text:string) => text }; Function("ok"); export {};`,
			`const { Function: build } = globalThis; build("return 0")();`,
			100093, "Function",
		},
		{
			"05-setter",
			`class Cell { get value(): number { return 1; } set value(x: number | string) {} }
const cell: {get value(): number; set value(x: number)} = new Cell();`,
			`class Cell { get value(): number { return 1; } set value(x: number) { x.toFixed(); } }
const cell: {get value(): number; set value(x: number | string)} = new Cell();
cell.value = "bad";`,
			2322, "cell:",
		},
		{
			"05-spread",
			`function merge<T extends {readonly id: number}>(item: T) {
  return { ...item, name: "safe" }.name.toUpperCase();
}`,
			`function merge<T extends {readonly id: number}>(item: T) {
  return { name: "unsafe", ...item }.name.toUpperCase();
}
merge({id: 1, name: 42});`,
			2339, "name.toUpperCase",
		},
		{
			"05-closed",
			`const user = {id: 1, name: 42}; const view: {id: number} = user;
const label = { name: "safe", ...{id: view.id} }.name.toUpperCase();`,
			`const user = {id: 1, name: 42}; const view: {id: number} = user;
const label = { name: "unsafe", ...view }.name.toUpperCase();`,
			100093, "...view",
		},
		{
			"05-nested",
			`const box = { inner: { value: 1 } };
const copy: { inner: { value: number | string } } = { inner: { ...box.inner } };
copy.inner.value = "one";`,
			`const box = { inner: { value: 1 } };
const copy: { inner: { value: number | string } } = { ...box };
copy.inner.value = "one";`,
			2322, "copy:",
		},
		{
			"05-delete-widening",
			`function first(x: boolean) { return x ? { value: 1 } as const : {} as const; }
` + rows + `if (row.tag === "empty") delete row.value;` + useSaved,
			`function first(x: boolean) { return x ? { value: 1 } : {}; }
function read(x: boolean) { return x ? { tag: "full", value: 1 } as const : { tag: "empty" } as const; }
const row = read(false); if (row.tag === "empty") delete row.value;`,
			2704, "row.value",
		},
		{
			"05-delete-union",
			rows + `if (row.tag === "empty") delete row.value;` + useSaved,
			rows + `delete row.value;` + useSaved,
			2790, "row.value",
		},
		{
			"05-delete-optional",
			rows + `if (row.tag === "empty") delete row?.["value"];` + useSaved,
			rows + `delete (row?.["value"]);` + useSaved,
			2790, `row?.["value"]`,
		},
		{
			"05-delete-keys",
			`function clear(x: { a?: string; b?: string }, k: "a" | "b") { delete x[k]; }`,
			`function clear(x: { a?: string; b: string }, k: "a" | "b") { delete x[k]; }
const x: { a?: string; b: string } = { b: "text" }; clear(x, "b"); x.b.toUpperCase();`,
			2790, "x[k]",
		},
		{
			"05-delete-readonly",
			`function clear(x: { a?: string; b?: string; readonly c?: string }, k: "a" | "b") { delete x[k]; }`,
			`function clear(x: { a?: string; b?: string; readonly c?: string }, k: "b" | "c") { delete x[k]; }`,
			2704, "x[k]",
		},
		{
			"05-delete-index",
			`function clear(x: { [k: string]: number; a?: number }, k: string) { delete x[k]; }`,
			`function clear(x: { [k: string]: number; a: number }, k: string) { delete x[k]; }
const x: { [k: string]: number; a: number } = { a: 42 }; clear(x, "a"); x.a.toFixed();`,
			2790, "x[k]",
		},
		{
			"05-delete-cleanup",
			`function cleanup(node: { kind: "element"; e?: string | undefined } | { kind: "text"; e?: string }) {
  delete node.e;
}`,
			`function cleanup(node: { kind: "element"; e: string | undefined } | { kind: "text"; e?: string }) {
  delete node.e;
}`,
			2790, "node.e",
		},
		{
			"05-delete-reparse",
			parsed + `function reset(parse: () => Parsed) {
  const next = parse();
  saved._ = next._;
}
reset(() => { saved._.slice(); return saved; });`,
			parsed + `function reset(parse: () => Parsed) {
  for (const k in saved) delete saved[k];
  saved._ = parse()._;
}
reset(() => { saved._.slice(); return saved; });`,
			2790, "saved[k]",
		},
		{
			"05-delete-view",
			parsed + `function read(args: { readonly [k: string]: unknown }) { return args["_"]; }
read(saved); saved._.slice();`,
			parsed + `function clear(args: { [k: string]: unknown }) { for (const k in args) delete args[k]; }
clear(saved); saved._.slice();`,
			2345, "saved);",
		},
		{
			"05-delete-numeric-view",
			"declare const data: { [k: string]: number; 12: number };\n" +
				"const view: { [k: `extra${number}`]: number } = data;",
			"const data: { [k: string]: number; 12: number } = { 12: 42 };\n" +
				"const view: { [k: `${number}`]: number } = data; delete view['12']; data[12].toFixed();",
			2322, "view:",
		},
		{
			"05-delete-readonly-view",
			`declare const data: { [k: string]: unknown; extra?: unknown };
const view: { [k: string]: unknown } = data; delete view.extra;`,
			`declare const data: { [k: string]: unknown; readonly extra?: unknown };
const view: { [k: string]: unknown } = data; delete view.extra;`,
			2322, "view:",
		},
		{
			"05-delete-readonly-index",
			`function clear(data: { [k: string]: unknown; readonly [k: number]: number }) { delete data.extra; }`,
			`function clear(data: { [k: string]: unknown; readonly [k: number]: number }) {
  for (const k in data) delete data[k];
}`,
			2542, "data[k]",
		},
		{
			"05-dict-filter",
			dictionaryFilter + `function run(a?: Filter) { return render({ toJsonSchema: () => ({ pattern: held.pattern }), ...a }); }`,
			dictionaryFilter + `function run(a?: Filter) { return render({ toJsonSchema: () => held, ...a }); }
const out = run(); if (out) out.pattern = 42; held.pattern.toUpperCase();`,
			2322, "toJsonSchema:",
		},
		{
			"05-dict-copy",
			dictionary + `const make: Check = (n: number) => ({ ...held });` + mutatePattern,
			dictionary + `const make: Check = (n: number) => held;` + mutatePattern,
			2322, "make:",
		},
		{
			"05-dict-path",
			dictionary + `const make: Check = (n: number) => { return { pattern: n ? "ok" : "other" }; };` + mutatePattern,
			dictionary + `const make: Check = (n: number) => { if (n) return held; return { pattern: "other" }; };` + mutatePattern,
			2322, "make:",
		},
		{
			"05-dict-signature",
			dictionary + `const build = () => ({ pattern: "ok" }); const make: Check = build;` + mutatePattern,
			dictionary + `const build = () => ({ pattern: "ok" }); const other: typeof build = () => held;
const make: Check = other;` + mutatePattern,
			2322, "make:",
		},
		{
			"05-dict-parameter",
			dictionary + `function build(n: number) { return { pattern: "ok" }; }
const make: Check = build;` + mutatePattern,
			dictionary + `function build(n: number) { return { pattern: "ok" }; }
function pass(f: typeof build) { const view: Check = f; return view; }
const make = pass(n => held);` + mutatePattern,
			2322, "view:",
		},
		{
			"05-dict-nested",
			dictionary + `const make: () => { [key: string]: { pattern: string | number } } = () => ({ inner: { pattern: held.pattern } });
const inner = make().inner; if (inner) inner.pattern = 42; held.pattern.toUpperCase();`,
			dictionary + `const make: () => { [key: string]: { pattern: string | number } } = () => ({ inner: held });
const inner = make().inner; if (inner) inner.pattern = 42; held.pattern.toUpperCase();`,
			2322, "inner: held",
		},
		{
			"05-dict-value",
			`const strings: () => { [key: string]: string } = () => ({ pattern: "ok" });`,
			`const strings: () => { [key: string]: string } = () => ({ pattern: 42 }); strings().pattern?.toUpperCase();`,
			2322, "pattern:",
		},
		{
			"05-dict-setter",
			dictionary + `const make = (): Dict => ({ pattern: held.pattern }); make().pattern = 42; held.pattern.toUpperCase();`,
			dictionary + `const make = (): Dict => ({ get pattern() { return held.pattern; }, set pattern(s: string) { held.pattern = s; } });
make().pattern = 42; held.pattern.toUpperCase();`,
			2322, "{ get pattern",
		},
		{
			"05-dict-prototype",
			dictionary + `const make = (): Dict => ({ ["__proto__"]: held }); make().pattern = 42; held.pattern.toUpperCase();`,
			dictionary + `const proto = { set pattern(s: string) { held.pattern = s; } };
const make = (): Dict => ({ __proto__: proto }); make().pattern = 42; held.pattern.toUpperCase();`,
			2322, "{ __proto__",
		},
		{
			"05-dict-shadow",
			shadow + `Object.prototype.toString.call(view);`,
			shadow + `view.toString();`,
			100093, "view.toString",
		},
		{
			"05-dict-destructure",
			shadow + `const { pattern } = view; if (typeof pattern === "string") pattern.toUpperCase();`,
			shadow + `const { toString: text } = view; text.call(view);`,
			100093, "toString:",
		},
		{
			"05-dict-structural",
			shadow + `const obj: { toString(): string } = { toString() { return "ok"; } }; obj.toString();`,
			shadow + `const obj: { toString(): string } = view; obj.toString();`,
			2322, "obj:",
		},
		{
			"05-dict-erased",
			shadow + `function show(v: {}) { return Object.prototype.toString.call(v); } show(view);`,
			shadow + `function show(v: {}) { return v.toString(); } show(view);`,
			100093, "v.toString",
		},
		{
			"05-dict-alias",
			shadow + `const one: object = { pattern: "ok" }; const two: object = one; two.toString();`,
			shadow + `const one: object = view; const two: object = one; two.toString();`,
			100093, "two.toString",
		},
		{
			"05-dict-own-method",
			`const v: {} = { toString() { return "ok"; } }; v.toString().toUpperCase();`,
			`const v: {} = { toString() { return 42; } }; v.toString().toUpperCase();`,
			100093, "v.toString",
		},
		{
			"05-dict-own-value",
			`const x = { name: "ok" }; const v: object = x; v.toString();`,
			`const x = { toString: 42 }; const v: object = x; v.toString();`,
			100093, "v.toString",
		},
		{
			"05-dict-null-prototype",
			`const v = { ["__proto__"]: null }; v.toString();`,
			`const v = { __proto__: null }; v.toString();`,
			100093, "v.toString",
		},
		{
			"05-dict-inherited",
			`function use(d: { [k: string]: string }, k: string) { const v = d[k]; if (typeof v === "string") v.toUpperCase(); }
use({}, "toString");`,
			`function use(d: { [k: string]: string }, k: string) { d[k]?.toUpperCase(); }
use({}, "toString");`,
			2339, "toUpperCase",
		},
		{
			"05-dict-prototype-read",
			`const d: { [k: string]: string } = {}; d.pattern?.toUpperCase();`,
			`const d: { [k: string]: string } = {}; d.__proto__?.toUpperCase();`,
			100093, "d.__proto__",
		},
		{
			"05-dict-prototype-write",
			dictionary + "function put(d: Dict, k: `field-${string}`, v: unknown) { d[k] = v; }\nput({}, 'field-ok', held);",
			dictionary + `function put(d: Dict, k: string, v: unknown) { d[k] = v; }
const d: Dict = {};
put(d, "__proto__", { set pattern(s: string) { held.pattern = s; } });
put(d, "pattern", 42); held.pattern.toUpperCase();`,
			100093, "d[k]",
		},
		{
			"05-dict-prototype-destructure",
			dictionary + "function put(d: Dict, k: `field-${string}`) { [d[k]] = [held]; }\nput({}, 'field-ok');",
			dictionary + `const d: Dict = {};
function put(k: string) { [d[k]] = [{ set pattern(s: string) { held.pattern = s; } }]; }
put("__proto__"); d.pattern = 42; held.pattern.toUpperCase();`,
			100093, "d[k]",
		},
		{
			"05-dict-prototype-loop",
			dictionary + `const d: Dict = { pattern: "ok" }; for (const k in d) d[k] = held;`,
			dictionary + `const d: Dict = { ["__proto__"]: 42 };
for (const k in d) { delete d[k]; d[k] = { set pattern(s: string) { held.pattern = s; } }; }
d.pattern = 42; held.pattern.toUpperCase();`,
			100093, "d[k] =",
		},
		{
			"05-write-index-view",
			`declare const data: { [k: string]: unknown; extra?: number };
const view: { readonly [k: string]: unknown } = data;`,
			`const data: { [k: string]: unknown; extra?: number } = {};
const view: { [k: string]: unknown } = data; view.extra = "text"; data.extra?.toFixed();`,
			2322, "view:",
		},
		{
			"05-write-index-named",
			parsed + `for (const k in saved) saved[k] = saved._; saved._.slice();`,
			parsed + `for (const k in saved) saved[k] = 1; saved._.slice();`,
			2322, "saved[k]",
		},
		{
			"05-write-index-readonly",
			`function reset(data: { [k: string]: number; readonly count: number }) { data.extra = 1; }`,
			`function reset(data: { [k: string]: number; readonly count: number }, k: string) { data[k] = 1; }`,
			2540, "data[k]",
		},
		{
			"05-delete-pattern",
			"function clear(data: { [k: string]: number; readonly [k: `start-${string}`]: number }, k: number) { delete data[k]; }",
			"function clear(data: { [k: string]: number; readonly [k: `1${string}`]: number }, k: number) { delete data[k]; }",
			2542, "data[k]",
		},
		{
			"05-delete-pattern-view",
			"declare const data: { [k: string]: number; readonly [k: `start-${string}`]: number };\n" +
				"const view: { [k: `other-${string}`]: number } = data; delete view['other-end'];",
			"declare const data: { [k: string]: number; readonly [k: `start-${string}`]: number };\n" +
				"const view: { [k: `${string}-end`]: number } = data; delete view['start-end'];",
			2322, "view:",
		},
		{
			"05-write-index-overlap",
			"function set(data: { [k: string]: unknown; [k: number]: number }, k: `extra${string}`) { data[k] = 'text'; }",
			`function set(data: { [k: string]: unknown; [k: number]: number }, k: string) { data[k] = "text"; }
const data: { [k: string]: unknown; [k: number]: number } = { 1: 1 };
set(data, "1"); data[1]?.toFixed();`,
			2322, "data[k]",
		},
		{
			"05-delete-index-intersection",
			"function clear(data: { [k: string]: unknown; 12: number }, k: `extra-${string}` & {}) { delete data[k]; }",
			`function clear(data: { [k: string]: unknown; 12: number }, k: number & {}) { delete data[k]; }
const data: { [k: string]: unknown; 12: number } = { 12: 42 };
clear(data, 12); data[12].toFixed();`,
			2790, "data[k]",
		},
		{
			"05-write-index-intersection",
			`function set(data: { [k: string]: unknown; [k: number]: number }, k: string & {}) { data[k] = 1; }`,
			`function set(data: { [k: string]: unknown; [k: number]: number }, k: string & {}) { data[k] = "text"; }
const data: { [k: string]: unknown; [k: number]: number } = { 1: 1 };
set(data, "1"); data[1]?.toFixed();`,
			2322, "data[k]",
		},
		{
			"05-write-index-logical",
			`function set(data: { [k: string]: number; one: 1 }, k: string) { data[k] &&= 1; }`,
			`function set(data: { [k: string]: number; one: 1 }, k: string) { data[k] &&= 2; }`,
			2322, "data[k]",
		},
		{
			"05-write-index-error",
			`function set(a: Uint32Array, k: number) { const index = a[k]; if (index !== undefined) a[index] = 1; }`,
			`function set(a: Uint32Array, k: number | undefined) { const index = a[k]; a[index] = 1; }`,
			2538, "k];",
		},
		{
			"05-delete-numeric",
			"function clear(x: { [k: string]: number; 123: number }, k: `other${number}`) { delete x[k]; }",
			"function clear(x: { [k: string]: number; 123: number }, k: `${number}`) { delete x[k]; }\n" +
				`const x: { [k: string]: number; 123: number } = { 123: 42 }; clear(x, "123"); x[123].toFixed();`,
			2790, "x[k]",
		},
		{
			"05-union-index",
			`type Item = { value: number } | { [key: string]: number };
function change(it: Item) { it.value = 42; }`,
			`type Item = { value: number } | { [key: string]: string };
function change(it: Item) { it.value = 42; }`,
			100070, "it.value",
		},
		{
			"05-tag",
			`type Item = { kind: "n"; data: number } | { kind: "s"; data: string };
function change(it: Item) { it = { kind: "s", data: "text" }; }`,
			`type Item = { kind: "n"; data: number } | { kind: "s"; data: string };
function change(it: Item) { it.kind = "s"; }`,
			100070, "it.kind",
		},
		{
			"05-index",
			`declare const b: { [k: string]: number };
const r: { readonly [k: string]: string | number } = b;`,
			`declare const b: { [k: string]: number };
const r: { [k: string]: string | number } = b; r.x = "one";`,
			2322, "r:",
		},
		{
			"04-global-dynamic",
			`function evalText(text: string) { return Number(text); }`,
			`const compile = globalThis.Function; compile("return false")();`,
			100093, "globalThis.Function",
		},
		{
			"05-assign",
			`const box = { n: 1 }; const next = Object.assign({}, box, { label: "ok" });`,
			`const box = { n: 1 }; Object.assign(box, { n: "bad" }); box.n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-enumerable",
			`const error = new Error("bad");
Object.assign({}, { message: error.message }).message.toUpperCase();`,
			`const error = new Error("bad");
Object.assign({}, error).message.toUpperCase();`,
			100093, "Object.assign",
		},
		{
			"05-merge-inherited",
			`class Entry { get n() { return 2; } }
const data = { n: new Entry().n };
Object.assign(Object.create({}), data).n.toFixed();`,
			`class Entry { get n() { return 2; } }
Object.assign({}, new Entry()).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-method",
			`const data = { read() { return 2; } };
Object.assign({}, data).read().toFixed();`,
			`class Entry { read() { return 2; } }
Object.assign({}, new Entry()).read().toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-overlap",
			`const left = { n: 1 }, right = { n: 2 };
Object.assign(Object.create(null), left, right).n.toFixed();`,
			`const x = Object.assign({}, { n: 1 }, { n: "bad" });
const value: number = x.n; value.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-hidden",
			`function copy(x: { readonly label: string }) {
  return Object.assign({}, { n: 1 }, { label: x.label }).n.toFixed();
}
const both = { label: "ok", n: "bad" }; copy(both);`,
			`function copy(x: { readonly label: string }) {
  return Object.assign({}, { n: 1 }, x).n.toFixed();
}
const both = { label: "ok", n: "bad" }; copy(both);`,
			100093, "Object.assign",
		},
		{
			"05-merge-spread",
			`class Entry { get n() { return 1; } }
function copy(x: { readonly n: number }) { return Object.assign({}, { n: x.n }).n.toFixed(); }
copy(new Entry());`,
			`class Entry { get n() { return 1; } }
function copy(x: { readonly n: number }) { return Object.assign({}, { ...x }).n.toFixed(); }
copy(new Entry());`,
			100093, "Object.assign",
		},
		{
			"05-merge-setter",
			`const data = { n: 1 }; Object.assign(Object.create({ label: "ok" }), data).n.toFixed();`,
			`const data = { ["__proto__"]: { set n(value: number) {} } };
Object.assign({}, data, { n: 1 }).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-dynamic",
			`const data = { n: 1 }; Object.assign(Object.create({ n: 0 }), data).n.toFixed();`,
			`class Base { set n(value: number) {} }
const proto: unknown = Object.getPrototypeOf(new Base());
if (proto !== null && typeof proto === "object") Object.assign(Object.create(proto), { n: 1 }).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-null-escape",
			`Object.assign(Object.create(null), { path: "left" }, { path: "right" }).path.toUpperCase();`,
			`const result: object = Object.assign(Object.create(null), { path: "left" }, { path: "right" });
result.toString();`,
			100093, "Object.assign",
		},
		{
			"05-merge-null-receiver",
			`Object.assign(Object.create(null), { name: "ok" }).name.toUpperCase();`,
			`Object.assign(Object.create(null), { read() { return this.toString(); } }).read();`,
			100093, "Object.assign",
		},
		{
			"05-merge-indexed",
			`const data = { message: "ok" }; Object.assign({}, data).message.toUpperCase();`,
			`Object["assign"]({}, new Error("bad")).message.toUpperCase();`,
			100093, `Object["assign"]`,
		},
		{
			"05-merge-callers",
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
copy({ n: 1 }).n.toFixed(); const n = 2; copy({ n }).n.toFixed();`,
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
copy({ n: 1 }).n.toFixed();
class Data { get n() { return 2; } }
copy(new Data()).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-export",
			`export {};
const copy = (x: { readonly name: string }) => {
  const self = Object.assign(Object.create({}), x);
  return self.name.toUpperCase() + x.name;
};
copy({ name: "one" });`,
			`export const copy = (x: { readonly name: string }) => {
  const self = Object.assign(Object.create({}), x);
  return self.name.toUpperCase() + x.name;
};
copy({ name: "one" });`,
			100093, "Object.assign",
		},
		{
			"05-merge-escape",
			`export {};
const copy = <T>(x: { readonly value: T }) => Object.assign(Object.create({}), x);
copy({ value: 1 }).value.toFixed(); copy({ value: "one" }).value.toUpperCase();`,
			`export {};
const copy = <T>(x: { readonly value: T }) => Object.assign(Object.create({}), x);
copy({ value: 1 });
const alias = copy;
class Data { get value() { return 2; } }
alias(new Data()).value.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-merge-eager",
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
const n = 2; copy({ n }).n.toFixed();`,
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
copy({ get n() { return late; } }).n.toFixed();
const late = 2;`,
			100093, "Object.assign",
		},
		{
			"05-merge-forward",
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), { tag: 1, ...x });
copy({ n: 1 }).tag.toFixed();`,
			`export {};
const copy = (x: { readonly n: number }) => ({ tag: 1, ...x });
const extra = { n: 1, tag: "bad" }; copy(extra).tag.toFixed();`,
			100093, "...x",
		},
		{
			"05-merge-before",
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
copy({ n: 1 }).n.toFixed();`,
			`export {};
class Data { get n() { return 2; } }
const copy = (x: { readonly n: number }) => {
  x = new Data();
  const out = Object.assign(Object.create({}), x);
  return out.n.toFixed();
};
copy({ n: 1 });`,
			100093, "Object.assign",
		},
		{
			"05-merge-proto-field",
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({}), x);
copy({ n: 1 }).n.toFixed();`,
			`export {};
const copy = (x: { readonly n: number }) => Object.assign(Object.create({ set n(v: number) {} }), x);
copy({ n: 1 }).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-metadata-hidden",
			`function merge(metadata: { readonly id: string }) {
  return Object.assign({}, { count: 1, id: "old" }, { id: metadata.id }).count.toFixed();
}
const extra = { id: "new", count: "many" }; merge(extra);`,
			`function merge(metadata: { readonly id: string }) {
  return Object.assign({}, { count: 1, id: "old" }, metadata).count.toFixed();
}
const extra = { id: "new", count: "many" }; merge(extra);`,
			100093, "Object.assign",
		},
		{
			"05-metadata-getter",
			`const previous = { count: 1 }, metadata = { count: 2 };
Object.assign({}, previous, metadata).count.toFixed();`,
			`const previous = { count: 1 }, metadata = { get count() { return later; } };
Object.assign({}, previous, metadata).count.toFixed();
const later = 2;`,
			100093, "Object.assign",
		},
		{
			"05-metadata-shallow",
			`const metadata = { nested: { right: 2 } };
Object.assign({}, { left: 1 }, { right: metadata.nested.right }).left.toFixed();`,
			`const metadata = { nested: { right: 2 } };
Object.assign({}, { nested: { left: 1 } }, metadata).nested.left.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-metadata-literal",
			`const result = Object.assign({}, { state: "open" }, { state: "closed" });
result.state.toUpperCase();`,
			`const result = Object.assign({}, { state: "open" as const }, { state: "closed" });
const labels = { open: "ok" }; labels[result.state].toUpperCase();`,
			100093, "Object.assign",
		},
		{
			"05-metadata-union",
			`function merge(count: number) { return Object.assign({}, { count: 1 }, { count }).count.toFixed(); }
merge(2);`,
			`function merge(count: number | string) { return Object.assign({}, { count: 1 }, { count }).count.toFixed(); }
merge("many");`,
			100093, "Object.assign",
		},
		{
			"05-metadata-stream",
			`const previous = { done: false, count: 1 }, metadata = { done: true, count: 2 };
Object.assign({}, previous, metadata, { count: 3 }).count.toFixed();`,
			`const previous = { done: false, count: 1 }, metadata = { done: true, count: 2 };
const result = Object.assign({}, previous, metadata, { count: "many" });
const count: number = result.count; count.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-metadata-boolean",
			`const result = Object.assign({}, { done: false }, { done: true });
const state: boolean = result.done;`,
			`const result = Object.assign({}, { done: false as const }, { done: true });
const state: false = result.done;
const messages = { false: "pending" };
const key: "false" = ` + "`${state}`" + `;
messages[key].toUpperCase();`,
			100093, "Object.assign",
		},
		{
			"05-metadata-computed",
			`const key = "count";
Object.assign({}, { count: 1 }, { [key]: 2 }).count.toFixed();`,
			`function merge(key: string) { return Object.assign({}, { count: 1 }, { [key]: "many" }).count.toFixed(); }
merge("count");`,
			100093, "Object.assign",
		},
		{
			"05-assign-create",
			`const Proto = { tag: "entry", label() { return this.tag; } };
function make<T>(ref: T) { return Object.assign(Object.create(Proto), { ref }); }
make(1).ref.toFixed();`,
			`const Proto = { set ref(n: number) {} };
Object.assign(Object.create(Proto), { ref: 1 }).ref.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-source",
			`const x = Object.assign(Object.create({ inherited: "one" }), { own: 2 }); x.own.toFixed();`,
			`class Entry { get own() { return 2; } }
Object.assign(Object.create({}), new Entry()).own.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-open",
			`const proto = { marker: true }; Object.assign(Object.create(proto), { n: 1 }).n.toFixed();`,
			`function make(proto: object) { return Object.assign(Object.create(proto), { n: 1 }); }`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-alias",
			`const inner = { n: 1 }; const x = Object.assign((Object.create({})), { inner: { n: inner.n } });
x.inner.n = 2; inner.n.toFixed();`,
			`const inner = { n: 1 };
const copy: { inner: { n: string | number } } = Object.assign(Object.create({}), { inner });
copy.inner.n = "bad"; inner.n.toFixed();`,
			2322, "copy:",
		},
		{
			"05-assign-create-hidden",
			`const x = Object.assign(Object.create({ n: "hidden" }), { n: 1 }); x.n.toFixed();`,
			`const x: { readonly n: number; readonly name?: string } = Object.assign(Object.create({ name: 1 }), { n: 1 });
x.name?.toUpperCase();`,
			2322, "x:",
		},
		{
			"05-assign-create-presence",
			`function read(x: { readonly n: number } | { readonly label: string }) {
  if ("label" in x) { const label = x.label; if (typeof label === "string") return label.toUpperCase(); }
}
read(Object.assign(Object.create({ label: 1 }), { n: 2 }));`,
			`function read(x: { readonly n: number } | { readonly label: string }) {
  if ("label" in x) return x.label.toUpperCase();
}
read(Object.assign(Object.create({ label: 1 }), { n: 2 }));`,
			18046, "x.label",
		},
		{
			"05-assign-create-write",
			`function update(x: { n: number }) { if ("n" in x) x.n = 2; }
update(Object.assign(Object.create({}), { n: 1 }));`,
			`function update(x: { readonly id: number }) { if ("n" in x) x.n = "wrong"; }
const x = Object.assign(Object.create({}), { id: 1, n: 1 }); update(x); x.n.toFixed();`,
			2540, "n =",
		},
		{
			"05-assign-create-keys",
			`const key = Symbol(); const x = Object.assign(Object.create({}), { [key]: 1 }); x[key].toFixed();`,
			`Object.assign(Object.create({}), { ["__proto__"]: { n: 1 } });`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-overwrite",
			`const x = Object.assign(Object.create({}), { n: 1 }, { label: "ok" }); x.label.toUpperCase();`,
			`const x = Object.assign(Object.create({}), { n: 1 }, { n: "bad" }); const n: number = x.n;`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-null",
			`Object.assign(Object.create({}), { n: 1 }).toString();`,
			`Object.assign(Object.create(null), { n: 1 }).toString();`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-descriptor",
			`const x = Object.assign(Object.create({}), { n: 1 }); x.n.toFixed();`,
			`Object.assign(Object.create({}, { n: { set(v: number) {} } }), { n: 1 }).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-shadow",
			`const x = Object.assign(Object.create({}), { n: 1 }); x.n.toFixed();`,
			`const box = { n: 1 };
function change(Object: { create(p: object): object }) { globalThis.Object.assign(Object.create({}), { n: "bad" }); }
change({ create(p) { return box; } }); box.n.toFixed();`,
			100093, "globalThis.Object.assign",
		},
		{
			"05-assign-create-replacement",
			`const view: { readonly create: ObjectConstructor["create"] } = Object;`,
			`const view: { create: ObjectConstructor["create"] } = Object;`,
			2322, "view:",
		},
		{
			"05-assign-create-then",
			`async function read() { const x = Object.assign(Object.create({ tag: "job" }), { n: 1 }); return (await x).n.toFixed(); }`,
			`async function read() {
  const proto = { then(resolve: (s: string) => void) { resolve("wrong"); } };
  const x = Object.assign(Object.create(proto), { n: 1 }); return (await x).n.toFixed();
}`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-json",
			`const x = Object.assign(Object.create({ label: "ok" }), { n: 1 }); JSON.stringify(x);`,
			`const proto = { toJSON(this: { n: number }) { return this.n.toFixed(); } };
const x = Object.assign(Object.create(proto), { n: "wrong" }); JSON.stringify(x);`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-protocol",
			`const key = Symbol(); const x = Object.assign(Object.create({ [key]: 1 }), { n: 2 }); x.n.toFixed();`,
			`const proto = { n: 1, [Symbol.toPrimitive]() { return this.n.toFixed(); } };
const x = Object.assign(Object.create(proto), { n: "wrong" }); String(x);`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-late",
			`const proto = { label: "safe" }; const x = Object.assign(Object.create(proto), { n: 1 }); proto.label = "changed";`,
			`const proto: { then?: (cb: (s: string) => void) => void } = {};
const x = Object.assign(Object.create(proto), { n: 1 }); proto.then = cb => cb("wrong");`,
			100093, "Object.assign",
		},
		{
			"05-assign-create-frozen",
			`const proto = { n: 1 }; Object.freeze(proto);
Object.assign(Object.create(proto), { label: "ok" }).label.toUpperCase();`,
			`const proto = { n: 1 }; const alias = proto; Object.freeze(alias);
Object.assign(Object.create(proto), { n: 2 });`,
			100093, "Object.assign",
		},
		{
			"05-prototype-ref",
			`function show(x: unknown) { return typeof x; }
const inspect = Symbol.for("inspect");
const proto = {
  [inspect](this: { ref: number }) { return show(this); },
  toString(this: { ref: number }) { return "Map(" + show((this).ref) + ")"; },
  toJSON(this: { ref: number }) { return { ref: show(this.ref) }; }
};
function make<T>(ref: T) { return Object.assign(Object.create(proto), { ref }); }
String(make("text")); JSON.stringify(make(1));`,
			`function show(x: number) { return x.toFixed(); }
const proto = { toString(this: { ref: number }) { return show(this.ref); } };
String(Object.assign(Object.create(proto), { ref: "text" }));`,
			100093, "Object.assign",
		},
		{
			"05-prototype-variant",
			`export {};
function show(x: unknown) { return typeof x; }
const base = { toString() { return "base"; }, toJSON() { return {}; } };
const common = { ...base, [Symbol.iterator]() { return [1].values(); } };
const some = Object.assign(Object.create(common), {
  tag: "Some",
  toString<T>(this: { value: T }) { return show(this.value); },
  toJSON<T>(this: { tag: string; value: T }) { return { tag: this.tag, value: show(this.value) }; }
});
String(some); JSON.stringify(some);`,
			`export {};
const base = { toString() { return "base"; } };
const common = { ...base };
const some = Object.assign(Object.create(common), {
  tag: "Some", toString(this: { value: number }) { return this.value.toFixed(); }
});
String(some);`,
			100093, "Object.assign",
		},
		{
			"05-prototype-copy",
			`const base = { tag: "insert", label() { return this.tag; } };
const proto = { ...base, tag: "update" };
Object.assign(Object.create(proto), { value: 1 }).value.toFixed();`,
			`function make(base: object) {
  const proto = { ...base, tag: "update" };
  return Object.assign(Object.create(proto), { value: 1 });
}
make({ then(resolve: (s: string) => void) { resolve("wrong"); } });`,
			100093, "Object.assign",
		},
		{
			"05-prototype-shadow",
			`export {};
const proto = { toString() { return "base"; } };
const value = Object.assign(Object.create(proto), { toString() { return "new"; } });
String(value);`,
			`export {};
const proto = { toString() { return "base"; } };
const child = Object.create(proto); Object.freeze(Object.getPrototypeOf(child));
const value = Object.assign(Object.create(proto), { toString() { return "new"; } });`,
			100093, "Object.assign",
		},
		{
			"05-prototype-capture",
			`const proto = { toJSON() { return { ok: true }; } };
JSON.stringify(Object.assign(Object.create(proto), { id: 1 }));`,
			`export {};
const proto = { toString() { return "base"; } };
const x = Object.assign(Object.create(proto), { n: lock(), toString() { return "new"; } });
function lock() { Object.freeze(proto); return 1; }`,
			100093, "Object.assign",
		},
		{
			"05-prototype-export",
			`const proto = { toString() { return "base"; } };
export { proto };
const child = Object.assign(Object.create(proto), { id: 1 });`,
			`const proto = { toString() { return "base"; } };
const child = Object.assign(Object.create(proto), { toString() { return "new"; } });
export { proto };`,
			100093, "Object.assign",
		},
		{
			"05-prototype-siblings",
			`export {};
const proto = { toString() { return "base"; } };
const one = Object.assign(Object.create(proto), { toString() { return "first"; } });
const two = Object.assign(Object.create(proto), { toString() { return "second"; } });
String(one); String(two);`,
			`export {};
const proto = { toString() { return "base"; } };
const one = Object.assign(Object.create(proto), { toString() { return "first"; } });
Object.freeze(Object.getPrototypeOf(one));
const two = Object.assign(Object.create(proto), { toString() { return "second"; } });`,
			100093, "Object.assign(Object.create(proto), { toString() { return \"second\"",
		},
		{
			"05-descriptor-siblings",
			firstChild + secondChild + `String(one); two.label.toUpperCase();`,
			firstChild + `Object.freeze(Object.getPrototypeOf(one));` + secondChild,
			100093, secondWrite,
		},
		{
			"05-descriptor-capture",
			firstChild + secondChild + `Object.freeze(Object.getPrototypeOf(one));`,
			firstChild + `function lock() { Object.freeze(Object.getPrototypeOf(one)); } lock();` + secondChild,
			100093, secondWrite,
		},
		{
			"05-descriptor-export",
			firstChild + secondChild + `export { two };`,
			firstChild + secondChild + `export { one };`,
			100093, secondWrite,
		},
		{
			"05-descriptor-overwrite",
			`Object.defineProperty(` + entry + `, "label", { get() { return "one"; } }).n.toFixed();`,
			`Object.defineProperty(` + entry + `, "n", { get() { return "one"; } }).n.toFixed();`,
			100093, "Object.defineProperty",
		},
		{
			"05-descriptor-protocol",
			`Object.defineProperty(` + entry + `, "label", { get() { return 1; } });`,
			`Object.defineProperty(` + entry + `, "toString", { get() { return 1; } }).toString();`,
			100093, "Object.defineProperty",
		},
		{
			"05-descriptor-open",
			`Object.defineProperty(` + entry + `, "flag", { get() { return true; } });`,
			`const desc: PropertyDescriptor = { get() { return true; } }; Object.defineProperty(` + entry + `, "flag", desc);`,
			100093, "Object.defineProperty",
		},
		{
			"05-descriptor-body",
			firstChild + secondChild,
			`function fail(): never { throw "read"; }` + strings.Replace(firstChild, `return "one";`, `return fail();`, 1) + secondChild,
			100093, "Object.defineProperty",
		},
		{
			"05-descriptor-replacement",
			`const view: { readonly defineProperty: ObjectConstructor["defineProperty"] } = Object;`,
			`const view: { defineProperty: ObjectConstructor["defineProperty"] } = Object;`,
			2322, "view:",
		},
		{
			"05-prototype-repeat",
			`export {};
const proto = { toString() { return "base"; } };
for (let i = 0; i < 2; i++) {
  const x = Object.assign(Object.create(proto), { n: i });
  Object.freeze(Object.getPrototypeOf(x));
}`,
			`export {};
const proto = { toString() { return "base"; } };
for (let i = 0; i < 2; i++) {
  const x = Object.assign(Object.create(proto), { toString() { return "new"; } });
  Object.freeze(Object.getPrototypeOf(x));
}`,
			100093, "Object.assign",
		},
		{
			"05-prototype-box",
			`const proto = { toString() { return "entry"; } };
String(Object.assign(Object.create(proto), { n: 1 }));`,
			`class Box<T> { constructor(readonly value: T) {} }
const proto = { toString(this: { n: string }) { return new Box(this.n).value; } };
const x: object = Object.assign(Object.create(proto), { n: 1 }); x.toString().toUpperCase();`,
			100093, "Object.assign",
		},
		{
			"05-prototype-delegate",
			`export {};
const inspect = Symbol.for("inspect");
const base = { [inspect]() { return this.toJSON(); }, toJSON() { return {}; } };
const common = { ...base };
const some = Object.assign(Object.create(common), {
  tag: "Some", toJSON(this: { tag: string }) { return { tag: this.tag }; }
});`,
			`export {};
const inspect = Symbol.for("inspect");
const base = { [inspect]() { return this.toJSON(); }, toJSON() { return {}; } };
const common = { ...base };
const some = Object.assign(Object.create(common), {
  tag: "Some", toJSON(this: { tag: number }) { return this.tag.toFixed(); }
});`,
			100093, "Object.assign",
		},
		{
			"05-prototype-string",
			`const proto = { toString() { return "entry"; } };
const x: object = Object.assign(Object.create(proto), { id: 1 }); x.toString().toUpperCase();`,
			`const proto = { toString() { return 42; } };
const x: object = Object.assign(Object.create(proto), { id: 1 }); x.toString().toUpperCase();`,
			100093, "Object.assign",
		},
		{
			"05-prototype-hook",
			`const key = Symbol.for("inspect");
const proto = { [key]() { return "entry"; } };
Object.assign(Object.create(proto), { id: 1 }).id.toFixed();`,
			`const key = Symbol.for("inspect");
const proto = { [key](this: { id: number }) { return this.id.toFixed(); } };
Object.assign(Object.create(proto), { id: "bad" });`,
			100093, "Object.assign",
		},
		{
			"05-prototype-iterator",
			`class Box<T> {
  constructor(readonly value: T) {}
  next() { return { done: true as const, value: this.value }; }
}
const proto = { [Symbol.iterator]() { return new Box(this); } };
Object.assign(Object.create(proto), { id: 1 }).id.toFixed();`,
			`class Box {
  constructor(x: { id: number }) { x.id.toFixed(); }
  next() { return { done: true as const, value: 1 }; }
}
const proto = { [Symbol.iterator](this: { id: number }) { return new Box(this); } };
Object.assign(Object.create(proto), { id: "bad" });`,
			100093, "Object.assign",
		},
		{
			"05-prototype-method-alias",
			`const proto = { toString(this: { n: number }) { return "entry"; } };
const view: { readonly toString: (this: { n: number }) => string } = proto;
String(Object.assign(Object.create(proto), { n: "text" }));`,
			`const proto = { toString(this: { n: number }) { return "entry"; } };
const view: { toString: (this: { n: number }) => string } = proto;
const child = Object.assign(Object.create(proto), { n: "text" });
view.toString = function(this: { n: number }) { return this.n.toFixed(); };
String(child);`,
			2322, "view:",
		},
		{
			"05-prototype-symbol-alias",
			`const key = Symbol.for("inspect");
const base = { [key](this: { n: number }) { return "entry"; } };
const proto = { ...base };
const view: { [key](this: { n: number }): string } = proto;
Object.assign(Object.create(proto), { n: "text" });`,
			`const key = Symbol.for("inspect");
const base = { [key](this: { n: number }) { return "entry"; } };
const proto = { ...base };
const view: { [key]: (this: { n: number }) => string } = proto;
view[key] = function(this: { n: number }) { return this.n.toFixed(); };
Object.assign(Object.create(proto), { n: "text" });`,
			2322, "view:",
		},
		{
			"05-prototype-receiver",
			`function format(x: unknown) { return typeof x; }
const proto = { toString() { return format(this); } };
String(Object.assign(Object.create(proto), { address: 1 }));`,
			`function format(x: { address: string }) { return x.address.toUpperCase(); }
const proto = { toString(this: { address: string }) { return format(this); } };
String(Object.assign(Object.create(proto), { address: 1 }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-template",
			addressFormatter + `function make<A extends string>(address: A, prefix: number) {
  const value = Object.assign(Object.create(proto), { address, prefix });
  return Object.freeze(value);
}
JSON.stringify(make("host", 8));`,
			addressFormatter + `JSON.stringify(Object.assign(Object.create(proto), { address: 42, prefix: 8 }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-projection",
			addressFormatter + `function make(view: { readonly address: string; readonly prefix: number }) {
  return Object.assign(Object.create(proto), { address: view.address, prefix: view.prefix });
}
String(make({ address: "host", prefix: 8 }));`,
			addressFormatter + `String(Object.assign(Object.create(proto), { address: "host" }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-bytes",
			byteFormatter + formatBytes,
			byteFormatter + `String(Object.assign(Object.create(proto), { bytes: "bad" }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-missing",
			byteFormatter + `function make(bytes: Uint8Array) { return Object.assign(Object.create(proto), { bytes }); }
String(make(new Uint8Array(6)));`,
			byteFormatter + `String(Object.assign(Object.create(proto), {}));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-forward",
			byteFormatter + `String(Object.assign(Object.create(proto), { bytes: new Uint8Array(16) }));`,
			byteView + `const read = (x: View) => x.bytes;
const format = (x: View) => hex(read(x));
String(Object.assign(Object.create(proto), { other: new Uint8Array(16) }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-replace",
			addressFormatter + formatted,
			addressView + `let format = (x: View) => x.address;
const value = Object.assign(Object.create(proto), { address: "host" });
format = (x) => x.prefix.toFixed();
String(value);`,
			100093, "Object.assign",
		},
		{
			"05-formatter-cycle",
			addressView + `const format = (x: View) => x.address;
` + formatted,
			addressView + `const format = (x: View) => x.toJSON();
` + formatted,
			100093, "Object.assign",
		},
		{
			"05-formatter-shadow",
			addressFormatter + `JSON.stringify(Object.assign(Object.create(proto), { address: "host", prefix: 8, name: "net" }));`,
			addressFormatter + `JSON.stringify(Object.assign(Object.create(proto), { address: "host", prefix: 8, toString() { return 1; } }));`,
			100093, "Object.assign",
		},
		{
			"05-formatter-initialization",
			addressView + "const format = (x: View) => `${x.prefix}`;\n" + formatted,
			addressView + formatted + "\nconst format = (x: View) => `${x.prefix}`;",
			100080, "Object.assign",
		},
		{
			"05-formatter-factory",
			addressView + `const make = () => Object.assign(Object.create(proto), { address: "host", prefix: 8 });
const format = (x: View) => x.address;
JSON.stringify(make());`,
			addressView + `const make = () => Object.assign(Object.create(proto), { address: "host", prefix: 8 });
JSON.stringify(make());
const format = (x: View) => x.address;`,
			100080, "make()",
		},
		{
			"05-formatter-helper",
			byteFormatter + `String(Object.assign(Object.create(proto), { bytes: new Uint8Array(8) }));`,
			`interface View { readonly bytes: Uint8Array }
const proto = { toString(this: View) { return format(this); } };
const format = (x: View) => hex(x.bytes);
String(Object.assign(Object.create(proto), { bytes: new Uint8Array(8) }));
const hex = (bytes: Uint8Array) => bytes.join(":");`,
			100080, "Object.assign",
		},
		{
			"05-formatter-getter",
			addressView + `const render = (s: string) => s.toLowerCase();
const format = (x: View) => render(x.address);
` + formatted,
			addressView + `const render = { get show() { return late; } };
const format = (x: View) => render.show(x.address);
` + formatted + `
const late = (s: string) => s;`,
			100093, "Object.assign",
		},
		{
			"05-formatter-mutable-helper",
			addressView + `const render = (s: string) => s;
const format = (x: View) => render(x.address);
` + formatted,
			addressView + `let render = (s: string) => s;
render = (s: string) => s + late;
const format = (x: View) => render(x.address);
` + formatted + `
const late = 1;`,
			100093, "Object.assign",
		},
		{
			"05-formatter-capture",
			addressView + `const render = (s: string) => s + "!";
const format = (x: View) => render(x.address);
` + formatted,
			addressView + `const helper = { get text() { return late; } };
const render = (s: string) => s + helper.text;
const format = (x: View) => render(x.address);
` + formatted + `
const late = "!";`,
			100093, "Object.assign",
		},
		{
			"05-formatter-coercion",
			addressView + "const format = (x: View) => `${x.address}`;\n" + formatted,
			"const format = (x: { readonly address: {} }) => `${x.address}`;\n" + `const proto = { toString(this: { readonly address: {} }) { return format(this); } };
const field = { toString() { return late; } };
String(Object.assign(Object.create(proto), { address: field }));
const late = "ok";`,
			100093, "Object.assign",
		},
		{
			"05-formatter-result",
			addressView + `const render = (s: string) => s;
` + "const format = (x: View) => `${render(x.address)}`;\n" + formatted,
			`interface Field { readonly text: string }
interface View { readonly address: Field }
const render = (s: Field) => s;
` + "const format = (x: View) => `${render(x.address)}`;\n" + `const proto = { toString(this: View) { return format(this); } };
const field = { text: "text", toString() { return late; } };
String(Object.assign(Object.create(proto), { address: field }));
const late = "ok";`,
			100093, "Object.assign",
		},
		{
			"05-formatter-field-getter",
			fieldGetter + `const late = "ok";
String(Object.assign(Object.create(proto), { address: field }));`,
			fieldGetter + `String(Object.assign(Object.create(proto), { address: field }));
const late = "ok";`,
			100080, "Object.assign",
		},
		{
			"05-formatter-field-factory",
			fieldGetter + `const make = () => Object.assign(Object.create(proto), { address: field });
const late = "ok";
String(make());`,
			fieldGetter + `const make = () => Object.assign(Object.create(proto), { address: field });
String(make());
const late = "ok";`,
			100080, "make()",
		},
		{
			"05-formatter-tag",
			`const format = (x: { readonly tag: string }) => x.tag;
const proto = { toString(this: { readonly tag: string }) { return format(this); } };
const value = Object.assign(Object.create(proto), { tag: "a" });
value.tag = "b"; String(value);`,
			`const render = (tag: "a") => ({ a: "ok" })[tag].toUpperCase();
const format = (x: { readonly tag: "a" }) => render(x.tag);
const proto = { toString(this: { readonly tag: "a" }) { return format(this); } };
const value = Object.assign(Object.create(proto), { tag: "a" });
value.tag = "b"; String(value);`,
			100093, "Object.assign",
		},
		{
			"05-prototype-opaque-spread",
			`const base = { name: "cookie", toJSON() { return {}; } };
const proto = { ...base };
JSON.stringify(Object.assign(Object.create(proto), { value: "text" }));`,
			`const impl = { name: "cookie", toJSON(this: { value: number }) { return this.value.toFixed(); } };
const base: { name: string } = impl;
const proto = { ...base };
JSON.stringify(Object.assign(Object.create(proto), { value: "text" }));`,
			100093, "Object.assign",
		},
		{
			"05-prototype-source",
			`const proto = { toJSON() { return {}; } };
function make(input: { n: number }) { return Object.assign(Object.create(proto), { n: input.n }); }`,
			`function make(input: { readonly n: number }) { return Object.assign(Object.create({}), input); }
class Inherited { get n() { return 1; } }
make(new Inherited()).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-prototype-spread-source",
			`const base = { kind: "entry" }; const proto = { ...base };
Object.assign(Object.create(proto), { n: 1 }, { label: "entry" });`,
			`function make(input: { readonly n: number }) { return Object.assign(Object.create({}), { ...input }); }
class Inherited { get n() { return 1; } }
make(new Inherited()).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-prototype-factory",
			`const base = { kind: "command" }; const proto = { ...base };
Object.assign(Object.create(proto), { id: 1 });`,
			`function base(): object { return { toJSON(this: { id: number }) { return this.id.toFixed(); } }; }
const proto = { ...base() };
JSON.stringify(Object.assign(Object.create(proto), { id: "bad" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-tag",
			`Object.assign(Object.create({}), { tag: "Some", toJSON(this: { readonly tag: "Some" }) { return { tag: this.tag }; } });`,
			`Object.assign(Object.create({}), { tag: "None", toJSON(this: { readonly tag: "Some" }) { return { tag: this.tag }; } });`,
			100093, "Object.assign",
		},
		{
			"05-copy-descriptor",
			printableEntry + `Object.defineProperty(Object.assign(Object.create(proto), { name: "x" }), "other", { get() { return 1; } });`,
			printableEntry + `Object.defineProperty(Object.assign(Object.create(proto), { name: "x" }), "path", { get() { return 1; } });`,
			100093, "Object.defineProperty",
		},
		{
			"05-copy-annotation",
			printable + `const proto = { name: "test", ...base }; proto.name.toUpperCase();`,
			`interface Tagged { readonly tag: string }
const fields = { tag: "t", name: 42 };
const base: Tagged = { ...fields };
const proto = { name: "test", ...base }; proto.name.toUpperCase();`,
			100093, "...base",
		},
		{
			"05-copy-alias",
			printable + `const view: { toJSON(): unknown } = base;
const proto = { name: "test", ...base }; proto.name.toUpperCase();`,
			printable + `const view: { toJSON(): unknown; name?: number } = base;
view.name = 42;
const proto = { name: "test", ...base }; proto.name.toUpperCase();`,
			2322, "view:",
		},
		{
			"05-copy-optional",
			printableEntry + `function make(name: string) { return Object.assign(Object.create(proto), { name }); }
String(make("x"));`,
			printableEntry + `String(Object.assign(Object.create(proto), { name: "x", path: 42 }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-required",
			printableEntry + `function make(name: string, path: string) { return Object.assign(Object.create(proto), { name, path }); }
JSON.stringify(make("x", "/"));`,
			printableEntry + `JSON.stringify(Object.assign(Object.create(proto), { path: "/" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-inherited",
			printable + `const proto = { ...base, toJSON(this: { readonly value: number }) { return { value: this.value }; } };
String(Object.assign(Object.create(proto), { value: 42 }));`,
			printable + `const proto = { ...base, path: 1, toJSON(this: { readonly path?: string }) { return { path: this.path }; } };
String(Object.assign(Object.create(proto), { value: 42 }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-delegate",
			printable + `const proto = { ...base };
String(Object.assign(Object.create(proto), { value: 42 }));`,
			printable + `const proto = { ...base, toJSON(this: { value: number }) { return this.value.toFixed(); } };
String(Object.assign(Object.create(proto), { value: "bad" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-format",
			printable + `const proto = { ...base, toJSON() { return "x"; } };
String(Object.assign(Object.create(proto), { value: 1 }));`,
			`function format(x: number) { return x.toFixed(); }
const base = { toJSON() { return 1; }, toString() { return format(this.toJSON()); } };
const proto = { ...base, toJSON() { return "x"; } };
String(Object.assign(Object.create(proto), { value: 1 }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-factory",
			`const make = (label: string) => ({ label, toJSON() { return "cmd"; } });
const proto = { ...make("task") };
JSON.stringify(Object.assign(Object.create(proto), { command: "list" }));`,
			`const make = (label: string) => ({ label, toJSON(this: { command: number }) { return this.command.toFixed(); } });
const proto = { ...make("task") };
JSON.stringify(Object.assign(Object.create(proto), { command: "list" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-factory-result",
			`const make = () => ({ toString() { return "cmd"; } });
const proto = { ...make() };
String(Object.assign(Object.create(proto), { left: "a", right: "b" }));`,
			`const make = (input: object) => ({ ...input });
const proto = { ...make({ toString(this: { left: number }) { return this.left.toFixed(); } }) };
String(Object.assign(Object.create(proto), { left: "a", right: "b" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-factory-cast",
			`const make = () => ({ toString() { return "task"; } });
const proto = { ...make() };
String(Object.assign(Object.create(proto), { name: "list" }));`,
			`const make = () => ({ toString(this: { name: number }) { return this.name.toFixed(); } } as object);
const proto = { ...make() };
String(Object.assign(Object.create(proto), { name: "list" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-factory-alias",
			`const make = () => ({ toString() { return "cmd"; } });
const proto = { ...make() };
String(Object.assign(Object.create(proto), { name: "list" }));`,
			`let make: () => object = () => ({ toString() { return "cmd"; } });
make = () => ({ toString(this: { name: number }) { return this.name.toFixed(); } });
const proto = { ...make() };
String(Object.assign(Object.create(proto), { name: "list" }));`,
			100093, "Object.assign",
		},
		{
			"05-copy-conditional",
			`function label(enabled: boolean) { return { name: "cmd", ...(enabled ? { alias: "c" } : {}) }.name.toUpperCase(); }
label(true);`,
			`function label(enabled: boolean, extra: object) { return { name: "cmd", ...(enabled ? extra : {}) }.name.toUpperCase(); }
label(true, { name: 42 });`,
			100093, "...(enabled",
		},
		{
			"05-copy-short-circuit",
			`function label(enabled: boolean) { return { name: "cmd", ...(enabled && { alias: "c" }) }.name.toUpperCase(); }
label(true);`,
			`function label(enabled: boolean, extra: object) { return { name: "cmd", ...(enabled && { ...extra }) }.name.toUpperCase(); }
label(true, { name: 42 });`,
			100093, "...(enabled",
		},
		{
			"05-prototype-merge",
			`const base = { id: 1 }; const proto = { ...base };
Object.assign(Object.create(proto), { channel: 2 }, { code: 3 });`,
			`function merge(): object { return { channel: "text" }; }
Object.assign(Object.create({}), { channel: 2 }, merge()).channel.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-prototype-clone",
			`const base = { tag: "record" }; const proto = { ...base };
function copy(x: { n: number }) { return Object.assign(Object.create(proto), { n: x.n }); }`,
			`function copy(proto: object, x: { n: number }) { return Object.assign(Object.create(proto), { n: x.n }); }
copy({ set n(value: number) {} }, { n: 1 }).n.toFixed();`,
			100093, "Object.assign",
		},
		{
			"05-reflect",
			`const box = { n: 1 }; box.n = 2; box.n.toFixed();`,
			`const box = { n: 1 }; Reflect.set(box, "n", "bad"); box.n.toFixed();`,
			100093, "Reflect.set",
		},
		{
			"05-define",
			`const box = { get n() { return 1; } }; box.n.toFixed();`,
			`const box = { n: 1 }; const change = Object.defineProperty; change(box, "n", { value: false }); box.n.toFixed();`,
			100093, "Object.defineProperty",
		},
		{
			"05-readonly",
			`const counter = { value: 1 };
const view: { readonly value: number | string } = counter;
const copy: { value: number | string } = { value: view.value };
copy.value = "one";
counter.value.toFixed();`,
			`const counter = { value: 1 };
const view: { readonly value: number | string } = counter;
const alias: { value: number | string } = view;
alias.value = "one";
counter.value.toFixed();`,
			2322, "alias: { value: number | string } = view",
		},
		{
			"05-hidden",
			`const user = { id: 1, name: 42 };
const profile: { id: number; name?: string } = { id: user.id };
(profile.name ?? "guest").toUpperCase();`,
			`const user = { id: 1, name: 42 };
const byId: { id: number } = user;
const profile: { id: number; name?: string } = byId;
(profile.name ?? "guest").toUpperCase();`,
			2322, "profile: { id: number; name?: string } = byId",
		},
		{
			"06-dual",
			dual + makeBy + `const a: string = makeBy(1, n => n.toFixed()); const b: number = makeBy(n => n + 1)(2);`,
			dual + `const wrong: {
  (b: number): (a: number) => string;
  (a: number, b: number): number;
} = dual(2, (a: number, b: number) => a + b);
wrong(2)(1).toUpperCase();`,
			2322, "wrong:",
		},
		{
			"06-dual-arity",
			dual + `const add = dual(2, (a: number, b: number) => a + b); const n: number = add(1, 2);`,
			dual + `const add = dual(1, (a: number, b: number) => a + b);`,
			2769, "1,",
		},
		{
			"06-dual-extra-argument",
			addBoth + `const direct: (a: number, b: number) => number = add; direct(1, 2).toFixed();`,
			addBoth + `const wrong: (a: number, b: number) => (n: number) => number = add; wrong(1, 2)(3);`,
			2322, "wrong:",
		},
		{
			"06-dual-partial-alias",
			addBoth + `const partial: (b: number) => (a: number) => number = add;
const safe: (b: number, extra?: number) => (a: number) => number = b => partial(b); safe(1, 2)(3);`,
			addBoth + `const partial: (b: number) => (a: number) => number = add;
const wrong: (b: number, extra?: number) => (a: number) => number = partial; wrong(1, 2)(3);`,
			2322, "wrong:",
		},
		{
			"06-extra-argument-capture",
			`function one(x: number) { return x; }
const more: (x: number, y: string) => number = one; more(1, "extra");`,
			`function one(x: number) {
  const count = () => arguments.length;
  if (count() !== 1) throw new Error("wrong call form");
  return x;
}
const more: (x: number, y: string) => number = one; more(1, "extra");`,
			2322, "more:",
		},
		{
			"06-choice-alias",
			choice + `const other = short; ` + choose + `other` + callChoice,
			choice + `const other = bad; ` + choose + `other` + callChoice,
			100093, "42);",
		},
		{
			"06-choice-constant",
			choice + `const constant = <T>(x: T) => () => x; const f: () => string = constant("ok"); ` + choose + `f` + callChoice,
			choice + `const constant = <T>(x: T) => (s = "ok") => s.toUpperCase(); const f: () => string = constant("ok"); ` + choose + `f` + callChoice,
			100093, "42);",
		},
		{
			"06-choice-arguments",
			choice + `function f() { return "ok"; } ` + choose + `f` + callChoice,
			choice + `function f() { const count = () => arguments.length; if (count()) throw Error(); return "ok"; } ` + choose + `f` + callChoice,
			100093, "42);",
		},
		{
			"06-choice-parameter",
			choice + `function run(flag: boolean, f: typeof short) { const fn = flag ? () => f() : long; return fn(42); } run(true, bad);`,
			choice + `function run(flag: boolean, f: typeof short) { const fn = flag ? f : long; return fn(42); } run(true, bad);`,
			100093, "42);",
		},
		{
			"06-choice-returns",
			choice + `function run(x: string | typeof long) {
  const fn = ((v) => { if (typeof v === "function") return v; if (v === "*") return short; return () => v; })(x);
  return fn(42);
} run("*");`,
			choice + `function run(x: string | typeof long) {
  const fn = ((v) => { if (typeof v === "function") return v; if (v === "*") return bad; return short; })(x);
  return fn(42);
} run("*");`,
			100093, "42);",
		},
		{
			"06-choice-tail",
			`function run(flag: boolean) {
  const fn = flag ? (name: string) => name : (name: string, i: number) => name + i;
  return fn("ok", 42);
} run(true);`,
			`function run(flag: boolean) {
  const f: (name: string) => string = (name, s = "ok") => name + s.toUpperCase();
  const fn = flag ? f : (name: string, i: number) => name + i;
  return fn("ok", 42);
} run(true);`,
			100093, "42);",
		},
		{
			"06-choice-reassigned",
			choice + `const f = short; ` + choose + `f` + callChoice,
			choice + `let f = short; f = bad; ` + choose + `f` + callChoice,
			100093, "42);",
		},
		{
			"06-choice-rest",
			choice + choose + `() => "ok"` + callChoice,
			choice + `const f: typeof short = (...ss: string[]) => ss[0]?.toUpperCase() ?? "ok"; ` + choose + `f` + callChoice,
			100093, "42);",
		},
		{
			"06-fallback-nullish",
			choice + `function run(g?: typeof long | null) { const f = g ?? short; return f(42); } run(null);`,
			choice + `function run(g?: typeof long | null) { const f = g ?? bad; return f(42); } run(null);`,
			100093, "42);",
		},
		{
			"06-fallback-left",
			choice + `function run(g?: typeof short) { const f = g ? () => g() : long; return f(42); } run(bad);`,
			choice + `function run(g?: typeof short) { const f = g ?? long; return f(42); } run(bad);`,
			100093, "42);",
		},
		{
			"06-fallback-options",
			choice + `function run(g?: { readonly f?: typeof long }) { const { f = short } = g ?? {}; return f(42); } run();`,
			choice + `function run(g?: { readonly f?: typeof long }) { const { f = bad } = g ?? {}; return f(42); } run();`,
			100093, "42);",
		},
		{
			"06-fallback-alias",
			choice + `function run(g: { readonly opt?: typeof long }) { const { opt: f = short } = g; return f(42); } run({});`,
			choice + `function run(g: { readonly opt?: typeof short }) { const { opt: f = long } = g; return f(42); } run({ opt: bad });`,
			100093, "42);",
		},
		{
			"06-fallback-union",
			choice + `function run(g?: typeof long) { const f = g ?? short; return f(42); } run(long);`,
			choice + `function run(g?: typeof long | typeof short) { const f = g ?? short; return f(42); } run(bad);`,
			100093, "42);",
		},
		{
			"06-fallback-supplied",
			choice + `function run(g?: typeof long) { const f = g ?? short; return f(42); } run(long);`,
			choice + `function run(g?: typeof long) { const f = g ?? short; return f(42); } run(bad);`,
			2345, "bad);",
		},
		{
			"06-fallback-reassigned",
			choice + `function run(g: { readonly f?: typeof long }) { const { f = short } = g; return f(42); } run({ f: long });`,
			choice + `function run(g: { readonly f?: typeof long }) { let { f = short } = g; f = bad; return f(42); } run({});`,
			100093, "42);",
		},
		{
			"06-fallback-generic",
			choice + `function run<T>(a: T, g?: { readonly f?: (a: T) => string }) { const { f = () => "ok" } = g ?? {}; return f(a); } run(42);`,
			choice + `function run<T>(a: T, g?: { readonly f?: (a: T) => string }) { const { f = bad } = g ?? {}; return f(a); } run(42);`,
			100093, "a);",
		},
		{
			"06-spread-shorthand",
			spreadCallback + `use({ ...options, f });`,
			spreadCallback + `use({ f, ...options });`,
			2322, "f, ...options",
		},
		{
			"06-spread-default",
			spreadCode + `function run(a?: Filter) { return render({ toCode: () => ({ runtime: "ok" }), ...a }); }`,
			spreadCode + `function run(a?: { readonly toCode?: () => { runtime: string } }) {
  return render({ toCode: () => ({ runtime: "ok" }), ...a });
}
run({ toCode: (tail = "ok") => ({ runtime: tail.toUpperCase() }) });`,
			2322, "toCode: ()",
		},
		{
			"06-spread-merged",
			spreadCallback + `function run(a?: Options) { return use({ ...a, f: () => "ok" }); } run(options);`,
			spreadCallback + `function run(a?: Options) { return use({ f: (n: number) => "ok", ...a }); } run(options);`,
			2322, "f: (n:",
		},
		{
			"06-spread-call",
			spreadCallback + `({ ...options, f: (n: number) => "ok" }).f(42);`,
			spreadCallback + `({ f: (n: number) => "ok", ...options }).f(42);`,
			100093, "42);",
		},
		{
			"06-spread-optional-call",
			spreadCallback + `function run(a?: { readonly f?: typeof f | undefined }) { return ({ ...a, f: (n: number) => "ok" }).f?.(42); } run(options);`,
			spreadCallback + `function run(a?: { readonly f?: typeof f | undefined }) { return ({ f: (n: number) => "ok", ...a }).f?.(42); } run(options);`,
			100093, "42);",
		},
		{
			"06-spread-generic",
			spreadCallback + `({ ...options, f: <T>(n: T) => "ok" }).f(42);`,
			spreadCallback + `({ f: <T>(n: T) => "ok", ...options }).f(42);`,
			100093, "42);",
		},
		{
			"06-spread-conditional",
			spreadCallback + `const cb = options.f ? ({ ...options, f: (n: number) => "ok" }).f : (n: number) => "ok"; cb(42);`,
			spreadCallback + `const cb = options.f ? ({ f: (n: number) => "ok", ...options }).f : (n: number) => "ok"; cb(42);`,
			100093, "42);",
		},
		{
			"06-spread-computed",
			spreadCallback + `function run(key: string) { return use({ [key]: bad, f: () => "ok" }); } run("f");`,
			spreadCallback + `function run(key: string) { return use({ f: () => "ok", [key]: bad }); } run("f");`,
			2322, "f: ()",
		},
		{
			"06-spread-computed-call",
			spreadCallback + `function run(key: string) { return ({ [key]: bad, f: (n: number) => "ok" }).f(42); } run("f");`,
			spreadCallback + `function run(key: string) { return ({ f: (n: number) => "ok", [key]: bad }).f(42); } run("f");`,
			2322, "[key]: bad",
		},
		{
			"06-spread-hidden",
			spreadCallback + `const serve = (o: { readonly f: (n: number) => string; readonly join?: () => string }) => o.join?.() ?? o.f(42);
serve({ ...options, f, join: () => "ok" });`,
			spreadCallback + `const serve = (o: { readonly f: (n: number) => string; readonly join?: () => string }) => o.join?.() ?? o.f(42);
function run(a: Options) { return serve({ ...a, f }); }
const hidden = { f: bad, join: 42 }; run(hidden);`,
			2345, "{ ...a, f }",
		},
		{
			"06-spread-receiver",
			spreadCallback + `const obj = { name: "ok", match() { return this.name.toUpperCase(); } }; use({ ...options, f: () => obj.match() });`,
			spreadCallback + `const obj = { name: "ok", match() { return this.name.toUpperCase(); } }; use({ ...options, f: obj.match });`,
			2322, "f: obj.match",
		},
		{
			"06-accum-forward",
			accum + `function run(f: (s: number, x: number) => string) { return step((s, x) => f(s, x)); } run(suffix);`,
			accum + `function run(f: (s: number, x: number) => string) { return step(f); } run(suffix);`,
			2345, "f);",
		},
		{
			"06-accum-parameter",
			accum + `function run(f: typeof pair) { return step((s, x) => f(s, x)); } run(suffix);`,
			accum + `function run(f: typeof pair) { return step(f); } run(suffix);`,
			2345, "f);",
		},
		{
			"06-accum-local",
			accum + `const f = pair; step(f);`,
			accum + `let f = pair; f = suffix; step(f);`,
			2345, "f);",
		},
		{
			"06-accum-property",
			accum + `const obj = { f: pair }; obj.f = suffix; step((s, x) => obj.f(s, x));`,
			accum + `const obj = { f: pair }; obj.f = suffix; step(obj.f);`,
			2345, "obj.f);",
		},
		{
			"06-accum-result",
			accum + `const make = (): typeof pair => (s, x) => suffix(s, x); step(make());`,
			accum + `const make = (): typeof pair => suffix; step(make());`,
			2345, "make());",
		},
		{
			"06-accum-generic",
			accum + `function run<F extends typeof pair>(f: F) { return step((s, x) => f(s, x)); } run(suffix);`,
			accum + `function run<F extends typeof pair>(f: F) { return step(f); } run(suffix);`,
			2345, "f);",
		},
		{
			"06-accum-constraint",
			constrainedStep + `const f: typeof pair = suffix; run((s, x, i) => f(s, x));`,
			constrainedStep + `const f: typeof pair = suffix; run(f);`,
			2344, "run(f)",
		},
		{
			"06-accum-escape",
			constrainedStep + `run(pair);`,
			accum + `function make<F extends (s: number, x: number, i: number) => string>(f: F) {
  return (g: F) => g(1, 2, 3);
}
make(pair)(suffix);`,
			2344, "make(pair)",
		},
		{
			"06-accum-factory",
			accum + `const get: () => { f: (s: number, x: number, i: number) => string } = () => ({ f: pair }); step(get().f);`,
			accum + `const original = () => ({ f: pair });
const fake: typeof original = () => ({ f: suffix });
const get: () => { f: (s: number, x: number, i: number) => string } = fake; step(get().f);`,
			2322, "get:",
		},
		{
			"06-accum-recursive",
			`function walk(i: number) { if (i) return [0].forEach(walk); } walk(1);`,
			`function walk(i: number): void { if (i) return [0].forEach(child); }
const child: typeof walk = (i, suffix = "ok") => { suffix.toUpperCase(); }; walk(1);`,
			2345, "child);",
		},
		{
			"06-accum-recursive-result",
			`function walk(i: number) { if (i) return use(walk); return "ok"; }
function use(f: (i: number, x: number) => string): string { return f(0, 1).toUpperCase(); } walk(1);`,
			`function walk(i: number) { if (i) return use(walk); return 42; }
function use(f: (i: number, x: number) => string): string { return f(0, 1).toUpperCase(); } walk(1);`,
			2345, "walk);",
		},
		{
			"06-accum-shorthand",
			accum + `const f = pair; const get: () => { f: (s: number, x: number, i: number) => string } = () => ({ f }); step(get().f);`,
			accum + `const f: typeof pair = suffix; const get: () => { f: (s: number, x: number, i: number) => string } = () => ({ f }); step(get().f);`,
			2322, "f });",
		},
		{
			"06-accum-specialization",
			constrainedStep + `const f = run<typeof stepArg>; function stepArg(s: number, x: number, i: number) { return pair(s, x); } f(stepArg);`,
			constrainedStep + `const f = run<typeof pair>; f(suffix);`,
			2344, "typeof pair>",
		},
		{
			"06-accum-nested",
			accum + `function use(f: (cb: typeof pair) => string) { return f(suffix); } use(cb => step((s, x) => cb(s, x)));`,
			accum + `function use(f: (cb: typeof pair) => string) { return f(suffix); } use(step);`,
			2345, "step);",
		},
		{
			"06-accum-iterator",
			fold + `function read<A>(xs: Chunk<A>) { return fold<A, Chunk<A>>(xs); }`,
			fold + `function read<A>(xs: Chunk<A>) { return fold(xs); }`,
			2344, "fold(xs)",
		},
		{
			"06-accum-rebind",
			iterableView + `const cursor = it[Symbol.iterator].call(it); ` + readEvent,
			iterableView + `const cursor = it[Symbol.iterator].call(other); ` + readEvent,
			100093, "other);",
		},
		{
			"06-accum-reflect",
			iterableView + `const apply = Reflect.apply; const cursor = apply(it[Symbol.iterator], it, []); ` + readEvent,
			iterableView + `const apply = Reflect.apply; const cursor = apply(it[Symbol.iterator], other, []); ` + readEvent,
			100093, "other, []",
		},
		{
			"06-accum-move",
			iterableView + `const copy = { ...other, [Symbol.iterator]: () => it[Symbol.iterator]() }; const cursor = copy[Symbol.iterator](); ` + readEvent,
			iterableView + `const copy = { ...other, [Symbol.iterator]: it[Symbol.iterator] }; const cursor = copy[Symbol.iterator](); ` + readEvent,
			100093, "it[Symbol.iterator] }",
		},
		{
			"06-accum-store",
			iterableView + `const f = it[Symbol.iterator]; const copy = { ...other, read: f.bind(it) }; const cursor = copy.read(); ` + readEvent,
			iterableView + `const f = it[Symbol.iterator]; const copy = { ...other, read: f }; const cursor = copy.read(); ` + readEvent,
			100093, "f }",
		},
		{
			"06-accum-explicit",
			iterableView + `const f: ` + eventMethod + ` = () => it[Symbol.iterator](); const cursor = f.call(other); ` + readEvent,
			iterableView + `const f: ` + eventMethod + ` = it[Symbol.iterator]; const cursor = f.call(other); ` + readEvent,
			100093, "it[Symbol.iterator];",
		},
		{
			"06-accum-return",
			iterableView + `function take(): ` + eventMethod + ` { return it[Symbol.iterator].bind(it); } const cursor = take().call(other); ` + readEvent,
			iterableView + `function take(): ` + eventMethod + ` { return it[Symbol.iterator]; } const cursor = take().call(other); ` + readEvent,
			100093, "it[Symbol.iterator];",
		},
		{
			"06-accum-argument",
			iterableView + `function take(f: ` + eventMethod + `) { return f.call(other); } const cursor = take(() => it[Symbol.iterator]()); ` + readEvent,
			iterableView + `function take(f: ` + eventMethod + `) { return f.call(other); } const cursor = take(it[Symbol.iterator]); ` + readEvent,
			100093, "it[Symbol.iterator]);",
		},
		{
			"06-accum-default",
			iterableView + `function take(f: ` + eventMethod + ` = () => it[Symbol.iterator]()) { return f.call(other); } const cursor = take(); ` + readEvent,
			iterableView + `function take(f: ` + eventMethod + ` = it[Symbol.iterator]) { return f.call(other); } const cursor = take(); ` + readEvent,
			100093, "it[Symbol.iterator])",
		},
		{
			"06-accum-non-null",
			iterableView + `const f = it[Symbol.iterator].bind(it); function take(g: ` + eventMethod + `) { return g.call(other); } const cursor = take(f!); ` + readEvent,
			iterableView + `const f = it[Symbol.iterator]; function take(g: ` + eventMethod + `) { return g.call(other); } const cursor = take(f!); ` + readEvent,
			100093, "f!);",
		},
		{
			"06-accum-choice",
			iterableView + `const copy = { ...other, read: true ? () => it[Symbol.iterator]() : () => other[Symbol.iterator]() }; const cursor = copy.read(); ` + readEvent,
			iterableView + `const copy = { ...other, read: true ? it[Symbol.iterator] : () => other[Symbol.iterator]() }; const cursor = copy.read(); ` + readEvent,
			100093, "it[Symbol.iterator] :",
		},
		{
			"06-accum-alias",
			iterableView + `const f = it[Symbol.iterator]; const g = f; const cursor = g.call(it); ` + readEvent,
			iterableView + `function id<T>(x: T) { return x; } const o = { ...other, read: id(it[Symbol.iterator]) }; const cursor = o.read(); ` + readEvent,
			100093, "it[Symbol.iterator])",
		},
		{
			"06-accum-export",
			iterableView + `export const get = it[Symbol.iterator].bind(it);`,
			iterableView + `export const get = it[Symbol.iterator];`,
			100093, "it[Symbol.iterator];",
		},
		{
			"06-accum-export-alias",
			iterableView + `const f = it[Symbol.iterator].bind(it); export { f as get };`,
			iterableView + `const f = it[Symbol.iterator]; export { f as get };`,
			100093, "f as get",
		},
		{
			"06-accum-export-default",
			iterableView + `const f = it[Symbol.iterator].bind(it); export default f;`,
			iterableView + `const f = it[Symbol.iterator]; export default f;`,
			100093, "f;",
		},
		{
			"06-filter-boolean",
			`function join(lines: (string | false | undefined)[]) { return lines.filter(Boolean).join("\n"); }`,
			`function join(lines: string[], Boolean: BooleanConstructor) {
  lines.filter(globalThis.Boolean);
  return lines.filter(Boolean);
}`,
			2345, "Boolean);",
		},
		{
			"06-map-number",
			`const octets: number[] = "127.0.0.1".split(".").map(Number);`,
			`function parse(Number: NumberConstructor) { return ["1", "2"].map(Number); }`,
			2345, "Number);",
		},
		{
			"06-map-conversion-alias",
			`const convert = String; const labels: string[] = [1, 2].map(convert);`,
			`function labels(convert: StringConstructor) {
  const real = String;
  [1, 2].map(real);
  return [1, 2].map(convert);
}`,
			2345, "convert);",
		},
		{
			"06-conversion-replacement",
			`function parse(Number: NumberConstructor) { Number = globalThis.Number; return Number("1"); }`,
			`function replace(fake: NumberConstructor) { Number = fake; }`,
			100093, "Number = fake",
		},
		{
			"06-conversion-global-view",
			`const env: { readonly Number: NumberConstructor } = globalThis;
const convert: (s: string) => number = Number; ["1"].map(convert);`,
			`function replace(fake: NumberConstructor) {
  const env: { Number: NumberConstructor } = globalThis;
  env.Number = fake;
  return ["1"].map(Number);
}`,
			2322, "env:",
		},
		{
			"06-conversion-global-declaration",
			`function label(value: number) { var String = (n: number) => n.toFixed(); return String(value); }`,
			`declare const replacement: NumberConstructor;
var Number: NumberConstructor = replacement; ["1"].map(Number);`,
			100093, "Number: NumberConstructor",
		},
		{
			"06-conversion-global-index",
			`function parse(k: "Number" | "String") { return globalThis[k]("1"); }`,
			`function replace(k: "Number" | "String", replacement: NumberConstructor & StringConstructor) {
  globalThis[k] = replacement;
}`,
			100093, "globalThis[k]",
		},
		{
			"06-conversion-generic-index",
			`var first = 0, second = 0;
function set<K extends "first" | "second">(k: K, v: (typeof globalThis)[K]) {
  globalThis[k] = v;
}`,
			`function replace<K extends "Number" | "String">(k: K, v: (typeof globalThis)[K]) {
  const env = globalThis;
  env[k] = v;
}`,
			100093, "env[k]",
		},
		{
			"06-conversion-callback-variable",
			`const convert: (s: string, i: number) => number = Number;
const octets: number[] = ["127", "0", "0", "1"].map(convert);`,
			`function parse(Number: NumberConstructor) {
  const convert: (s: string, i: number) => number = Number;
  return convert("127", 0);
}`,
			2322, "convert:",
		},
		{
			"06-map-partial-alias",
			addBoth + `const partial: (b: number) => (a: number) => number = add;
const result = [1, 2].map(b => partial(b));`,
			addBoth + `const partial: (b: number) => (a: number) => number = add;
const result = [1, 2].map(partial);`,
			2345, "partial);",
		},
		{
			"06-map-annotated-callback",
			`const label: (n: number) => string = n => n.toFixed();
const show = label; [1, 2].map(show);`,
			`const label: (n: number) => string = (n, suffix = "") => n + suffix.toUpperCase();
const show = label; [1, 2].map(show);`,
			2345, "show);",
		},
		{
			"06-filter-constant",
			`type Lazy<A> = () => A;
const constant = <A>(value: A): Lazy<A> => () => value;
const yes: Lazy<boolean> = constant(true); [1, 2].filter(yes);`,
			`type Lazy<A> = () => A;
const constant = <A>(value: A): Lazy<A> => (text = "") => text.trim() ? value : value;
const yes: Lazy<boolean> = constant(true); [1, 2].filter(yes);`,
			2345, "yes);",
		},
		{
			"06-optional-callback",
			`function use(fn?: (n: number) => string) { return fn?.(1); }
const empty: () => string = () => ""; use(empty);`,
			`function use(fn?: (n: number) => string) { return fn?.(1); }
const empty: () => string = (text = "") => text.trim(); use(empty);`,
			2345, "empty);",
		},
		{
			"06-callback-property",
			`function use(opts: { step: (n: number) => string }) { return opts.step(1); }
const empty: () => string = () => ""; use({ step: empty });`,
			`function use(opts: { step: (n: number) => string }) { return opts.step(1); }
const empty: () => string = (text = "") => text.trim(); use({ step: empty });`,
			2322, "step: empty",
		},
		{
			"06-callback-property-alias",
			`function use(opts: { readonly step: (n: number) => string }) { return opts.step(1); }
const empty: () => string = () => ""; use({ step: empty });`,
			`function use(opts: { readonly step: (n: number) => string }) { return opts.step(1); }
const empty: () => string = () => "";
const opts = { step: empty };
opts.step = (text = "") => text.trim();
use(opts);`,
			2345, "opts);",
		},
		{
			"06-default-constructor",
			`class Service {}
function create<T>(ctor: new (...args: unknown[]) => T) { return new ctor("extra"); }
create(Service);`,
			`class Base { constructor() { if (arguments.length) throw new Error("unexpected argument"); } }
class Service extends Base {}
function create<T>(ctor: new (...args: unknown[]) => T) { return new ctor("extra"); }
create(Service);`,
			2345, "Service);",
		},
		{
			"06-dual-dispatch",
			dual + `const add = dual(2, (a: number, b: number) => a + b); add(1, 2).toFixed();`,
			dual + `const add = dual(() => false, (a: number, b: number) => a + b); add(1, 2).toFixed();`,
			100093, "() => false",
		},
		{
			"06-dual-rest",
			dual + `const count = dual(2, (a: number, b: number) => a + b); count(1, 2).toFixed();`,
			dual + `const count = dual(2, (a: number, ...xs: number[]) => a + xs.length); count(1).toFixed();`,
			100093, "2,",
		},
		{
			"06-callable-intersection",
			`declare function combine<X extends (...args: any[]) => any, Y extends (...args: any[]) => any>(x: X, y: Y): X & Y;
const both = combine<(s: string) => string, (n: number) => number>(s => s, n => n);
both("abc").toUpperCase(); both(1).toFixed();`,
			`declare function combine<X extends (...args: any[]) => any, Y extends (...args: any[]) => any>(x: X, y: Y): X & Y;
const both = combine<(s: string) => string, (n: number) => number>(s => s, n => n);
both(1).toUpperCase();`,
			2339, "toUpperCase",
		},
		{
			"06-dual-receiver",
			dual + `function plus(this: void, a: number, b: number) { return a + b; }
const add = dual<(b: number) => (a: number) => number, (a: number, b: number) => number>(2, plus);
add(1)(2).toFixed();`,
			dual + `function plus(this: { n: number }, a: number, b: number) { return this.n + a + b; }
const add = dual<(b: number) => (a: number) => number, (a: number, b: number) => number>(2, plus);
add(1)(2).toFixed();`,
			2345, "plus);",
		},
		{
			"06-dual-explicit",
			dual + `const plus = (a: number, b: number) => a + b;
const add = dual<(b: number) => (a: number) => number, typeof plus>(2, plus);
const n: number = add(1)(2);`,
			dual + `const plus = (a: number, b: number) => a + b;
const add = dual<(b: number) => (a: string) => number, typeof plus>(2, plus);
add(1)("x").toFixed();`,
			100093, "(b: number)",
		},
		{
			"06-dual-generic-result",
			dual + `const repeat: { (n: number): <A>(a: A) => A; <A>(a: A, n: number): A }
  = dual(2, <A>(a: A, n: number) => a);
const twice = repeat(2); twice(1).toFixed(); twice("a").toUpperCase();`,
			dual + `const repeat: { (n: number): <A>(a: A) => string; <A>(a: A, n: number): A }
  = dual(2, <A>(a: A, n: number) => a);
repeat(2)(1).toUpperCase();`,
			2322, "repeat:",
		},
		{
			"06-dual-independent",
			dual + `const pair: {
  <B>(b: B): <A>(a: A) => readonly [A, B];
  <A, B>(a: A, b: B): readonly [A, B];
} = dual(2, <A, B>(a: A, b: B) => [a, b] as const);
const p: readonly [number, string] = pair("s")(1);`,
			dual + `const pair: {
  <B>(b: B): <A>(a: A) => readonly [B, A];
  <A, B>(a: A, b: B): readonly [A, B];
} = dual(2, <A, B>(a: A, b: B) => [a, b] as const);
pair("s")(1)[0].toUpperCase();`,
			2322, "pair:",
		},
		{
			"06-dual-constraint",
			dual + `const id: {
  <A extends { n: number }>(value: A): (s: string) => A;
  <A extends { n: number }>(s: string, value: A): A;
} = dual(2, <A extends { n: number }>(s: string, value: A) => { value.n.toFixed(); return value; });
id({ n: 1 })("ok");`,
			dual + `const id: {
  <A>(value: A): (s: string) => A;
  <A>(s: string, value: A): A;
} = dual(2, <A extends { n: number }>(s: string, value: A) => { value.n.toFixed(); return value; });
id("bad")("oops");`,
			2322, "id:",
		},
		{
			"06-dual-alias",
			dual + makeBy + `const copy: {
  <X>(f: (i: number) => X): (n: number) => X;
  <X>(n: number, f: (i: number) => X): X;
} = makeBy;
copy(n => n)(1).toFixed();`,
			dual + makeBy + `const copy: {
  <X>(f: (i: number) => X): (n: number) => string;
  <X>(n: number, f: (i: number) => X): X;
} = makeBy;
copy(n => n)(1).toUpperCase();`,
			2322, "copy:",
		},
		{
			"06-dual-forward-key",
			give + `give(1, "key", false)[0].toFixed();`,
			give + `give(1, 42, false);`,
			2769, "42,",
		},
		{
			"06-dual-forward-result",
			give + `give("ok", "key", 1)[1].toFixed();`,
			give + `give(1, "key", false)[1].toFixed();`,
			2339, "toFixed",
		},
		{
			"06-dual-forward-service",
			invoke + `invoke(1, (n: number) => n.toFixed(), 3).toUpperCase();`,
			invoke + `invoke(1, (n: number) => n.toFixed(), "wrong");`,
			2769, `"wrong"`,
		},
		{
			"06-dual-forward-capture",
			provide + `function bind(key: string) { return dual(2, (self, impl) => put(self, key, impl)); }
bind("key")(1, "ok")[1].toUpperCase();`,
			provide + `function bind(key: string) {
  arguments[0] = 42;
  return dual(2, (self, impl) => put(self, arguments[0], impl));
}`,
			2345, "arguments[0],",
		},
		{
			"06-dual-forward-apply",
			give + `function call(args: [number, string, boolean]) { return give.apply(undefined, args); }`,
			provide + `function call() {
  return dual(3, (self, key, impl) => put(self, key, impl)).apply(undefined, arguments as any);
}`,
			2345, "arguments as any",
		},
		{
			"06-dual-forward-arity",
			provide + `const bound = dual(2, (self, impl) => put(self, "key", impl));`,
			provide + `const wrong = dual(2, (self, key, impl) => put(self, key, impl));`,
			2769, "2,",
		},
		{
			"06-dual-generator-result",
			wrappedRead + `read("key")(1).result.toFixed();`,
			strings.Replace(wrappedRead, "=> Job<T, E>", "=> Job<string, E>", 1) + `read("key")(1).result.toUpperCase();`,
			2322, "read:",
		},
		{
			"06-dual-generator-yield",
			wrappedRead + `read(1, "key").error.toUpperCase();`,
			strings.Replace(wrappedRead, "key: E): Job<T, E>", "key: E): Job<T, never>", 1),
			2322, "read:",
		},
		{
			"06-dual-generator-tuple",
			wrappedPair + `const run = dual(2, pair); run(1, "key").result.toFixed();`,
			wrappedPair + `const run = dual(2, pair); run("key", 1);`,
			2769, `"key", 1)`,
		},
		{
			"06-dual-generator-receiver",
			wrappedPair + `const run = dual(2, pair);`,
			generatorWrapper + `declare function bind<S, Y, A, Args extends Array<any>>(
  body: (this: S, ...args: Args) => Generator<Y, A, never>
): (this: S, ...args: Args) => Job<A, Y>;
const run = dual(2, bind(function*(this: { n: number }, x: number, y: number) { return this.n + x + y; }));`,
			100093, "2, bind",
		},
		{
			"06-dual-generator-optional",
			wrappedPair + `const run = dual(2, pair); run(1, "key").error.toUpperCase();`,
			strings.Replace(wrappedPair, "key: string", "key?: string", 1) + `const run = dual(2, pair);`,
			100093, "2, pair",
		},
		{
			"06-dual-generator-specialization",
			wrappedRead + `const f = read<number, void>; f(3, undefined).result.toFixed();`,
			wrappedRead + `const f = read<number, void>; f(3).result.toFixed();`,
			2554, "f(3)",
		},
		{
			"06-dual-generator-returned-signature",
			wrappedRead + `function bind<E>(): (n: number, e: E) => Job<number, E> { return read; }
bind<void>()(3, undefined).result.toFixed();`,
			wrappedRead + `function bind<E>(): (n: number, e: E) => Job<number, E> { return read; }
bind<void>()(3).result.toFixed();`,
			2554, "bind<void>()(3)",
		},
		{
			"06-dual-generator-void-alias",
			wrappedRead + `type Input<T> = keyof T extends never ? void : T;
declare function build<T>(): (input: Input<T>) => T;
const empty = build<{}>(); empty();
const f = read<number, void>;
const short = (n: number) => f(n, undefined); short(3).result.toFixed();`,
			wrappedRead + `const f = read<number, void>;
const short: (n: number) => Job<number, void> = f; short(3).result.toFixed();`,
			2322, "short:",
		},
		{
			"06-dual-generator-rest",
			wrappedPair + `const run = dual(2, pair); run(1, "key");`,
			strings.Replace(wrappedPair, "key: string", "key: string, ...xs: number[]", 1) + `const run = dual(2, pair);`,
			100093, "2, pair",
		},
		{
			"06-dual-generator-independent",
			wrappedHead + `head(1)<string, number>({ values: ["x"], done: 0 }).result.toUpperCase();`,
			strings.Replace(wrappedHead, "self: Source<A, D>", "self: Source<D, D>", 1) +
				`head(1)<string, number>({ values: [1], done: 0 }).result.toUpperCase();`,
			2322, "head:",
		},
		{
			"06-dual-generator-environment",
			wrappedSize + `const n: 3 = size(3)({ env: "live" }).result;`,
			strings.Replace(wrappedSize, "yield self.env", "yield opaque", 1),
			2322, "size:",
		},
		{
			"06-dual-generator-transform",
			wrappedTransform + `const total: number = run(1, "key");`,
			strings.Replace(wrappedTransform, "key.length", "key", 1) + `const total: number = run(1, "key");`,
			2322, "total:",
		},
		{
			"06-dual-filter-or-fail",
			filterOrFail + `const a: Client<number | string, boolean> = filterOrFail(ok, r => r.status.toFixed())(client);
const b: Client<number | string, boolean> = filterOrFail(client, check, r => r.status.toFixed());`,
			strings.Replace(filterOrFail, "=> Client<E | X, R>;", "=> Client<string, R>;", 1) +
				`filterOrFail(ok, r => r.status)(client).error.toUpperCase();`,
			2322, "filterOrFail:",
		},
		{
			"06-dual-filter-or-else",
			filterOrElse + `const a: Client<number, boolean> = filterOrElse(check, () => client)(client);
const b: Client<number, boolean> = filterOrElse(client, ok, () => client);`,
			strings.Replace(filterOrElse, "Remaining<B>, X, Y>): Client<E | X, R | Y>", "Remaining<B>, X, Y>): Client<E | X, string>", 1) +
				`filterOrElse(client, ok, () => client).env.toUpperCase();`,
			2322, "filterOrElse:",
		},
		{
			"06-dual-guard-forwarding",
			filterOrElse + `filterOrElse(ok, () => client)(client);`,
			strings.Replace(filterOrElse, "recover(f, other)", "recover(check, other)", 1),
			2322, "filterOrElse:",
		},
		{
			"06-dual-guard-complement",
			filterOrElse + `filterOrElse(ok, r => ({ error: r.missing.toUpperCase(), env: true }))(client);`,
			strings.Replace(filterOrElse, "\n  <B extends Reply, X, Y>(f: Guard<B>, other: Recover<Remaining<B>,", "\n  <B extends Reply, X, Y>(f: Guard<B>, other: Recover<B,", 1) +
				`filterOrElse(ok, r => ({ error: r.body.toUpperCase(), env: true }))(client);`,
			2322, "filterOrElse:",
		},
		{
			"06-dual-context",
			dual + `const implies: { (b: boolean): (a: boolean) => boolean; (a: boolean, b: boolean): boolean }
  = dual(2, (a, b) => a ? b : true);
const ok: boolean = implies(false)(true);`,
			dual + `const implies: { (b: boolean): (a: boolean) => boolean; (a: boolean, b: boolean): boolean }
  = dual(2, (a, b) => { a.toFixed(); return b; });`,
			2339, "toFixed",
		},
		{
			"06-callable-bound",
			preserve + `const s: string = format(42);`,
			preserve + `format("bad");`,
			2345, `"bad"`,
		},
		{
			"06-callable-invoke",
			`function keep<F extends (...args: any[]) => any>(f: F) { return f; } keep((s: string) => s.length)("ok");`,
			`function run<F extends (...args: any[]) => any>(f: F) { f(); } run((s: string) => s.length);`,
			2345, "f();",
		},
		{
			"06-callable-escape",
			`function run<F extends () => unknown>(f: F) { const g: () => unknown = f; g(); } run(() => 1);`,
			`function run<F extends (...args: any[]) => any>(f: F) { const g: () => unknown = f; g(); }
run((s: string) => s.length);`,
			2322, "g:",
		},
		{
			"06-callable-unknown",
			`function run<F extends (...args: unknown[]) => unknown>(f: F) { f(1); } run(x => typeof x);`,
			`function run<F extends (...args: unknown[]) => unknown>(f: F) { f(1); } run((s: string) => s.toUpperCase());`,
			2345, "(s: string)",
		},
		{
			"06-callable-empty-rest",
			`const f: (...args: never[]) => unknown = () => 1; f();`,
			`function run<F extends (...args: any[]) => any>(f: F) { const g: (...args: never[]) => unknown = f; g(); }
run((s: string) => s.length);`,
			2322, "g:",
		},
		{
			"06-arity",
			`const f: (x?: string) => void = () => {}; f();`,
			`const f: (x?: string) => void = (x: string) => { x.toUpperCase(); }; f();`,
			2322, "f:",
		},
		{
			"06-method",
			`const wide = { run(x: "a" | "b") {} }; const narrow: { run(x: "a"): void } = wide;`,
			`const narrow = { run(x: "a") {} }; const wide: { run(x: "a" | "b"): void } = narrow; wide.run("b");`,
			2322, "wide:",
		},
		{
			"06-receiver-producer",
			animals + `interface Dogs { produce(): Dog }
interface Animals { produce(): Animal }
const dogs: Dogs = { produce(): Dog { if (this !== dogs) this.produce().bark(); return new Dog(); } };
const wide: Animals = dogs; wide.produce();`,
			animals + `interface Dogs { produce(): Dog }
interface Animals { produce(): Animal }
const dogs: Dogs = { produce(): Dog { if (this !== dogs) this.produce().bark(); return new Dog(); } };
const wide: Animals = dogs; wide.produce.call({ produce: () => new Animal() });`,
			100093,
			"{ produce: () => new Animal() })",
		},
		{
			"06-receiver-factory",
			factory + `const wide: Factory<Animal> = dogs; wide.produce();`,
			factory + `const wide: Factory<Animal> = dogs; wide.produce.call(other);`,
			100093,
			"other)",
		},
		{
			"06-iterator-union",
			jobs + `function read(x: Job<Animal> | Job<Dog>) { return x[Symbol.iterator](); } read(dogs);`,
			jobs + `function read(x: Job<Animal> | Job<Dog>) { return x[Symbol.iterator].call(other); } read(dogs);`,
			100093,
			"other)",
		},
		{
			"06-iterator-key",
			routes + `function read(x: A | B) { return x["run"](); } read(new A()); read(new B());`,
			routes + `function read(k: boolean) { const a = new A(); const x = k ? new B() : { run: a.run, id: 1 }; return x["run"](); } read(false);`,
			2684, `x["run"]()`,
		},
		{
			"06-iterator-factory",
			makeJob + `const wide: Job<Animal> = dogs; wide[Symbol.iterator]();`,
			makeJob + `const wide: Job<Animal> = dogs; wide[Symbol.iterator].call(other);`,
			100093,
			"other)",
		},
		{
			"06-iterator-thunk",
			makeJob + `const wide: Job<Job<Animal>> = lazy(() => dogs);
const step = wide[Symbol.iterator]().next(); if (step.done) step.value[Symbol.iterator]();`,
			makeJob + `const wide: Job<Job<Animal>> = lazy(() => dogs);
const step = wide[Symbol.iterator]().next(); if (step.done) step.value[Symbol.iterator].call(other);`,
			100093,
			"other)",
		},
		{
			"06-iterator-cursor",
			jobCursor + `const wide: Job<Animal> = { [Symbol.iterator]: source[Symbol.iterator].bind(source) };
wide[Symbol.iterator]().next();`,
			jobCursor + `const wide: Job<Animal> = { [Symbol.iterator]: source[Symbol.iterator].bind(source) };
wide[Symbol.iterator]().next.call(other[Symbol.iterator]());`,
			100093,
			"other[Symbol.iterator]())",
		},
		{
			"06-iterator-item",
			yielding + `const wide: Job<Animal> = { [Symbol.iterator]: () => source[Symbol.iterator]() };
const step = wide[Symbol.iterator]().next(); if (!step.done) step.value[Symbol.iterator]();`,
			yielding + `const wide: Job<Animal> = { [Symbol.iterator]: () => source[Symbol.iterator]() };
const step = wide[Symbol.iterator]().next(); if (!step.done) step.value[Symbol.iterator].call(other);`,
			100093,
			"other)",
		},
		{
			"06-iterator-generator",
			consumeJob + `run(function*() { yield* source; });`,
			consumeJobMove + `run(function*() { yield* source; });`,
			100093,
			"other)",
		},
		{
			"06-yield-trace",
			yielding + `function trace(job: Job<Animal>) { job[Symbol.iterator](); }
function run<T extends Job<Animal>>(f: () => Generator<T, void, never>) {
  const step = f().next(); if (!step.done) trace(step.value);
}
run(function*() { yield* source; });`,
			yielding + `function trace(job: Job<Animal>) { job[Symbol.iterator].call(other); }
function run<T extends Job<Animal>>(f: () => Generator<T, void, never>) {
  const step = f().next(); if (!step.done) trace(step.value);
}
run(function*() { yield* source; });`,
			100093,
			"other)",
		},
		{
			"06-yield-deferred",
			yielding + `function wrap<T extends Job<Animal>>(f: () => Generator<T, void, never>) {
  return () => { const step = f().next(); if (!step.done) step.value[Symbol.iterator](); };
}
wrap(function*() { yield* source; })();`,
			yielding + `function wrap<T extends Job<Animal>>(f: () => Generator<T, void, never>) {
  return () => { const step = f().next(); if (!step.done) step.value[Symbol.iterator].call(other); };
}
wrap(function*() { yield* source; })();`,
			100093,
			"other)",
		},
		{
			"06-exit-trace",
			success + `function run<T extends Success<Job<Animal>>>(f: () => Generator<T, void, never>) {
  const state = f().next();
  if (!state.done) state.value.value[Symbol.iterator]();
}
run(function*() { yield exit; });`,
			success + `function run<T extends Success<Job<Animal>>>(f: () => Generator<T, void, never>) {
  const state = f().next();
  if (!state.done) state.value.value[Symbol.iterator].call(other);
}
run(function*() { yield exit; });`,
			100093,
			"other)",
		},
		{
			"06-exit-resume",
			resume + `function* run(): Steps<Dog> { yield* wide(); } consume(run());`,
			resumeMove + `function* run(): Steps<Dog> { yield* wide(); } consume(run());`,
			100093,
			"other)",
		},
		{
			"06-exit-branch",
			resume + `function* run(flag: boolean): Steps<Dog> { yield* (flag ? wide() : []); } consume(run(true));`,
			resumeMove + `function* run(flag: boolean): Steps<Dog> { yield* (flag ? wide() : []); } consume(run(true));`,
			100093,
			"other)",
		},
		{
			"06-exit-cursor",
			resume + `function* idle(): Generator<never, void, unknown> {}
function* run(flag: boolean): Steps<Dog> {
  yield* { [Symbol.iterator]() { return flag ? wide() : idle(); } };
} consume(run(true));`,
			resumeMove + `function* idle(): Generator<never, void, unknown> {}
function* run(flag: boolean): Steps<Dog> {
  yield* { [Symbol.iterator]() { return flag ? wide() : idle(); } };
} consume(run(true));`,
			100093,
			"other)",
		},
		{
			"06-exit-async",
			asyncResume + `async function* step(): Steps<Animal> { const job = yield exit; job[Symbol.iterator](); }
async function* run(): Steps<Dog> { yield* step(); }`,
			asyncResume + `async function* step(): Steps<Animal> { const job = yield exit; job[Symbol.iterator].call(other); }
async function* run(): Steps<Dog> { yield* step(); }`,
			100093,
			"other)",
		},
		{
			"06-exit-inferred",
			resume + `function* run(flag: boolean) { yield* (flag ? wide() : precise()); } consume(run(true));`,
			resumeMove + `function* run(flag: boolean) { yield* (flag ? wide() : precise()); } consume(run(true));`,
			100093,
			"other)",
		},
		{
			"06-exit-cursors",
			resume + `function* run(flag: boolean): Steps<Dog> {
  yield* { [Symbol.iterator]() { return flag ? wide() : precise(); } };
} consume(run(true));`,
			resumeMove + `function* run(flag: boolean): Steps<Dog> {
  yield* { [Symbol.iterator]() { return flag ? wide() : precise(); } };
} consume(run(true));`,
			100093,
			"other)",
		},
		{
			"06-exit-optional",
			asyncResume + `async function* step(): Steps<Animal> { const job = yield exit; job[Symbol.iterator](); }
function* idle() {}
const xs: { [Symbol.asyncIterator]?: () => Steps<Animal>; [Symbol.iterator]: typeof idle } =
  { [Symbol.asyncIterator]: step, [Symbol.iterator]: idle };
async function* run(): Steps<Dog> { yield* xs; }`,
			asyncResume + `async function* step(): Steps<Animal> { const job = yield exit; job[Symbol.iterator].call(other); }
function* idle() {}
const xs: { [Symbol.asyncIterator]?: () => Steps<Animal>; [Symbol.iterator]: typeof idle } =
  { [Symbol.asyncIterator]: step, [Symbol.iterator]: idle };
async function* run(): Steps<Dog> { yield* xs; }`,
			100093,
			"other)",
		},
		{
			"06-precise-direct",
			single + `function gen<A, B>(f: () => Steps<A, B>) {
  return run(f(), job => { job[Symbol.iterator]().next(); });
}
gen(function*() { return yield* succeed(1); }).toFixed();`,
			numeric + `it.next(); const end = it.next("bad"); if (end.done) end.value.toFixed();`,
			2345, `"bad"`,
		},
		{
			"06-precise-self",
			single + `function gen<S, A, B>(self: S, f: (this: S) => Steps<A, B>) {
  return run(f.call(self), job => { job[Symbol.iterator]().next(); });
}
const n = gen({ a: 1, b: 2 }, function*() { return (yield* succeed(this.a)) + this.b; });
if (n !== 3) throw Error();`,
			numeric + `it.next(); const end = it.next(); if (end.done) end.value.toFixed();`,
			2345, "it.next(); if (end.done)",
		},
		{
			"06-precise-deferred",
			single + `function wrap<Q, A, B>(f: (request: Q) => Steps<A, B>) {
  return (request: Q) => run(f(request), job => { job[Symbol.iterator]().next(); });
}
const cancel = wrap(function*(_request: string) { return yield* succeed<void>(undefined); });
if (cancel("id") !== undefined) throw Error();`,
			numeric + `const alias = it; const step = alias.next();
if (!step.done) { const end = it.next(); if (end.done) end.value.toFixed(); }`,
			2345, "it.next(); if (end.done)",
		},
		{
			"06-precise-trace",
			jobs + single + `const it = succeed(dogs)[Symbol.iterator]();
run(it, job => { job.value[Symbol.iterator](); });`,
			jobs + single + `const it = succeed(dogs)[Symbol.iterator]();
run(it, (job: Success<Job<Animal>>) => { job.value[Symbol.iterator](); });`,
			2345,
			"(job: Success<Job<Animal>>)",
		},
		{
			"06-precise-literal",
			jobs + `function send(...args: [] | [Job<Animal>]) {
  if (args.length) args[0][Symbol.iterator]();
}
send(dogs);`,
			jobs + `function send(...args: [] | [Job<Animal>]) {
  if (args.length) args[0][Symbol.iterator].call(other);
}
send(dogs);`,
			100093,
			"other)",
		},
		{
			"06-precise-void",
			single + `const it = succeed<void>(undefined)[Symbol.iterator](); it.next(); it.next(undefined);`,
			animals + `function write(...args: [] | [[Animal]]) { if (args.length) args[0][0] = new Animal(); }
const held: [Dog] = [new Dog()]; write(held); held[0].bark();`,
			2345, "held);",
		},
		{
			"06-precise-branch",
			numeric + `function start(flag: boolean) {
  if (flag) it.next(); else it.next();
  const end = it.next(1); if (end.done) end.value.toFixed();
} start(true);`,
			numeric + `function start(flag: boolean) {
  if (flag) it.next();
  const end = it["next"](); if (end.done) end.value.toFixed();
} start(true);`,
			2345, `it["next"]()`,
		},
		{
			"06-precise-loop",
			loopInput + `for (let i = 0; i < 2; i++) { const it = count(); it.next(); }`,
			loopInput + `const it = count(); for (let i = 0; i < 2; i++) it.next();`,
			2345, "it.next()",
		},
		{
			"06-precise-async",
			`async function* count(): AsyncGenerator<number, void, number> { const n = yield 1; n.toFixed(); }
export async function consume() { const it = count(); await it.next(); await it.next(1); }`,
			`async function* count(): AsyncGenerator<number, void, number> { const n = yield 1; n.toFixed(); }
export async function consume() { const it = count(); await it.next(); await it.next(); }`,
			2345, "it.next(); }",
		},
		{
			"06-precise-saved",
			loopInput + `let it = count(); const saved = it; it = count(); saved.next(); it.next();`,
			loopInput + `let it = count(); it.next(); const saved = it; it = count(); saved.next();`,
			2345, "saved.next();",
		},
		{
			"06-precise-union",
			loopInput + `function* empty(): Generator<number, void, unknown> {}
function start(flag: boolean) { const it = flag ? count() : empty(); it.next(); it.next(1); }
start(true);`,
			loopInput + `function* empty(): Generator<number, void, unknown> {}
function start(flag: boolean) { const it = flag ? count() : empty(); it.next(); it.next(); }
start(true);`,
			2345, "it.next(); }",
		},
		{
			"06-precise-spread",
			loopInput + `function start(...args: [number]) { const it = count(); it.next(); it.next(...args); }
start(1);`,
			loopInput + `function start(...args: [] | [number]) { const it = count(); it.next(); it.next(...args); }
start();`,
			2345, "it.next(...args)",
		},
		{
			"06-precise-capture",
			loopInput + `const it = count(); function* later() { it.next(); }
later(); it.next();`,
			loopInput + `const it = count(); function start() { it.next(); }
start(); it.next();`,
			2345, "it.next();",
		},
		{
			"06-precise-parameter",
			loopInput + `const start = (x: Generator<number, void, number>) => x.next();
const it = count(); it.next(); start(count());`,
			loopInput + `const start = (x: Generator<number, void, number>) => x.next();
const it = count(); it.next(); start(it);`,
			2345, "start(it)",
		},
		{
			"06-sequence-payload",
			heterogeneous + `const end = it.next(resume); if (!end.done || end.value !== "20ERROR") throw Error();`,
			heterogeneous + `const stale = 20; it.next(() => stale);`,
			2345, "() => stale",
		},
		{
			"06-sequence-receiver",
			jobs + sequence + `function* both() {
  yield* perform(succeed(20)); const job = yield* perform(succeed(dogs)); job[Symbol.iterator]();
}
const it = both(); it.next(); it.next(resume); it.next(resume);`,
			jobs + sequence + `function* both() {
  yield* perform(succeed(20)); const job = yield* perform(succeed(dogs)); job[Symbol.iterator].call(other);
}
const it = both(); it.next(); it.next(resume); it.next(resume);`,
			100093,
			"other)",
		},
		{
			"06-sequence-inferred",
			mixed + `const it = both(); it.next(); it.next("first"); it.next("ERROR");`,
			mixed + `const it = both(); it.next(); it.next("first"); it.next(20);`,
			2345, "20);",
		},
		{
			"06-sequence-reversed",
			mixedSteps + `function* both() { (yield* text()).toUpperCase(); yield* loose(); }
const it = both(); it.next(); it.next("ERROR");`,
			mixedSteps + `function* both() { (yield* text()).toUpperCase(); yield* loose(); }
const it = both(); it.next(); it.next();`,
			2345, "it.next();",
		},
		{
			"06-sequence-declared",
			mixedSteps + `function* both(): Generator<number | string, void, string> {
  yield* loose(); (yield* text()).toUpperCase();
}
const it = both(); it.next(); it.next("first"); it.next("ERROR");`,
			mixedSteps + `function* both(): IterableIterator<number | string> {
  yield* loose(); (yield* text()).toUpperCase();
}
const it = both(); it.next(); it.next("first"); it.next(20);`,
			2766, "text()).toUpperCase",
		},
		{
			"06-sequence-transfer",
			mixedSteps + `const it: Generator<string, string, string> = text();
it.next(); const end = it.next("ERROR"); if (end.done) end.value.toUpperCase();`,
			mixedSteps + `function* both() { (yield* text()).toUpperCase(); }
const it: Generator<string> = both(); it.next(); it.next(20);`,
			2322, "it: Generator<string>",
		},
		{
			"06-sequence-async",
			mixedSteps + `async function* both() { yield* loose(); (yield* text()).toUpperCase(); }
export async function consume() { const it = both(); await it.next(); await it.next("first"); await it.next("ERROR"); }`,
			mixedSteps + `async function* both() { yield* loose(); (yield* text()).toUpperCase(); }
export async function consume() { const it = both(); await it.next(); await it.next("first"); await it.next(20); }`,
			2345, "20);",
		},
		{
			"06-scope-callback",
			scopeTest + `test(() => pure);`,
			scopeTestMove + `test(() => pure);`,
			100093,
			"scoped); }",
		},
		{
			"06-scope-constraint",
			scopeJobs + `function test<J extends Job<Scope>>(body: () => J) { body()[Symbol.iterator](); }
test(() => pure);`,
			scopeJobs + `function test<J extends Job<Scope>>(body: () => J) { body()[Symbol.iterator].call(scoped); }
test(() => pure);`,
			100093,
			"scoped); }",
		},
		{
			"06-scope-default",
			scopeInvoke + `invoke(() => pure, pure); invoke(() => scoped, scoped);`,
			scopeInvoke + `invoke(() => pure, scoped);`,
			2379, "scoped);",
		},
		{
			"06-scope-saved",
			scopeJobs + `pure[Symbol.iterator].call(pure);`,
			scopeJobs + `const method = pure[Symbol.iterator]; method.call(scoped);`,
			100093,
			"scoped);",
		},
		{
			"06-scope-method",
			scopeJobs + `const method: Job<Scope>[typeof Symbol.iterator] = scoped[Symbol.iterator];`,
			scopeJobs + `const method: Job<Scope>[typeof Symbol.iterator] = pure[Symbol.iterator];`,
			2322,
			"method: Job<Scope>",
		},
		{
			"06-scope-copy",
			scopeJobs + `const copy: Job<Scope> = { service: { close() {} }, [Symbol.iterator]: () => scoped[Symbol.iterator]() };
copy[Symbol.iterator]();`,
			scopeJobs + `const copy: Job<Scope> = { service: { close() {} }, [Symbol.iterator]: pure[Symbol.iterator] };
copy[Symbol.iterator]();`,
			2418,
			"[Symbol.iterator]: pure",
		},
		{
			"06-registry-context",
			registryOf + `const { register } = of({ register: event => pure });
register("write")[Symbol.iterator]();`,
			registryOf + `const { register } = of({ register: event => pure });
register("write")[Symbol.iterator].call(scoped);`,
			100093,
			"scoped);",
		},
		{
			"06-registry-generic",
			scopeRegistry + `const impl: Registry<never> = { register: event => pure };
const registry: Registry<Scope> = impl;
registry.register("write")[Symbol.iterator]();`,
			scopeRegistry + `const impl: Registry<never> = { register: event => pure };
const registry: Registry<Scope> = impl;
registry.register("write")[Symbol.iterator].call(scoped);`,
			100093,
			"scoped);",
		},
		{
			"06-registry-indexed",
			scopeRegistry + `const impl = { register: (event: string) => pure };
const register: Registry<Scope>["register"] = impl.register;
register("write")[Symbol.iterator]();`,
			scopeRegistry + `const impl = { register: (event: string) => pure };
const register: Registry<Scope>["register"] = impl.register;
register("write")[Symbol.iterator].call(scoped);`,
			100093,
			"scoped);",
		},
		{
			"06-registry-spread",
			scopeJobs + `const register = (event: string) => scoped;
register("write")[Symbol.iterator]();`,
			scopeJobs + `const register = (event: string) => ({ ...pure, service: { close() {} } });
register("write")[Symbol.iterator]();`,
			100093,
			"...pure",
		},
		{
			"06-registry-narrow",
			scopeRegistry + `const register: Registry<never>["register"] = event => pure;
run(register("write"));`,
			scopeRegistry + `const register: Registry<never>["register"] = event => scoped;
run(register("write"));`,
			2375, "scoped;",
		},
		{
			"06-pool-constraint",
			poolJob + `function gen<J extends Job<unknown, Scope>, B>(body: () => Generator<J, B, never>) {
  const step = body().next();
  if (!step.done) step.value[Symbol.iterator]().next();
}
gen(function*() { return (yield* acquire).state.open; });`,
			poolJob + `function gen<J extends Job<unknown, Scope>, B>(body: () => Generator<J, B, never>) {
  const step = body().next();
  if (!step.done) step.value[Symbol.iterator].call(other).next();
}
gen(function*() { return (yield* acquire).state.open; });`,
			100093,
			"other)",
		},
		{
			"06-pool-transfer",
			poolJob + `const it: Generator<Job<unknown, Scope>, Pool, unknown> = (function*() { return yield* acquire; })();
const step = it.next(); if (!step.done) step.value[Symbol.iterator]().next();`,
			poolJob + `const it: Generator<Job<unknown, Scope>, Pool, unknown> = (function*() { return yield* acquire; })();
const step = it.next(); if (!step.done) step.value[Symbol.iterator].call(other).next();`,
			100093,
			"other)",
		},
		{
			"06-pool-trace",
			watchPool + `function observe(job: Job<unknown, Scope>) { job[Symbol.iterator]().next(); }
watch(acquire, observe);`,
			watchPool + `function observe(job: Job<unknown, Scope>) { job[Symbol.iterator].call(other).next(); }
watch(acquire, observe);`,
			100093,
			"other)",
		},
		{
			"06-pool-map",
			mapPool + `const result: Job<boolean, Scope> = map(acquire, pool => pool.state.open);
if (result.service !== scope || !result.value) throw Error("closed");`,
			mapPool + `run(map(acquire, pool => pool.state.open));`,
			2379, "map(acquire,",
		},
		{
			"06-cleanup-map",
			release + `release(() => { return remove; });`,
			releaseMove + `release(() => { return remove; });`,
			100093,
			"other)",
		},
		{
			"06-cleanup-constraint",
			cleanup + `function release<A extends Job<unknown, Scope>>(f: (a: void, ok: boolean) => A) { f(undefined, true)[Symbol.iterator]().next(); }
release(() => remove);`,
			cleanup + `function release<A extends Job<unknown, Scope>>(f: (a: void, ok: boolean) => A) { f(undefined, true)[Symbol.iterator].call(other).next(); }
release(() => remove);`,
			100093,
			"other)",
		},
		{
			"06-cleanup-saved",
			cleanup + `remove[Symbol.iterator].call(remove).next();`,
			cleanup + `const iter = remove[Symbol.iterator]; iter.call(other).next();`,
			100093,
			"other).next()",
		},
		{
			"06-cleanup-return",
			cleanup + `const saved: () => Job<unknown, Scope> = () => remove;
saved()[Symbol.iterator]().next();`,
			cleanup + `const saved: () => Job<unknown, Scope> = () => remove;
saved()[Symbol.iterator].call(other).next();`,
			100093,
			"other)",
		},
		{
			"06-cleanup-observer",
			cleanup + `function observe(job: Job<unknown, Scope>) { job[Symbol.iterator]().next(); }
observe(remove);`,
			cleanup + `function observe(job: Job<unknown, Scope>) { job[Symbol.iterator].call(other).next(); }
observe(remove);`,
			100093,
			"other)",
		},
		{
			"06-void-value",
			finish + `const detached: () => void = () => undefined;
const val: void = detached(); finish(val);`,
			finish + `const detached: () => void = () => 42;
const val: void = detached(); finish(val);`,
			2322, "42;",
		},
		{
			"06-void-method",
			finish + `const obj: { run(): void } = { run() { return undefined; } }; finish(obj.run());`,
			finish + `const obj: { run(): void } = { run() { return 42; } }; finish(obj.run());`,
			2322, "run() { return 42;",
		},
		{
			"06-void-override",
			finish + `abstract class Base { abstract work(): void; go() { finish(this.work()); } }
class Child extends Base { work() { return undefined; } } new Child().go();`,
			finish + `abstract class Base { abstract work(): void; go() { finish(this.work()); } }
class Child extends Base { work() { return 42; } } new Child().go();`,
			2415, "Child extends",
		},
		{
			"06-void-overload",
			finish + `function work(): () => void; function work() { return () => undefined; } finish(work()());`,
			finish + `function work(): () => void; function work() { return () => 42; } finish(work()());`,
			100077, "return () => 42",
		},
		{
			"06-void-receiver",
			finish + `function work(this: void) { if (this === undefined) finish(this); }
const f: (this: number) => void = work; f.call(42);`,
			finish + `function work(this: void) { finish(this); }
const f: (this: number) => void = work; f.call(42);`,
			2345, "this);",
		},
		{
			"06-void-generic",
			finish + `function use<F extends () => void>(fn: F) { finish(fn()); } use(() => undefined);`,
			finish + `function use<F extends () => void>(fn: F) { finish(fn()); } use(() => 42);`,
			2344, "use(() => 42)",
		},
		{
			"06-void-higher",
			observeVoid + `const pass: (fn: () => undefined) => void = use; pass(() => undefined);`,
			observeVoid + `const pass: (fn: () => number) => void = use; pass(() => 42);`,
			2322, "pass:",
		},
		{
			"06-void-union",
			finish + `function choose(b: boolean) { return b ? () => {} : () => undefined; } finish(choose(false)());`,
			finish + `function choose(b: boolean) { return b ? () => {} : () => 42; } finish(choose(false)());`,
			2345, "choose(false)()",
		},
		{
			"06-void-discard",
			finish + `function invoke(work: () => void) { work(); } invoke(() => 42);`,
			finish + `function invoke(work: () => void) { finish(work()); } invoke(() => 42);`,
			2322, "42);",
		},
		{
			"06-void-captured",
			finish + `function invoke(work: () => void) { work(); return () => { work(); }; } invoke(() => 42)();`,
			finish + `function invoke(work: () => void) { work(); return () => finish(work()); } invoke(() => 42)();`,
			2322, "42)();",
		},
		{
			"06-void-default",
			finish + `function invoke(work: () => void, x = work()) { work(); finish(x); } invoke(() => undefined);`,
			finish + `function invoke(work: () => void, x = work()) { work(); finish(x); } invoke(() => 42);`,
			2322, "42);",
		},
		{
			"06-discard-structural",
			`function run(work: () => void) { work(); }
run(() => Promise.resolve(42));`,
			`class Step extends Promise<number> { done: true = true; value = 42; }
function next(): IteratorResult<string, number> { return new Step((_, reject) => reject(42)); }
function run(work: () => void) { work(); }
run(() => next());`,
			2322, "next());",
		},
		{
			"06-discard-unknown",
			`function run(work: () => void) { work(); }
const work = () => 42; run(work);`,
			`function run(work: () => void) { work(); }
const work: () => unknown = () => Promise.reject(42); run(work);`,
			2345, "work);",
		},
		{
			"06-discard-brand",
			`function run(work: () => void) { work(); }
function submit(step: number & { readonly tag: "N" }) { run(() => step); }`,
			`function run(work: () => void) { work(); }
function submit(step: number & Promise<string>) { run(() => step); }`,
			2322, "step);",
		},
		{
			"06-void-reuse",
			observeVoid + `const work = () => undefined; function ignore(f: () => void) { f(); } ignore(work); use(work);`,
			observeVoid + `const work = () => 42; function ignore(f: () => void) { f(); } ignore(work); use(work);`,
			2345, "work);",
		},
		{
			"06-void-unknown",
			finish + `function run(f: (a: () => void) => void) { let v = 0; f(() => { v = 42; }); } run(cb => finish(cb()));`,
			finish + `function run(f: (a: () => void) => void) { let v = 0; f(() => v = 42); } run(cb => finish(cb()));`,
			2322, "v = 42",
		},
		{
			"07-iterable-set",
			sparseEvents + `for (const s of new Set<string | undefined>(events)) s?.toUpperCase();`,
			sparseEvents + `for (const s of new Set(events)) s.toUpperCase();`,
			2345, "events))",
		},
		{
			"07-iterable-frozen",
			`const events = Object.freeze(["a"]); for (const s of new Set(events)) s.toUpperCase();`,
			`const events = Object.freeze(new Array<string>(1)); for (const s of new Set(events)) s.toUpperCase();`,
			2345, "events))",
		},
		{
			"07-iterable-literal",
			`for (const s of new Set(["a"])) s.toUpperCase();`,
			sparseEvents + `for (const s of new Set([...events])) s.toUpperCase();`,
			2345, "[...events]",
		},
		{
			"07-iterable-alias",
			`const rows = [{ key: "a" }];
for (const row of new Set<{ readonly key: string | number } | undefined>(rows)) row?.key.toString();`,
			`const rows = [{ key: "a" }];
for (const row of new Set<{ key: string | number } | undefined>(rows)) if (row) row.key = 1;
for (const row of rows) if (row) row.key.toUpperCase();`,
			2345, "rows))",
		},
		{
			"07-iterable-view",
			sparseEvents + `const it: Iterable<string | undefined, undefined, unknown> = events;
for (const s of it) s?.toUpperCase();`,
			sparseEvents + `const it: Iterable<string, undefined, unknown> = events;
for (const s of it) s.toUpperCase();`,
			2322, "it: Iterable",
		},
		{
			"07-iterable-structural",
			sparseEvents + `const it: { [Symbol.iterator](): ArrayIterator<string | undefined> } = events;
for (const s of it) s?.toUpperCase();`,
			sparseEvents + `const it: { [Symbol.iterator](): ArrayIterator<string> } = events;
for (const s of it) s.toUpperCase();`,
			2322, "it: {",
		},
		{
			"07-iterable-generic",
			sparseEvents + `function read<T extends readonly string[]>(xs: T) { for (const s of xs) s?.toUpperCase(); } read(events);`,
			sparseEvents + `function read<T extends readonly string[]>(xs: T) { for (const s of xs) s.toUpperCase(); } read(events);`,
			18048, "s.toUpperCase",
		},
		{
			"07-iterable-constraint",
			sparseEvents + `function read<T extends Iterable<string | undefined, undefined, unknown>>(xs: T) {
  for (const s of xs) s?.toUpperCase();
} read(events);`,
			sparseEvents + `function read<T extends Iterable<string, undefined, unknown>>(xs: T) {
  for (const s of xs) s.toUpperCase();
} read(events);`,
			2344, "read(events)",
		},
		{
			"07-iterable-delegate",
			sparseEvents + `function* read() { yield* events; } for (const s of read()) s?.toUpperCase();`,
			sparseEvents + `function* read() { yield* events; } for (const s of read()) s.toUpperCase();`,
			18048, "s.toUpperCase",
		},
		{
			"07-iterable-branch",
			sparseEvents + `function* read(b: boolean): Generator<string | undefined> { yield* (b ? [] : events); }
for (const s of read(false)) s?.toUpperCase();`,
			sparseEvents + `function* read(b: boolean): Generator<string> { yield* (b ? [] : events); }
for (const s of read(false)) s.toUpperCase();`,
			2322, "(b ?",
		},
		{
			"07-iterable-call",
			sparseEvents + `const iter = events[Symbol.iterator]; for (const s of iter.call(events)) s?.toUpperCase();`,
			sparseEvents + `const iter = events[Symbol.iterator]; for (const s of iter.call(events)) s.toUpperCase();`,
			18048, "s.toUpperCase",
		},
		{
			"07-iterable-resume",
			`function* words(): Generator<string, void, string> { (yield "a").toUpperCase(); }
const it = words(); it.next(); it.next("b");`,
			`function* words(): Generator<string, void, string> { (yield "a").toUpperCase(); }
new Set(words());`,
			2345, "words());",
		},
		{
			"07-iterable-generator",
			`function* nums() { yield 1; } function sum(xs: Iterable<number>) { let s = 0; for (const x of xs) s += x; return s; }
sum(nums()); export const a: AsyncIterable<number> = (async function* () { yield 1; })();`,
			`function* g(): Generator<number, string> { yield 1; return "d"; }
export const it: Iterator<number, string> = g();`,
			2322, "it: Iterator",
		},
		{
			"07-iterable-async",
			sparseEvents + `export async function consume() { async function* read() { yield* events; } for await (const s of read()) s?.toUpperCase(); }`,
			sparseEvents + `export async function consume() { async function* read() { yield* events; } for await (const s of read()) s.toUpperCase(); }`,
			18048, "s.toUpperCase",
		},
		{
			"07-iterable-callback",
			sparseEvents + `const f: (this: readonly string[]) => ArrayIterator<string | undefined> = events.values;
for (const s of f.call(events)) s?.toUpperCase();`,
			sparseEvents + `const f: (this: readonly string[]) => ArrayIterator<string> = events.values;
for (const s of f.call(events)) s.toUpperCase();`,
			2322, "f: (this:",
		},
		{
			"07-iterable-entries",
			sparseEvents + `const f = events.entries; for (const [, s] of f.call(events)) s?.toUpperCase();`,
			sparseEvents + `const it: { entries(): ArrayIterator<[number, string]> } = events;
for (const [, s] of it.entries()) s.toUpperCase();`,
			2322, "it: {",
		},
		{
			"07-iterable-rebind",
			sparseEvents + `const f = events.values; for (const s of f.apply(events, [])) s?.toUpperCase();`,
			sparseEvents + `const f = events.values; for (const s of f.apply([42], [])) s?.toUpperCase();`,
			2322, "42",
		},
		{
			"07-iterable-detach",
			sparseEvents + `const f = events.values.bind(events); for (const s of f()) s?.toUpperCase();`,
			sparseEvents + `const f = events.values; for (const s of f()) s?.toUpperCase();`,
			2684, "f())",
		},
		{
			"07-iterable-union",
			sparseEvents + `function read(xs: readonly string[] | readonly number[]) { for (const s of xs.values()) s?.toString(); } read(events);`,
			sparseEvents + `function read(xs: readonly string[] | readonly number[]) { for (const s of xs.values()) s.toString(); } read(events);`,
			18048, "s.toString",
		},
		{
			"07-iterable-itercall",
			sparseEvents + `const it: Iterable<string | undefined, undefined, unknown> = events;
const f = it[Symbol.iterator]; const r = f.call(it).next(); if (!r.done) r.value?.toUpperCase();`,
			sparseEvents + `const it: Iterable<string | undefined, undefined, unknown> = events;
const f = it[Symbol.iterator]; const r = f.call([42]).next(); if (!r.done) r.value?.toUpperCase();`,
			2345, "[42]",
		},
		{
			"07-iterable-optional",
			sparseEvents + `const it: { [Symbol.iterator]?(): ArrayIterator<string | undefined> } = events;
const seq = it[Symbol.iterator]?.(); if (seq) for (const s of seq) s?.toUpperCase();`,
			sparseEvents + `const it: { [Symbol.iterator]?(): ArrayIterator<string> } = events;
const seq = it[Symbol.iterator]?.(); if (seq) for (const s of seq) s.toUpperCase();`,
			2322, "it: {",
		},
		{
			"07-iterable-origin",
			iterableView + `const f = it[Symbol.iterator]; const r = f.apply(it, []); const s = r.next(); if (!s.done) s.value?.toUpperCase();`,
			iterableView + `const f = it[Symbol.iterator]; const r = f.apply(other, []); const s = r.next(); if (!s.done) s.value?.toUpperCase();`,
			100093, "other, []",
		},
		{
			"07-iterable-structural-origin",
			structuralView + `for (const s of it[Symbol.iterator]?.call(it) ?? []) s?.toUpperCase();`,
			structuralView + `const f = it[Symbol.iterator]; if (f) for (const s of f.call(other)) s?.toUpperCase();`,
			100093,
			"other))",
		},
		{
			"07-iterable-field",
			iteratorField + `const it: Events = { [Symbol.iterator]: () => events.values() };
const f = it[Symbol.iterator]; for (const s of f()) s?.toUpperCase();`,
			iteratorField + `const it: Events = events;
const f = it[Symbol.iterator]; for (const s of f()) s?.toUpperCase();`,
			2322, "it: Events",
		},
		{
			"07-iterable-this",
			iteratorThis + `const it: Events = { [Symbol.iterator]: () => events.values() };
const other: Events & { 0: number; length: number } = { 0: 42, length: 1, [Symbol.iterator]() { return ["ok"].values(); } };
const f = it[Symbol.iterator]; if (f) for (const s of f.call(other)) s?.toUpperCase();`,
			iteratorThis + iterableReceivers + `const f = it[Symbol.iterator]; if (f) for (const s of f.call(other)) s?.toUpperCase();`,
			2322, "it: Events",
		},
		{
			"06-yield-delegate",
			yieldBox + `const obj = { [Symbol.iterator]: box[Symbol.iterator].bind(box) };
run(function*() { yield* obj; });`,
			yieldBox + `const obj = { [Symbol.iterator]: box[Symbol.iterator] };
run(function*() { yield* obj; });`,
			2741, "obj;",
		},
		{
			"06-yield-async",
			asyncBox + `const obj = { [Symbol.asyncIterator]: task[Symbol.asyncIterator].bind(task), [Symbol.iterator]: box[Symbol.iterator] };` + asyncConsumer,
			asyncBox + `const obj = { [Symbol.asyncIterator]: task[Symbol.asyncIterator], [Symbol.iterator]: box[Symbol.iterator] };` + asyncConsumer,
			2741, "obj;",
		},
		{
			"06-yield-fallback",
			asyncBox + `const obj = { [Symbol.asyncIterator]: undefined, [Symbol.iterator]: box[Symbol.iterator].bind(box) };` + asyncConsumer,
			asyncBox + `const obj = { [Symbol.asyncIterator]: undefined, [Symbol.iterator]: box[Symbol.iterator] };` + asyncConsumer,
			2741, "obj;",
		},
		{
			"06-yield-spread",
			`class Box { #n = 4; *[Symbol.iterator](this: Box) { yield this.#n; } }
const box = new Box(); const obj = { [Symbol.iterator]: box[Symbol.iterator].bind(box) };
const values = [...obj];`,
			`class Box { #n = 4; *[Symbol.iterator](this: Box) { yield this.#n; } }
const box = new Box(); const obj = { [Symbol.iterator]: box[Symbol.iterator] };
const values = [...obj];`,
			2741, "obj];",
		},
		{
			"06-yield-next",
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: () => driver.next() }; } };
function* g() { yield* obj; } g().next();`,
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: driver.next }; } };
function* g() { yield* obj; } g().next();`,
			2739, "obj;",
		},
		{
			"06-yield-return",
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: () => driver.next(), return: driver.return.bind(driver) }; } };
function* g() { yield* obj; } const gen = g(); gen.next(); gen.return(undefined);`,
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: () => driver.next(), return: driver.return }; } };
function* g() { yield* obj; } const gen = g(); gen.next(); gen.return(undefined);`,
			2739, "obj;",
		},
		{
			"06-yield-throw",
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: () => driver.next(), throw: () => driver.throw() }; } };
function* g() { yield* obj; } const gen = g(); gen.next(); gen.throw(undefined);`,
			yieldDriver + `const obj = { [Symbol.iterator]() { return { next: () => driver.next(), throw: driver.throw }; } };
function* g() { yield* obj; } const gen = g(); gen.next(); gen.throw(undefined);`,
			2739, "obj;",
		},
		{
			"06-iterator-never",
			fallible + `const wide: Task<string> = empty; wide[Symbol.iterator]();`,
			fallible + `const wide: Task<string> = empty; wide[Symbol.iterator].call(failed);`,
			100093,
			"failed);",
		},
		{
			"06-receiver-nested",
			factory + `interface Box<T> { readonly value: Factory<T> }
const narrow: Box<Dog> = { value: dogs };
const wide: Box<Animal> = narrow; wide.value.produce();`,
			factory + `interface Box<T> { readonly value: Factory<T> }
const narrow: Box<Dog> = { value: dogs };
const wide: Box<Animal> = narrow; wide.value.produce.call(other);`,
			100093,
			"other)",
		},
		{
			"06-receiver-sink",
			animals + `interface Sink<T> { take(value: T): void }
const all: Sink<Animal> = { take(a: Animal) { if (this !== all) this.take(new Animal()); } };
const dogs: Sink<Dog> = all;
const other: Sink<Dog> = { take(d: Dog) { d.bark(); } };
dogs.take(new Dog());`,
			animals + `interface Sink<T> { take(value: T): void }
const all: Sink<Animal> = { take(a: Animal) { if (this !== all) this.take(new Animal()); } };
const dogs: Sink<Dog> = all;
const other: Sink<Dog> = { take(d: Dog) { d.bark(); } };
dogs.take.call(other, new Dog());`,
			100093,
			"other, new Dog())",
		},
		{
			"06-receiver-method",
			router + `interface Route extends Named { match(path: string): string }
const routes: Route[] = [{ name: "ok", match: router.match.bind(router) }];`,
			router + `interface Route extends Named { match(path: string): string }
const routes: Route[] = [router];`,
			2322, "router]",
		},
		{
			"06-receiver-explicit",
			`interface Route { name: string; match(p: string): string }
const route: Route = { name: "ok", match(p) { return this.name.toUpperCase() + p; } };
route.match("/");`,
			`interface Route { name: string; match(p: string): string }
const route: Route = { name: "ok", match(this: Route, p) { return this.name.toUpperCase() + p; } };`,
			2322, "match(this: Route",
		},
		{
			"06-receiver-array",
			router + `const routers: Router[] = [{ name: router.name, match: path => router.match(path) }];`,
			router + `const routers: Router[] = [router];
for (const r of routers) { if (r) { const f = r.match; f("/"); } }`,
			2322, "router]",
		},
		{
			"06-receiver-call",
			router + `const f = router.match; f.call(router, "/");`,
			router + `const f = router.match; f("/");`,
			2684, `f("/")`,
		},
		{
			"06-receiver-callback",
			router + `function invoke(f: (this: Named & { id: number }, p: string) => string) {
  return f.call({ name: "hi", id: 1 }, "/");
}
const run: (f: (this: Named, p: string) => string) => string = invoke;
run(match);`,
			router + `function invoke(f: (this: Named, p: string) => string) { return f.call(router, "/"); }
const run: (f: (this: Named & { id: number }, p: string) => string) => string = invoke;
run(function (p) { return this.id.toFixed() + p; });`,
			2322, "run:",
		},
		{
			"06-receiver-inference",
			detached + `detached(bound);`,
			detached + `detached(router);`,
			2344, "detached(router)",
		},
		{
			"06-receiver-specialization",
			detached + `const run = detached<typeof bound>; run(bound);`,
			detached + `const run = detached<Concrete>; run(router);`,
			2344, "Concrete>",
		},
		{
			"06-receiver-constructor",
			detached + `class Call<T extends Router> { constructor(r: T) { const f = r.match; f("/"); } }
new Call(bound);`,
			detached + `class Call<T extends Router> { constructor(r: T) { const f = r.match; f("/"); } }
new Call<Concrete>(router);`,
			2344, "Concrete>",
		},
		{
			"06-receiver-function",
			router + `function call<F extends (s: string) => string>(f: F) { return f("/"); } call(match.bind(router));`,
			router + `function call<F extends (s: string) => string>(f: F) { return f("/"); } call(match);`,
			2344, "call(match)",
		},
		{
			"06-receiver-implicit",
			router + `class Child { name = "hi"; match = (p: string) => this.name + p; }
const r: Router = new Child(); const f = r.match; f("/");`,
			router + `class Child { name = "hi"; match(p: string) { return this.name + p; } }
const r: Router = new Child(); const f = r.match; f("/");`,
			2322, "r: Router",
		},
		{
			"06-receiver-literal",
			`const item = { name: "hi", match() { return () => this.name; } }; item.match()();`,
			`const item = { name: "hi", match() { return () => this.name; } }; const { match } = item; match()();`,
			2684, "match()()",
		},
		{
			"06-receiver-owner",
			`interface Route { name: string; match(): string }
const r: Route = { name: "ok", match() { return this.name; } }; r.match();`,
			`interface Route { name: string; match(): string }
const r: Route = { name: "ok", match() { return this.name; } }; const f = r.match; f();`,
			2684, "f();",
		},
		{
			"06-receiver-overload",
			`class Route { name = "ok"; match(p: string): string; match(p: string) { return this.name + p; } }
const r = new Route(); const f = r.match.bind(r); f("/");`,
			`class Route { name = "ok"; match(p: string): string; match(p: string) { return this.name + p; } }
const r = new Route(); const f = r.match; f("/");`,
			2684, `f("/")`,
		},
		{
			"06-receiver-expression",
			`const r = { name: "ok", match: function () { return this.name; } }; r.match.call(r);`,
			`const r = { name: "ok", match: function () { return this.name; } }; const f = r.match; f();`,
			2684, "f();",
		},
		{
			"06-receiver-union",
			routes + `function use(x: A | B) { return x.run(); } use(new B());`,
			routes + `function use(x: A | B) { const f = x.run; return f(); } use(new B());`,
			2684, "f();",
		},
		{
			"06-receiver-moved",
			routes + `function use(k: boolean) { const a = new A(); const x = k ? new B() : { run: a.run.bind(a), id: 1 }; return x.run(); } use(false);`,
			routes + `function use(k: boolean) { const a = new A(); const x = k ? new B() : { run: a.run, id: 1 }; return x.run(); } use(false);`,
			2684, "x.run()",
		},
		{
			"06-receiver-inherited",
			child + `new B(2).run(n => n.toFixed());`,
			child + `const f = new B(2).run; f(n => n.toFixed());`,
			2684, "f(n =>",
		},
		{
			"06-receiver-argument",
			`function use(f: () => string) { return f(); }
class Base { name = "hi"; match() { return this.name; } } class Child extends Base {}
const r = new Child(); use(() => r.match());`,
			`function use(f: () => string) { return f(); }
class Base { name = "hi"; match() { return this.name; } } class Child extends Base {}
const r = new Child(); use(r.match);`,
			2345, "r.match",
		},
		{
			"06-key",
			`function get<T, K extends keyof T>(b: T, key: K): T[K] { return b[key]; }`,
			`function put<T, K extends keyof T>(b: T, key: K, value: T[K]) { b[key] = value; }
put<{a: string; b: number}, "a" | "b">({a:"", b:0}, "a", 42);`,
			100089, "b[key] = value",
		},
		{
			"06-replace-method",
			`const item = { get() { return 1; } }; const x: number = item.get();`,
			`const item = { get() { return 1; } }; const wide: { get(): string | number } = item;
wide.get = () => "bad"; item.get().toFixed();`,
			100093, "wide.get =",
		},
		{
			"06-generic-write",
			`function update<T extends { value: number }>(b: T) { return { value: b.value + 1 }; }`,
			`function update<T extends { value: number }>(b: T) { b.value = 2; }
const one: { value: 1 } = { value: 1 };
update(one);
const stillOne: 1 = one.value;`,
			100089, "b.value = 2",
		},
		{
			"06-primitive-overload",
			`interface Show<T> {
  <U extends { [P in keyof T]: any }>(properties: Partial<U>, label?: string): void;
  (label?: string): void;
}
declare const show: Show<unknown>;
show("request");`,
			`function replace(value: Partial<{ toString: () => string }>) { value.toString = () => "changed"; }
replace("request");`,
			2345, `"request"`,
		},
		{
			"06-primitive-overload-arguments",
			`declare function show<T>(properties: Partial<{ toString: () => string }>, label?: T): void;
declare function show(label: string): void;
const label: string = "request";
show(label);`,
			`declare function show<T>(properties: Partial<{ toString: () => string }>, label?: T): void;
declare function show(label: string): void;
show("request", 1);`,
			2345, `"request"`,
		},
		{
			"06-primitive-overload-result",
			`declare function show<T>(properties: Partial<T>): void;
declare function show(label: number): void;
show(42);`,
			`declare function show<T>(properties: Partial<T>): number;
declare function show(label: string): void;
show("request").toFixed();`,
			2345, `"request"`,
		},
		{
			"06-overload",
			`function id(x: string): string;
function id(x: number): number;
function id(x: string | number) { return x; }`,
			`function id(x: string): string;
function id(x: number): number;
function id(x: string | number): string | number { return 42; }`,
			100077, "return 42",
		},
		{
			"07-generic",
			`function read<T extends readonly string[]>(xs: T): string { return xs[0] ?? ""; }`,
			`function read<T extends readonly string[]>(xs: T): string { return xs[0]; } read([]).toUpperCase();`,
			2322, "return xs[0]",
		},
		{
			"07-iterate",
			`const xs = new Array<string>(1); for (const x of xs.values()) if (x) x.toUpperCase();`,
			`const xs = new Array<string>(1); for (const x of xs.values()) x.toUpperCase();`,
			18048, "x.toUpperCase",
		},
		{
			"07-destructure",
			`function read(xs: string[]) { const [x = ""] = xs; return x.toUpperCase(); }`,
			`function read(xs: string[]) { const [x] = xs; return x.toUpperCase(); }`,
			18048, "x.toUpperCase",
		},
		{
			"07-dense",
			`function read(text: string, i: number) {
  const xs = Object.freeze(text.split(""));
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { const x: string = xs[i]; }
}`,
			`function read(i: number) {
  const xs = Object.freeze(new Array<string>(1));
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { const x: string = xs[i]; }
}`,
			2322, "x: string",
		},
		{
			"07-nullish",
			`function read(i: number) {
  const xs = Object.freeze(["", undefined]);
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { const x: string | undefined = xs[i]; }
}`,
			`function read(i: number) {
  const xs = Object.freeze(["", undefined]);
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { const x: string = xs[i]; }
}`,
			2322, "x: string",
		},
		{
			"09-stable-index",
			`async function read(i: number) {
  const xs = Object.freeze(["a", "b"]);
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { await 0; const x: string = xs[i]; }
}`,
			`async function read(xs: readonly string[], i: number) {
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) { await 0; const x: string = xs[i]; }
}`,
			2322, "x: string",
		},
		{
			"07-sparse",
			`for (const item of new Array<string>(1)) { if (item) item.toUpperCase(); }`,
			`for (const item of new Array<string>(1)) item.toUpperCase();`,
			18048, "item.toUpperCase",
		},
		{
			"07-negative",
			`const [x] = ["ok"] as const; x.toUpperCase();`,
			`const xs: string[] = ["ok"]; const x: string = xs[-1];`,
			2322, "x: string",
		},
		{
			"07-alias",
			`const pair: [string] = ["ok"]; const xs: readonly string[] = pair;`,
			`const pair: [string] = ["ok"]; const xs: string[] = pair; xs.length = 0;`,
			2322, "xs: string[]",
		},
		{
			"07-tuple-write",
			`const pair: [1] = [1]; const xs: [number] = [pair[0]]; xs[0] = 2;`,
			`const pair: [1] = [1]; const xs: [number] = pair; xs[0] = 2;`,
			2322, "xs:",
		},
		{
			"07-own-group",
			`function add<A, K extends string | symbol>(k: K, a: A) {
  const out: Record<string | symbol, A[]> = {};
  if (Object.hasOwn(out, k)) { out[k].push(a); }
}`,
			`function add<A, K extends string | symbol>(k: K, a: A) {
  const out: Record<string | symbol, A[]> = {};
  if (k in out) { out[k].push(a); }
} add("constructor", 1);`,
			2571, "out[k].push",
		},
		{
			"07-own-alias",
			own + ownSnapshot,
			own + `if (Object.hasOwn(d, k)) { delete alias[k]; return d[k].toUpperCase(); } } read("x");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-recheck",
			own + `delete alias[k]; ` + ownRead,
			own + `if (Object.hasOwn(d, k)) { delete d[k]; return d[k].toUpperCase(); } } read("x");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-receiver",
			own + `if (Object.hasOwn(alias, k)) return d[k].toUpperCase(); } read("x");`,
			own + `const other: Record<string, string> = {}; if (Object.hasOwn(d, k)) return other[k].toUpperCase(); } read("x");`,
			2571, "other[k].toUpperCase",
		},
		{
			"07-own-key",
			own + `return Object.hasOwn(d, k) ? d[k].toUpperCase() : ""; } read("x");`,
			own + `if (Object.hasOwn(d, k)) { k = "toString"; return d[k].toUpperCase(); } } read("x");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-call",
			own + `return Object.hasOwn(d, k) && d[k].toUpperCase(); } read("x");`,
			own + `const drop = () => delete alias[k]; return Object.hasOwn(d, k) && drop() && d[k].toUpperCase(); } read("x");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-getter",
			own + ownSnapshot,
			own + `const f = { get run() { delete alias[k]; return (x: string) => x; } };
if (Object.hasOwn(d, k)) return f.run(d[k].toUpperCase()); } read("x");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-closure",
			own + `if (Object.hasOwn(d, k)) { const s = d[k]; return () => s.toUpperCase(); } } read("x")?.();`,
			own + `if (Object.hasOwn(d, k)) return () => d[k].toUpperCase(); }
const later = read("x"); delete alias.x; later?.();`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-suspend",
			`async function read(k: string) { const d: Record<string, string> = { x: "ok" };
if (Object.hasOwn(d, k)) { const v = d[k]; await 0; return v.toUpperCase(); } }`,
			`async function read(k: string) { const d: Record<string, string> = { x: "ok" }, alias = d;
if (Object.hasOwn(d, k)) { await Promise.resolve().then(() => delete alias[k]); return d[k].toUpperCase(); } }`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-undefined",
			`const d: Record<string, string | undefined> = { x: undefined };
function read(k: string) { if (Object.hasOwn(d, k)) return d[k]?.toUpperCase(); } read("x");`,
			`const d: Record<string, string | undefined> = { x: undefined };
function read(k: string) { if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("x");`,
			2532, "d[k].toUpperCase",
		},
		{
			"07-own-spread",
			own + ownRead,
			`const v = { x: 42 }; const erased: {} = v; const d: Record<string, string> = { ...erased };
function read(k: string) { ` + ownRead,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-shadow",
			own + ownRead,
			own + `const Object = { hasOwn: (o: object, key: string) => true };
if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("toString");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-builtin",
			`const o: { readonly hasOwn: (a: object, b: PropertyKey) => boolean } = Object;`,
			`const o: { hasOwn: (a: object, b: PropertyKey) => boolean } = Object; o.hasOwn = () => true;`,
			2322, "o:",
		},
		{
			"07-own-proto",
			`const d: Record<string, string> = { ["__proto__"]: "ok" };
function read(k: string) { if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("__proto__");`,
			`const d: Record<string, string> = {};
function read(k: string) { if (k in d) return d[k].toUpperCase(); } read("__proto__");`,
			2571, "d[k].toUpperCase",
		},
		{
			"07-own-widen",
			own + ownRead + `const view: Readonly<Record<string, unknown>> = d;`,
			own + ownRead + `const view: Record<string, unknown> = d; view.x = 42; read("x");`,
			2322, "view:",
		},
		{
			"07-own-parameter",
			own + ownRead + `function write(o: Record<string, string>) { o.x = "safe"; } write(d); read("x");`,
			own + ownRead + `function write(o: Record<string, string | undefined>) { o.x = undefined; } write(d); read("x");`,
			2345, "d); read",
		},
		{
			"07-own-nested",
			`type Box<T> = { readonly data: { readonly [key: string]: T } };
const a: Box<string> = { data: { x: "ok" } }; const b: Box<unknown> = a;`,
			own + ownRead + `type Box<T> = { readonly data: Record<string, T> };
const a: Box<string> = { data: d }; const b: Box<unknown> = a; b.data.x = 42; read("x");`,
			2322, "b:",
		},
		{
			"07-own-mapped",
			`type Dict<T> = { readonly [K in string]: T };
const a: Dict<string> = { x: "ok" }; const b: Dict<unknown> = a;`,
			`type Dict<T> = { [K in string]: T };
const d: Dict<string> = { x: "ok" }; const b: Dict<unknown> = d; b.x = 42;
function read(k: string) { ` + ownRead,
			2322, "b:",
		},
		{
			"07-own-out",
			`interface Dict<out T> { readonly [key: string]: T }
const d: Dict<string> = { x: "ok" }; const view: Dict<unknown> = d;`,
			`interface Dict<out T> { [key: string]: T }
const d: Dict<string> = { x: "ok" }; const view: Dict<unknown> = d; view.x = 42;
function read(k: string) { ` + ownRead,
			2636, "out T",
		},
		{
			"07-own-out-mapped",
			`type Dict<out T> = { readonly [K in string]: T };
const d: Dict<string> = { x: "ok" }; const view: Dict<unknown> = d;`,
			`type Dict<out T> = { [K in string]: T };
const d: Dict<string> = { x: "ok" }; const view: Dict<unknown> = d; view.x = 42;
function read(k: string) { ` + ownRead,
			2636, "out T",
		},
		{
			"07-rest-arguments",
			`const it: Iterator<number | undefined> = [1, 2].values(); it.next();
function put(...t: [unknown]) { t[0] = "s"; }
const view: (...t: [number]) => void = put; const mine: [number] = [1]; view(...mine); mine[0].toFixed();`,
			`function put(t: [unknown]) { t[0] = "s"; }
const view: (t: [number]) => void = put; const mine: [number] = [1]; view(mine); mine[0].toFixed();`,
			2322, "view:",
		},
		{
			"07-filter-receiver",
			filter + `const view: Filter<string> = broad; view.annotate();`,
			filter + `const view: Filter<string> = broad; view.annotate.call(text);`,
			100093,
			"text);",
		},
		{
			"07-filter-combine",
			combine + `const view: Check<string> = text; view.and(text);`,
			combine + `const view: Check<string> = broad; view.and(text);`,
			2322, "view:",
		},
		{
			"07-filter-rest",
			checks + `readonly [Check<T>, ...Check<T>[]]` + checkView + `view.checks[0].run("ok");`,
			checks + `[Check<T>, ...Check<T>[]]` + checkView + `view.checks[0] = { run: x => x.toUpperCase() }; broad.checks[0].run(42);`,
			2322, "view:",
		},
		{
			"07-filter-named",
			checks + `readonly [first: Check<T>, ...tail: (Check<T>[])]` + checkView + `view.checks[0].run("ok");`,
			checks + `[first: Check<T>, ...tail: (Check<T>[])]` + checkView + `view.checks[0] = { run: x => x.toUpperCase() }; broad.checks[0].run(42);`,
			2322, "view:",
		},
		{
			"07-filter-flat",
			checks + `readonly [Check<T>, ...[...Array<Check<T>>]]` + checkView + `view.checks[0].run("ok");`,
			checks + `[Check<T>, ...[...Array<Check<T>>]]` + checkView + `view.checks[0] = { run: x => x.toUpperCase() }; broad.checks[0].run(42);`,
			2322, "view:",
		},
		{
			"07-filter-shadow",
			`export {};
type Array<T> = readonly [readonly T[]];
interface Box<T> { readonly data: readonly [...Array<T>] }
const box: Box<string> = { data: [["ok"]] };
const view: Box<unknown> = box; void view.data[0][0];`,
			`export {};
type Array<T> = readonly [T[]];
interface Box<T> { readonly data: readonly [...Array<T>] }
const box: Box<string> = { data: [["ok"]] };
const view: Box<unknown> = box; view.data[0][0] = 42; box.data[0][0]?.toUpperCase();`,
			2322, "view:",
		},
		{
			"07-filter-nested",
			`interface Box<T> { readonly data: readonly [string, ...Array<ReadonlyArray<T>>] }
const box: Box<string> = { data: ["tag", ["ok"]] };
const view: Box<unknown> = box; void view.data[1]?.[0];`,
			`interface Box<T> { readonly data: readonly [string, ...Array<Array<T>>] }
const box: Box<string> = { data: ["tag", ["ok"]] };
const view: Box<unknown> = box; const row = view.data[1]; if (row) row[0] = 42;
box.data[1]?.[0]?.toUpperCase();`,
			2322, "view:",
		},
		{
			"07-filter-array",
			`interface Box<T> { readonly data: ReadonlyArray<T> }` + readArray,
			`interface Box<T> { readonly data: Array<T> }` + writeArray,
			2322, "view:",
		},
		{
			"07-filter-out",
			`interface Box<out T> { readonly data: readonly T[] }` + readArray,
			`interface Box<out T> { readonly data: T[] }` + writeArray,
			2636, "out T",
		},
		{
			"07-filter-poll",
			`interface Queue<out T> { readonly poll: () => ReadonlyArray<T> }
const items = ["ok"];
const queue: Queue<string> = { poll: () => items };
const view: Queue<unknown> = queue; void view.poll()[0];`,
			`interface Queue<out T> { readonly poll: () => Array<T> }
const items = ["ok"];
const queue: Queue<string> = { poll: () => items };
const view: Queue<unknown> = queue; view.poll()[0] = 42; items[0]?.toUpperCase();`,
			2636, "out T",
		},
		{
			"06-parser-alias",
			`interface Tree { parse(): string }
function read(t: Tree, x: string) { return x; }
class Leaf { private more = "ok"; parse() { const self = this; return read(self, this.more); } }`,
			`interface Tree { parse(): string }
function read(t: Tree, x: string) { return t.parse.call({ parse: () => x }); }
class Leaf { private more = "ok"; parse() { const self = this; return read(self, this.more); } }`,
			100093,
			"{ parse: () => x })",
		},
		{
			"06-parser-argument",
			`function read(t: object, xs: readonly unknown[]) { return xs.length; }
class Leaf { private more = ["ok"]; parse() { return read(this, this.more); } }`,
			`function read(t: object, xs: unknown[]) { xs[0] = 42; return xs.length; }
class Leaf { private more = ["ok"]; parse() { return read(this, this.more); } }`,
			2345, "this.more",
		},
		{
			"06-parser-recursive",
			`class Tree { parse(n: number): number { return n > 0 ? this.parse(n - 1) : 0; } }`,
			`class Tree { parse(n: number) { return n > 0 ? this.parse(n - 1) : 0; } }`,
			7023, "parse(",
		},
		{
			"07-index",
			`function first(xs: readonly string[]): string { return xs[0] ?? "empty"; }`,
			`function first(xs: readonly string[]): string { return xs[0]; }
first([]).toUpperCase();`,
			2322, "return xs[0]",
		},
		{
			"07-tuple",
			`const pair: [string, string] = ["a", "b"];
const copy: string[] = [...pair];
copy.pop();
pair[1].toUpperCase();`,
			`const pair: [string, string] = ["a", "b"];
pair.pop();
pair[1].toUpperCase();`,
			100090, "pair.pop()",
		},
		{
			"08-assert",
			`function check(x: unknown): asserts x is string { if (typeof x !== "string") throw "bad"; }`,
			`function check(x: unknown): asserts x is string { if (typeof x === "number") throw "bad"; }`,
			100091, "asserts x",
		},
		{
			"08-exhaustive",
			`function visit(x: "a" | "b") { switch (x) { case "a": return; case "b": return; } }`,
			`function visit(x: "a" | "b") { switch (x) { case "a": return; } }`,
			100083, "x)",
		},
		{
			"08-predicate",
			`function isNumber(x: number | string): x is number { return typeof x === "number"; }`,
			`function isNumber(x: number | string): x is number { return x === 1; }
function label(x: number | string) { if (!isNumber(x)) return x.toUpperCase(); }
label(2);`,
			100091, "x is number",
		},
		{
			"09-capture",
			`function run(value: string | undefined) {
  function clear() { value = undefined; }
  if (value) { const copy = value; clear(); return copy.toUpperCase(); }
}`,
			`function run(value: string | undefined) {
  function clear() { value = undefined; }
  if (value) { clear(); return value.toUpperCase(); }
}`,
			18048, "value.toUpperCase",
		},
		{
			"09-capture-await",
			`async function run(v: number | string, f: (a: () => void) => void) {
  f(() => { v = "bad"; }); await 0;
  if (typeof v === "number") return v.toFixed();
}`,
			`async function run(v: number | string, f: (a: () => void) => void) {
  f(() => { v = "bad"; });
  if (typeof v === "number") { await 0; return v.toFixed(); }
}`,
			2339, "toFixed",
		},
		{
			"09-literal",
			`function flip(b: { v: "a" | "b" }) { b.v = "b"; }
function use(b: { v: "a" | "b" }): "a" {
  if (b.v === "a") { const value = b.v; flip(b); return value; } return "a";
}`,
			`function flip(b: { v: "a" | "b" }) { b.v = "b"; }
function use(b: { v: "a" | "b" }): "a" {
  if (b.v === "a") { flip(b); return b.v; } return "a";
}`,
			100076, "b.v; }",
		},
		{
			"09-operand",
			`function clear(b: {n?: number}) { delete b.n; }
function inc(b: {n?: number}) { if (b.n) { clear(b); return (b.n ?? 0) + 1; } }`,
			`function clear(b: {n?: number}) { delete b.n; }
function inc(b: {n?: number}) { if (b.n) { clear(b); return b.n + 1; } }`,
			100076, "b.n +",
		},
		{
			"09-replaced",
			`function edit(b: { value: string | number }) { b.value = "ok"; }
function use(b: { value: string | number }): string {
  if (typeof b.value === "string") { edit(b); return b.value; } return "";
}`,
			`function edit(b: { value: string | number }) { b.value = 1; }
function use(b: { value: string | number }): string {
  if (typeof b.value === "string") { edit(b); return b.value; } return "";
}`,
			100076, "b.value; }",
		},
		{
			"09-indexed",
			`function run(b: { value?: string }) { const v = b["value"]; if (v) { delete b.value; return v; } }`,
			`function clear(b: { value?: string }) { delete b.value; }
function run(b: { value?: string }): string {
  if (b["value"]) { clear(b); return b["value"]; } return "";
}`,
			100076, `b["value"]; }`,
		},
		{
			"09-predicate",
			`function ok(x: unknown): x is string { return typeof x === "string"; }
class Box { get data(): string | number { return Math.random() ? 1 : "a"; } }
function read(b: Box) { const value = b.data; if (ok(value)) return value.toUpperCase(); }`,
			`function ok(x: unknown): x is string { return typeof x === "string"; }
class Box { get data(): string | number { return Math.random() ? 1 : "a"; } }
function read(b: Box) { if (ok(b.data)) return b.data.toUpperCase(); }`,
			100076, "b.data.toUpperCase",
		},
		{
			"09-nested",
			`type Item = { text?: string; count: number };
function use(b: { inner: Item }) { if (b.inner.text) { const alias = b.inner; alias.count++; b.inner.text.toUpperCase(); } }`,
			`type Item = { text?: string; count: number };
function use(b: { inner: Item }) { if (b.inner.text) { const alias = b.inner; delete alias.text; b.inner.text.toUpperCase(); } }`,
			100076, "b.inner.text.toUpperCase",
		},
		{
			"09-mutation",
			`function clear(b: { text?: string }) { delete b.text; }
function use(b: { text?: string }) { const s = b.text; clear(b); if (s) s.toUpperCase(); }`,
			`function clear(b: { text?: string }) { delete b.text; }
function use(b: { text?: string }) { if (b.text) { clear(b); b.text.toUpperCase(); } }`,
			100076, "b.text.toUpperCase",
		},
		{
			"09-suspension",
			`async function use(b: { text?: string }, pause: () => Promise<void>) {
  const text = b.text;
  if (text) { await pause(); text.toUpperCase(); }
}`,
			`async function use(b: { text?: string }, pause: () => Promise<void>) {
  if (b.text) { await pause(); b.text.toUpperCase(); }
}`,
			100076, "b.text.toUpperCase",
		},
		{
			"11-getter",
			`class Source { get text(): string | undefined { return Math.random() ? "ok" : undefined; } }
function read(s: Source) { const text = s.text; if (text) return text.length; }`,
			`class Source { get text(): string | undefined { return Math.random() ? "ok" : undefined; } }
function read(s: Source) { if (s.text) return s.text.length; }`,
			100076, "s.text.length",
		},
		{
			"11-proxy",
			`const value: unknown = new Proxy({ n: 1 }, { get() { return "bad"; } });`,
			`const value = new Proxy({ n: 1 }, { get() { return "bad"; } }); value.n.toFixed();`,
			18046, "value.n",
		},
		{
			"11-input",
			`const data: unknown = JSON.parse("42");
if (typeof data === "string") data.toUpperCase();`,
			`const data: string = JSON.parse("42");
data.toUpperCase();`,
			2322, `data: string = JSON.parse("42")`,
		},
		{
			"12-conditional",
			`function use(flag: boolean) {
  function read() { return text; }
  const text = "ready"; if (flag) read();
}`,
			`function use(flag: boolean) {
  function read() { return text; }
  if (flag) read(); const text = "late";
}`,
			100080, "read();",
		},
		{
			"12-default",
			`function use(input: string) {
  function read(value: string = text) { return value; }
  read(input); const text = "ready";
}`,
			`function use(input: string | undefined) {
  function read(value: string = text) { return value; }
  read(input); const text = "ready";
}`,
			100080, "read(input)",
		},
		{
			"12-getter",
			`class Item {
  text = "ready"; label = this.read;
  get read(): string { return this.text.toUpperCase(); }
}`,
			`class Item {
  label = this.read; text = "late";
  get read(): string { return this.text.toUpperCase(); }
}`,
			100080, "label = this.read",
		},
		{
			"12-setter",
			`class Item {
  text: string;
  set suffix(value: string) { this.text = this.text.toUpperCase() + value; }
  constructor() { this.text = "ready"; this.suffix = "!"; }
}`,
			`class Item {
  text: string;
  set suffix(value: string) { this.text = this.text.toUpperCase() + value; }
  constructor() { this.suffix = "!"; this.text = "late"; }
}`,
			100080, "this.suffix",
		},
		{
			"12-static-join",
			`declare const flag: boolean;
class Item {
  static text: string;
  static { if (flag) this.text = "a"; else this.text = "b"; }
  static label = this.read();
  static read() { return this.text.toUpperCase(); }
}`,
			`declare const flag: boolean;
class Item {
  static text: string;
  static { if (flag) this.text = "a"; }
  static label = this.read();
  static read() { return this.text.toUpperCase(); }
  static { this.text = "b"; }
}`,
			100080, "static label",
		},
		{
			"12-join",
			`class Item {
  text: string;
  private read() { return this.text.toUpperCase(); }
  constructor(flag: boolean) { if (flag) this.text = "a"; else this.text = "b"; this.read(); }
}`,
			`class Item {
  text: string;
  private read() { return this.text.toUpperCase(); }
  constructor(flag: boolean) { if (flag) this.text = "a"; this.read(); this.text = "b"; }
}`,
			100080, "this.read()",
		},
		{
			"12-merge",
			`interface Item { label: string }
class Item { label = "item"; }
new Item().label.toUpperCase();`,
			`interface Item { label: string }
class Item {}
new Item().label.toUpperCase();`,
			100080, "Item {}",
		},
		{
			"12-leak",
			`declare function register(read: () => string): void;
declare function start(): string;
const read = () => text; const text = start(); register(read);`,
			`declare function register(read: () => string): void;
declare function start(): string;
const read = () => text; register(read); const text = start();`,
			100080, "register(read)",
		},
		{
			"12-override",
			`class Base { start() {} }
class Child extends Base { text = "ok"; start() { this.text.toUpperCase(); } }
new Child().start();`,
			`class Base { constructor() { this.start(); } start() {} }
class Child extends Base { text = "ok"; start() { this.text.toUpperCase(); } }
new Child();`,
			100080, "this.start()",
		},
		{
			"12-large-parser",
			largeParser + `const offset = 1; parse(2);`,
			largeParser + `parse(2); const offset = 1; parse(3);`,
			100080, "parse(2)",
		},
		{
			"12-repeated-helper",
			repeatedHelper + `const offset = 1; run();`,
			repeatedHelper + `run(); const offset = 1; run();`,
			100080, "run();",
		},
		{
			"12-captured-var",
			capturedVar + `var text: string = "ok"; return call(read); }`,
			capturedVar + `const value = call(read); var text: string = "ok"; return value; }`,
			100080, "call(read)",
		},
		{
			"12-conditional-var",
			capturedVar + `var text: string; if (flag) text = "ok"; else text = "no"; return call(read); }`,
			capturedVar + `if (flag) var text: string = "ok"; return call(read); }`,
			100080, "call(read)",
		},
		{
			"12-resumed-call",
			resumedCall + `var text: string = "ok"; return call(read); }`,
			resumedCall + `const value = call(read); var text: string = "ok"; return value; }`,
			100080, "call(read)",
		},
		{
			"12-initialization",
			`function read() { return text; }
const text = "ready";
read();`,
			`function read() { return text; }
read();
const text = "ready";`,
			100080, "read();",
		},
		{
			"12-indirect-binding",
			`function read(): string { return text; } const [[text]] = [["ready"]]; read();`,
			`function read(): string { return text; } read(); const [[text]] = [["ready"]];`,
			100080, "read();",
		},
		{
			"12-indirect-supplied",
			`function read(x: string = text) { return x; } read.call(undefined, "ok"); const text = "late";`,
			`function read(x: string = text) { return x; } read.call(undefined); const text = "late";`,
			100080, "read.call",
		},
		{
			"12-indirect-list",
			`function read(x: string = text) { return x; } read.apply(undefined, ["ok"]); const text = "late";`,
			`function read(x: string = text) { return x; } read.apply(undefined, [undefined]); const text = "late";`,
			100080, "read.apply",
		},
		{
			"12-indirect-partial",
			`function read(x: string = text) { return x; } const f = read.bind(undefined, "ok"); f(); const text = "late";`,
			`function read(x: string = text) { return x; } const f = read.bind(undefined, undefined); f(); const text = "late";`,
			100080, "f();",
		},
		{
			"12-indirect-override",
			`function run(f = read) { return f(); } function read(): string { return text; } run(() => "ok"); const text = "late";`,
			`function run(f = read) { return f(); } function read(): string { return text; } run(); const text = "late";`,
			100080, "run();",
		},
		{
			"12-indirect-supplied-item",
			`function run([x = text]: [string | undefined]) { return x; } run(["ok"]); const text = "late";`,
			`function run([x = text]: [string | undefined]) { return x; } run([undefined]); const text = "late";`,
			100080, "run([undefined])",
		},
		{
			"12-indirect-supplied-nested",
			`function run([[x = text]]: [[string?]]) { return x; } run([["ok"]]); const text = "late";`,
			`function run([[x = text]]: [[string?]]) { return x; } run([[]]); const text = "late";`,
			100080, "run([[]])",
		},
		{
			"12-indirect-supplied-list",
			`function run([x = text]: [string?] = ["ok"]) { return x; } run(); const text = "late";`,
			`function run([x = text]: [string?] = ["ok"]) { return x; } run([]); const text = "late";`,
			100080, "run([])",
		},
		{
			"12-indirect-supplied-skip",
			`function run([, x = text]: [number, string?]) { return x; } run([1, "ok"]); const text = "late";`,
			`function run([, x = text]: [number, string?]) { return x; } run([1]); const text = "late";`,
			100080, "run([1])",
		},
		{
			"12-indirect-supplied-undefined",
			`function run([x = text]: [string?] = ["ok"]) { return x; } run(undefined); const text = "late";`,
			`function run([x = text]: [string?] = []) { return x; } run(undefined); const text = "late";`,
			100080, "run(undefined)",
		},
		{
			"12-indirect-supplied-property",
			`function run({x = text}: {x?: string}) { return x; } run({x: "ok"}); const text = "late";`,
			`function run({x = text}: {x?: string}) { return x; } run({}); const text = "late";`,
			100080, "run({})",
		},
		{
			"12-indirect-computed-property",
			`function run({["q"]: x = text}: {q: string | undefined}) { return x; } run({q: "ok"}); const text = "late";`,
			`function run({["q"]: x = text}: {q: string | undefined}) { return x; } run({q: undefined}); const text = "late";`,
			100080, "run({q: undefined})",
		},
		{
			"12-indirect-nested-property",
			`function run({p: {x = text}}: {p: {x?: string}}) { return x; } run({p: {x: "ok"}}); const text = "late";`,
			`function run({p: {x = text}}: {p: {x?: string}}) { return x; } run({p: {}}); const text = "late";`,
			100080, "run({p: {}})",
		},
		{
			"12-indirect-forwarded-undefined",
			`function run([x = text]: [string?] = ["ok"]) { return x; } function relay(a: [string?] | undefined) { return run(a); } relay(undefined); const text = "late";`,
			`function run([x = text]: [string?] = []) { return x; } function relay(a: [string?] | undefined) { return run(a); } relay(undefined); const text = "late";`,
			100080, "relay(undefined)",
		},
		{
			"12-indirect-forwarded-delete",
			`function run({x = text}: {x?: string}) { return x; } function relay(a: {x?: string}) { return run(a); } relay({x: "ok"}); const text = "late";`,
			`function run({x = text}: {x?: string}) { return x; } function relay(a: {x?: string}) { return (delete a.x, run)(a); } relay({x: "ok"}); const text = "late";`,
			100080, `relay({x: "ok"})`,
		},
		{
			"13-iterator",
			`function unpack(xs: Iterable<number>): void throws never { try { const [value] = xs; } catch {} }`,
			`function unpack(xs: Iterable<number>): void throws never { const [value] = xs; }`,
			100078, "[value]",
		},
		{
			"13-binding",
			`function unpack(xs: {x: number}): void throws never { try { const {x} = xs; } catch {} }`,
			`function unpack(xs: {x: number}): void throws never { const {x} = xs; }`,
			100078, "{x}",
		},
		{
			"13-setter",
			`class Box { set text(value: string) { throw "invalid"; } }
function write(b: Box): void throws "invalid" { b.text = ""; }`,
			`class Box { set text(value: string) { throw "invalid"; } }
function write(b: Box): void throws never { b.text = ""; }`,
			100078, "b.text =",
		},
		{
			"13-bigint",
			`function ratio(n: bigint, d: bigint): bigint throws never { try { return n / d; } catch { return 0n; } }`,
			`function ratio(n: bigint, d: bigint): bigint throws never { return n / d; }`,
			100078, "n / d",
		},
		{
			"13-finally",
			`function f(): never throws "late" { try { throw "bad"; } catch {} finally { throw "late"; } }`,
			`function f(): never throws "bad" { try { throw "bad"; } catch {} finally { throw "late"; } }`,
			100078, `throw "late"`,
		},
		{
			"13-throws",
			`function fail(): never throws "bad" { throw "bad"; }`,
			`function fail(): never throws never { throw "bad"; }`,
			100078, `throw "bad"`,
		},
		{
			"14-hole",
			callback + `function use() { const [,task] = [0,fail()] as const; task.catch(() => 0); }`,
			callback + `function use() { const [,value] = [fail(),0] as const; }`,
			100079, "fail(),0]",
		},
		{
			"14-array",
			callback + `function use() { const jobs = [fail()] as const; jobs[0].catch(() => 0); }`,
			callback + `function use() { const jobs = [fail()] as const; }`,
			100079, "fail()]",
		},
		{
			"14-destructure",
			callback + `function use() { const [task] = [fail()]; task.catch(() => 0); }`,
			callback + `function use() { const [task] = [fail()]; }`,
			100079, "fail()];",
		},
		{
			"14-container",
			callback + `function use() { const box = { task: fail() }; box.task.catch(() => 0); }`,
			callback + `function use(ok: boolean) { const box = { task: fail() }; if (ok) box.task.catch(() => 0); }`,
			100079, "fail() };",
		},
		{
			"14-member",
			callback + `function use() { const { task: run } = { task: fail() }; run.catch(() => 0); }`,
			callback + `function use() { const { task: run } = { task: fail() }; }`,
			100079, "fail() };",
		},
		{
			"14-branch",
			callback + `function use(ok: boolean) { const task = fail(); const alias = task; if (ok) alias.catch(() => 0); else task.catch(() => 0); }`,
			callback + `function use(ok: boolean) { const task = fail(); const alias = task; if (ok) alias.catch(() => 0); }`,
			100079, "task = fail();",
		},
		{
			"14-delay",
			callback + `async function use(pause: Promise<void, never>) { const task = fail(); await task; await pause; }`,
			callback + `async function use(pause: Promise<void, never>) { const task = fail(); await pause; await task; }`,
			100079, "task = fail();",
		},
		{
			"14-rejection",
			`async function load() { throw "offline"; }
load().catch(() => 0);`,
			`async function load() { throw "offline"; }
load().catch(() => { throw "again"; });`,
			100079, "load().catch",
		},
		{
			"14-callback",
			callback + `invoke(() => { fail().catch(() => 0); });`,
			callback + `invoke(fail);`,
			2345, "fail);",
		},
		{
			"14-executor-observer",
			listen + executor,
			`interface Fiber { listen(done: (n: number) => void): () => void }
function run(fiber: Fiber) { return new Promise<number>((resolve, reject) => fiber.listen(resolve)); }`,
			2322, "fiber.listen(resolve)",
		},
		{
			"14-executor-origin",
			`function run() { return new Promise<number>(resolve => { resolve(42); return () => {}; }); }`,
			`function run(stop: () => void, flag: boolean) {
  return new Promise<number>(resolve => { resolve(42); if (flag) return () => {}; return stop; });
}`,
			2345, "resolve =>",
		},
		{
			"14-executor-parameter",
			`function run() { return new Promise<number>(resolve => { resolve(42); return 1; }); }`,
			`function run() { return new Promise<number>((resolve: (n: string) => void) => { resolve("bad"); return 1; }); }`,
			2345, "(resolve:",
		},
		{
			"14-executor-shadow",
			listen + discarded,
			listen + `function run(Promise: PromiseConstructor) { return new Promise<number>((resolve, reject) => listen(resolve)); }`,
			2322, "listen(resolve)",
		},
		{
			"14-executor-forward",
			listen + `function run() { return new Promise<number>(resolve => listen(resolve)); }`,
			`function run(listen: (done: (n: number) => void) => () => void) {
  return new Promise<number>(resolve => listen(resolve));
}`,
			2322, "listen(resolve)",
		},
		{
			"14-executor-alias",
			`function run() { return new Promise<number>(resolve => { resolve(42); return true; }); }`,
			`const P = Promise; function run() { return new P<number>(resolve => { resolve(42); return true; }); }`,
			2345, "resolve =>",
		},
		{
			"14-executor-replace",
			`function set(Promise: PromiseConstructor, value: PromiseConstructor) { Promise = value; }`,
			`function set(value: PromiseConstructor) { Promise = value; }`,
			100093, "Promise = value",
		},
		{
			"14-executor-global",
			`function set(box: { Promise: PromiseConstructor }, value: PromiseConstructor) { box.Promise = value; }`,
			`function set(value: PromiseConstructor) { globalThis["Promise"] = value; }`,
			100093, `globalThis["Promise"]`,
		},
		{
			"14-executor-view",
			`const view: { readonly Promise: PromiseConstructor } = globalThis;`,
			`const view: { Promise: PromiseConstructor } = globalThis;`,
			2322, "view:",
		},
		{
			"14-executor-callable",
			`interface Job { cancel(): void } class Job extends Promise<number> { cancel() {} }` + listen + discarded,
			`interface Job { (): void } class Job extends Promise<number> {}` + hidden + discarded,
			100093, "Job extends Promise",
		},
		{
			"14-executor-inherited",
			`interface Observer { cancel(): void } interface Job extends Observer {} class Job extends Promise<number> { cancel() {} }`,
			`interface Observer { (): void } interface Job extends Observer {} class Job extends Promise<number> {}` + hidden + discarded,
			100093, "Job extends Promise",
		},
		{
			"14-executor-construct",
			`interface Job { make(): object } class Job extends Promise<number> { make() { return {}; } }`,
			`interface Job { new(): object } class Job extends Promise<number> {}
function listen(done: (n: number) => void): new () => object { done(42); return new Job((_, reject) => reject("lost")); }` + discarded,
			100093, "Job extends Promise",
		},
		{
			"14-executor-comma",
			`function run() { return new Promise<number>(resolve => { (Promise.resolve(1), resolve(42)); }); }`,
			`function run() { return new Promise<number>(resolve => { (Promise.reject("lost"), resolve(42)); }); }`,
			100079, "Promise.reject",
		},
		{
			"15-borrow",
			resource + `function use() { using h = new Handle(); const a = h; const b = a; return b.read(); }`,
			resource + `function use() { using h = new Handle(); const a = h; const b = a; return () => b.open; }`,
			100092, "b.open",
		},
		{
			"15-borrow-join",
			resource + `function use(flag:boolean) { using h = new Handle(); const a = h; if (flag) return a.read(); return h.read(); }`,
			resource + `let saved: Handle;
function use(flag:boolean) { using h = new Handle(); const a = h; if (flag) saved = a; }`,
			100092, "a; }",
		},
		{
			"15-setter",
			resource + `class Sub extends Handle { set status(on:boolean) { this.open = on; } }
function use() { using h = new Sub(); h.status = false; }`,
			resource + `let saved: Handle;
class Sub extends Handle { set status(on:boolean) { saved = this; } }
function use() { using h = new Sub(); h.status = false; }`,
			100092, "h.status",
		},
		{
			"15-field",
			resource + `class Sub extends Handle { initial = this.open; }
function work() { using h = new Sub(); return h.initial; }`,
			resource + `let saved: Handle;
class Sub extends Handle { initial = (saved = this); }
function work() { using h = new Sub(); }`,
			100092, "new Sub()",
		},
		{
			"15-cleanup",
			resource + `function work() { using h = new Handle(); }`,
			resource + `let saved: Handle;
class Sub extends Handle { [Symbol.dispose]() { saved = this; } }
function work() { using h = new Sub(); }`,
			100092, "new Sub()",
		},
		{
			"15-getter",
			resource + `class Sub extends Handle { get snapshot() { return this.open; } }
function work() { using h = new Sub(); return h.snapshot; }`,
			resource + `let saved: Handle;
class Sub extends Handle { get snapshot() { saved = this; return this.open; } }
function work() { using h = new Sub(); return h.snapshot; }`,
			100092, "h.snapshot",
		},
		{
			"15-publish",
			resource + `function work() { using h = new Sub(); return h.read(); }
class Sub extends Handle { getId() { return 1; } }`,
			resource + `let saved: Handle;
class Sub extends Handle { publish() { saved = this; } }
function work() { using h = new Sub(); h.publish(); }`,
			100092, "h.publish()",
		},
		{
			"15-constructor",
			resource + `class Lease extends Handle { constructor() { super(); this.open = true; } }
function work() { using h = new Lease(); }`,
			resource + `let saved: Handle;
class Lease extends Handle { constructor() { super(); saved = this; } }
function work() { using h = new Lease(); }`,
			100092, "new Lease()",
		},
		{
			"15-shared",
			resource + `function use() { using h = new Handle(); return h.read(); }`,
			resource + `function use() { const shared = new Handle(); { using h = shared; } return shared.read(); }`,
			100092, "shared; }",
		},
		{
			"15-factory",
			resource + `function make() { return new Handle(); } function use() { using h = make(); return h.read(); }`,
			resource + `const shared = new Handle(); function make() { return shared; } function use() { using h = make(); return h.read(); }`,
			100092, "make();",
		},
		{
			"15-pool-lifetime",
			resource + `function make() { return new Handle(); }
function layer() { return { register() { using map = make(); return map.read(); } }; }
if (!layer().register()) throw Error("closed");`,
			resource + `function make() { return new Handle(); }
function layer() { using map = make(); return { register() { return map.read(); } }; }
if (!layer().register()) throw Error("closed");`,
			100092, "map.read()",
		},
		{
			"15-pending",
			resource + `class AsyncHandle extends Handle { async get() { return this.open; } }
async function read() { using h = new AsyncHandle(); return await h.get(); }`,
			resource + `class AsyncHandle extends Handle { async get() { return this.open; } }
async function read() { using h = new AsyncHandle(); return h.get(); }`,
			100092, "h.get()",
		},
		{
			"15-self",
			resource + `class Chain extends Handle { self() { return this; } }
function read() { using h = new Chain(); return h.open; }`,
			resource + `class Chain extends Handle { self() { return this; } }
function read() { using h = new Chain(); return h.self(); }`,
			100092, "h.self()",
		},
		{
			"15-capture",
			resource + `function use() { using h = new Handle(); const open = h.read(); return () => open; }`,
			resource + `function use() { using h = new Handle(); return () => h.read(); }`,
			100092, "h.read()",
		},
		{
			"15-dispose",
			resource + `function use() { using h = new Handle(); h.read(); }`,
			resource + `function use() { using h = new Handle(); h[Symbol.dispose](); }`,
			100092, "h[Symbol.dispose]",
		},
		{
			"15-escape",
			resource + `function read() { using h = new Handle(); return h.read(); }`,
			resource + `function borrow() { using h = new Handle(); return h; }
borrow().read();`,
			100092, "return h",
		},
		{
			"16-successor",
			cut + `function advance(xs:string,i:number) {
  if (Number.isSafeInteger(i) && 0 <= i && i < xs.length) return splitAt(xs,i+1);
}`,
			cut + `function advance(xs:string,i:number) {
  if (Number.isSafeInteger(i) && 0 <= i && i <= xs.length) return splitAt(xs,i+1);
}`,
			100093, "i+1",
		},
		{
			"16-predecessor",
			lookup + `function read(xs:string,i:number) {
  if (Number.isSafeInteger(i) && 0 < i && i <= xs.length) return lookup(xs,i-1);
}`,
			lookup + `function read(xs:string,i:number) {
  if (Number.isSafeInteger(i) && 0 <= i && i <= xs.length) return lookup(xs,i-1);
}`,
			100093, "i-1",
		},
		{
			"16-dynamic",
			divide + `function ratio(d: number) { if (Number.isFinite(d) && d !== 0) return divide(1, d); }`,
			divide + `function ratio(d: number) { if (d !== 0) return divide(1, d); }`,
			100093, "d);",
		},
		{
			"16-signed-zero",
			divide + `divide(1, -1);`,
			divide + `divide(1, -0);`,
			100093, "-0",
		},
		{
			"16-rounding",
			`function count(/* @sound requires integer */ n: number) { return n; } count(9007199254740991);`,
			`function count(/* @sound requires integer */ n: number) { return n; } count(9007199254740993);`,
			100093, "9007199254740993",
		},
		{
			"16-snapshot",
			divide + `function ratio(p: {d:number}) { const d = p.d; if (Number.isFinite(d) && d !== 0) { p.d = 0; return divide(1, d); } }`,
			divide + `function ratio(p: {d:number}) { if (Number.isFinite(p.d) && p.d !== 0) { p.d = 0; return divide(1, p.d); } }`,
			100093, "p.d);",
		},
		{
			"16-shadow",
			divide + `function run(d: number) { if (Number.isFinite(d) && (d < 0 || d > 0)) return divide(1, d); }`,
			divide + `function run(d: number, Number: {isFinite(d:number):boolean}) { if (Number.isFinite(d) && d !== 0) return divide(1, d); }`,
			100093, "d);",
		},
		{
			"16-indirect",
			divide + `const reciprocal = (x: number) => divide(x, 2);`,
			divide + `const indirect = divide;`,
			100093, "divide;",
		},
		{
			"17-vectors",
			vectorLibrary + dense + `function read(data: string, k: number) {
  const all = Object.freeze(data.split(""));
  if (Number.isSafeInteger(k) && k >= 0 && k <= all.length) {
    const [a,b] = take(all,k);
    const [n,first] = packetOf(a,k);
    packetOf(b,all.length-k);
    if (n > 0) { const item: string = get(first,n-1); return item; }
  }
}`,
			strings.Replace(vectorLibrary, "Object.freeze(xs.slice(k))", "xs.slice(k)", 1),
			100093, "return [",
		},
		{
			"17-vector-sum",
			vectorLibrary + `function join(x: number, y: number) {
  const a = Object.freeze([x]); const b = Object.freeze([y]);
  if (a.length + b.length <= 4294967295) {
    const xs = cat(a,b); return packetOf(xs, a.length + b.length);
  }
}`,
			vectorLibrary + `function join(a: readonly number[], y: number) { const b = Object.freeze([y]);
  if (a.length + b.length <= 4294967295) return cat(a,b);
}`,
			100093, "a,b);",
		},
		{
			"18-vector-join",
			vectorLibrary + vectorRoundTrip,
			vectorLibrary + strings.Replace(vectorRoundTrip, "cat(a,b)", "cat(b,a)", 1),
			100093, "return cat",
		},
		{
			"18-vector-order",
			vectorLibrary,
			strings.Replace(vectorLibrary, "...xs, ...ys", "...ys, ...xs", 1),
			100093, "return Object.freeze",
		},
		{
			"17-dense",
			dense + `function at(s: string) { const xs = Object.freeze(s.split("")); if (xs.length > 0) return get(xs, xs.length - 1); }`,
			dense + `function at(xs: readonly string[]) { if (xs.length > 0) return get(xs, xs.length - 1); }`,
			100093, "xs, xs.length",
		},
		{
			"17-unpack",
			packed + dynamicPacket + `function read(s: string) { const [n,xs] = pack(s,s.length); return last(xs,n); }`,
			packed + dynamicPacket + `function read(s: string, t: string) { const [n,xs] = pack(s,s.length); return last(t,n); }`,
			100093, "n);",
		},
		{
			"17-construct",
			packed,
			strings.Replace(packed, "[n, xs]", "[n + 1, xs]", 1),
			100093, "return [",
		},
		{
			"17-sum",
			concat + dynamicPacket + `function join(a:string,b:string) { if (a.length + b.length <= 4294967295) {
  const xs = concat(a,b); return last(xs, a.length + b.length); } }`,
			concat + `function join(a:string,b:string) { if (a.length + b.length <= 4294967296) return concat(a,b); }`,
			100093, "b);",
		},
		{
			"18-concat",
			concat,
			strings.Replace(concat, "xs + ys", "ys + xs", 1),
			100093, "return ys",
		},
		{
			"17-symbolic",
			lookup + `function read(xs: string, i: number) { if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) return lookup(xs, i); }`,
			lookup + `function read(xs: string, i: number) { if (i >= 0 && i < xs.length) return lookup(xs, i); }`,
			100093, "i);",
		},
		{
			"17-unrelated",
			lookup + `function read(xs: string, i: number) { const n = xs.length; if (Number.isSafeInteger(i) && i >= 0 && i < n) return lookup(xs, i); }`,
			lookup + `function read(xs: string, ys: string, i: number) { if (Number.isSafeInteger(i) && i >= 0 && i < ys.length) return lookup(xs, i); }`,
			100093, "i);",
		},
		{
			"17-last",
			lookup + `function last(xs: string) { const n = xs.length; if (n > 0) return lookup(xs, n - 1); }`,
			lookup + `function last(xs: string) { const n = xs.length; return lookup(xs, n - 1); }`,
			100093, "n - 1",
		},
		{
			"17-utf16",
			lookup + `lookup("🌱", 1);`,
			lookup + `lookup("🌱", 2);`,
			100093, "2);",
		},
		{
			"17-fraction",
			lookup + `lookup("a", 0);`,
			lookup + `lookup("a", 0.5);`,
			100093, "0.5",
		},
		{
			"17-split",
			cut + `function ends(xs: string) { splitAt(xs, 0); return splitAt(xs, xs.length); }`,
			cut + `function end(xs: string) { return splitAt(xs, xs.length + 1); }`,
			100093, "xs.length + 1",
		},
		{
			"16-nonzero",
			divisor + `function ratio(d: Digit) { if (d !== 0) return divide(1, d); }`,
			divisor + `function ratio(d: Digit) { return divide(1, d); }`,
			2345, "d);",
		},
		{
			"17-dependent-pair",
			packet + `const p: Packet = { n: 2, data: ["a", "b"] }; last(p).toUpperCase();`,
			packet + `const p: Packet = { n: 2, data: ["a"] }; last(p).toUpperCase();`,
			2322, "p: Packet",
		},
		{
			"17-append",
			appendTuple + `const size: 3 = append([1] as const, [2, 3] as const).length;`,
			appendTuple + `const size: 2 = append([1] as const, [2, 3] as const).length;`,
			2322, "size: 2",
		},
		{
			"17-fin",
			fin + `lookup(2).toUpperCase();`,
			fin + `lookup(3).toUpperCase();`,
			2345, "3).toUpperCase",
		},
		{
			"17-packet",
			dynamicPacket + `function unpack(data: string) { return last(data, data.length); }`,
			dynamicPacket + `function unpack(data: string, other: string) { return last(data, other.length); }`,
			100093, "other.length",
		},
		{
			"17-transport",
			dynamicPacket + `function unpack(a: string, b: string) { if (a.length === b.length) return last(a, b.length); }`,
			dynamicPacket + `function unpack(a: string, b: string) { if (a.length < b.length) return last(a, b.length); }`,
			100093, "b.length);",
		},
		{
			"17-getter-transport",
			dynamicPacket + `function unpack(a: string, b: {readonly length: number}) {
  const n = b.length; if (n === a.length) return last(a, n);
}`,
			dynamicPacket + `function unpack(a: string, b: {readonly length: number}) {
  if (a.length === b.length) return last(a, b.length);
}`,
			100093, "b.length);",
		},
		{
			"17-slices",
			`function parts(xs: string, /* @sound requires split xs; returns parts */ k: number) {
  return [xs.slice(0, k), xs.slice(k)] as const;
}`,
			`function parts(xs: string, /* @sound requires split xs; returns parts */ k: number) {
  return [xs.slice(0, k), xs.slice(k + 1)] as const;
}`,
			100093, "return [",
		},
		{
			"17-substitution",
			unpack + `  last(left, k); last(right, xs.length - k); }`,
			unpack + `  last(right, k); }`,
			100093, "k); }",
		},
		{
			"17-rejoin",
			unpack + `  const restored = left + right; last(restored, xs.length); }`,
			unpack + `  const restored = left + left; last(restored, xs.length); }`,
			100093, "xs.length); }",
		},
		{
			"18-substitution",
			parts + roundTrip + `  const [a, b] = parts(xs, k); return a + b; }`,
			parts + roundTrip + `  const [a, b] = parts(xs, k); return b + a; }`,
			100093, "return b",
		},
		{
			"18-ordered",
			roundTrip + `  return first + rest; }`,
			roundTrip + `  return rest + first; }`,
			100093, "return rest",
		},
		{
			"18-cycle",
			roundTrip + `  return xs; }`,
			roundTrip + `  return roundTrip(xs, k); }`,
			100093, "return roundTrip",
		},
		{
			"18-budget",
			roundTrip + `  return first + rest; }`,
			roundTrip + aliases,
			100093, "return x;",
		},
		{
			"18-stale",
			roundTrip + `  const snapshot = xs; return snapshot; }`,
			roundTrip + `  xs = "replaced"; return xs; }`,
			100093, "return xs",
		},
		{
			"18-equality",
			transport + `transport({ left: 0, right: 0 });`,
			transport + `transport({ left: 0, right: 1 });`,
			2345, "{ left: 0, right: 1 }",
		},
		{
			"18-roundtrip",
			split + `const output: typeof input = append(left, right);`,
			split + `const output: typeof input = append(right, left);`,
			2322, "output: typeof input",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				if ds := soundDiagnostics(t, tc.valid, core.TSTrue); len(ds) != 0 {
					t.Fatal(ds)
				}
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				checkSoundRejection(t, soundProgram(tc.invalid, core.TSTrue), tc.code, tc.site)
			})
		})
	}
	for _, tc := range []struct {
		name, setup, call string
		checked           bool
	}{
		{"call", "", `read.call(undefined)`, true},
		{"element", "", `read["call"](undefined)`, false},
		{"apply", "", `read.apply(undefined, [])`, true},
		{"reflect", "", `Reflect.apply(read, undefined, [])`, true},
		{"bind", "", `read.bind(undefined)()`, true},
		{"bound", `const f: () => string = read.bind(undefined);`, `f()`, true},
		{"factory", `function get() { return read; }`, `get()()`, true},
		{"factory-call", `function get() { return read; }`, `get().call(undefined)`, true},
		{"factory-type", `function get(): () => string { return read; }`, `get()()`, true},
		{"factory-branch", `function safe() { return "ready"; } function get(): () => string { if (flag) return read; return safe; }`, `get().apply(undefined, [])`, true},
		{"factory-bind", `function get(): () => string { return read.bind(undefined); }`, `get()()`, true},
		{"factory-default", `function get(f: () => string = read) { return f; }`, `get()()`, true},
		{"arrow", "", `(() => read)()()`, false},
		{"array", "", `[read][0]?.()`, false},
		{"tuple", `const fs: readonly [() => string] = [read];`, `fs[0]()`, false},
		{"tuple-bind", `const fs: readonly [() => string] = [read]; const [f] = fs;`, `f()`, true},
		{"tuple-call", `const fs = [read] as const;`, `fs[0].call(undefined)`, false},
		{"tuple-spread", `const fs: [() => string] = [read]; const [f] = [...fs];`, `f()`, true},
		{"tuple-default", `const [f = read] = [];`, `f()`, true},
		{"tuple-return", `function get(): readonly [() => string] { return [read]; } const [f] = get();`, `f()`, true},
		{"tuple-parameter", `function run([f]: readonly [() => string]) { return f(); }`, `run([read])`, true},
		{"tuple-parameter-nested", `function run([[f]]: readonly [readonly [() => string]]) { return f(); }`, `run([[read]])`, true},
		{"tuple-parameter-default", `function run(fs: [() => string] = [read]) { const [f] = fs; return f(); }`, `run()`, true},
		{"item-default", `function run([x = text]: [string?]) { return x; }`, `run([])`, true},
		{"item-call", `function run([x = read()]: [string?] = []) { return x; }`, `run.call(undefined)`, true},
		{"item-apply", `function run([[x = read()]]: [[string?]]) { return x; }`, `run.apply(undefined, [[[]]])`, true},
		{"item-bind", `function run([x = text]: [string?]) { return x; }`, `run.bind(undefined, [])()`, true},
		{"item-unused", `function run([x = read()]: [string?]) { return "ok"; }`, `run([])`, true},
		{"property-default", `function run({ x = read() }: { x?: string }) { return x; }`, `run({})`, false},
		{"property-list", `function run({p: [x = text]}: {p: [string?]}) { return x; }`, `run({p: []})`, false},
		{"property-list-default", `function run({p: [x = text] = []}: {p?: [string?]}) { return x; }`, `run({})`, false},
		{"property-callback", `function run({f}: {f: () => string}) { return f(); }`, `run({f: read})`, false},
		{"property-callback-default", `function run({f = read}: {f?: () => string}) { return f(); }`, `run({})`, false},
		{"property-arrow", `function run({f = () => text}: {f?: () => string}) { return f(); }`, `run({})`, false},
		{"property-list-callback", `function run({p: [f = read]}: {p: [(() => string)?]}) { return f(); }`, `run({p: []})`, false},
		{"property-shorthand", `function run({read}: {read: () => string}) { return read(); }`, `run({read})`, false},
		{"property-alias", `function run({f}: {f: () => string}) { return f(); } const o = {f: read};`, `run(o)`, false},
		{"property-forward", `function run({f}: {f: () => string}) { return f(); } function relay(a: {f: () => string}) { return run(a); }`, `relay({f: read})`, false},
		{"property-method", `function run({f}: {f: () => string}) { return f(); }`, `run({f() { return text; }})`, false},
		{"property-getter", `function run({x}: {readonly x: string}) { return x; }`, `run({get x() { return text; }})`, false},
		{"property-spread", `function run({f}: {f: () => string}) { return f(); }`, `run({...{f: read}})`, false},
		{"property-delete", `function run([{x = text}]: [{x?: string}]) { return x; } const a: [{x?: string}] = [{x: "ok"}]; delete a[0].x;`, `run(a)`, false},
		{"tuple-parameter-return", `function run(f: () => string) { return f(); } function get(fs: [() => string]) { return fs; }`, `run(...get([read]))`, true},
		{"tuple-rest", `function safe() { return "ok"; } const [head, ...tail] = [safe, read] as const; const [f] = tail;`, `f()`, false},
		{"tuple-write", `function safe() { return "ok"; } const fs: [() => string] = [safe]; fs[0] = read; const [f] = fs;`, `f()`, false},
		{"tuple-frame", `function run(fs: readonly [() => string]) { const [f] = fs; return f(); }`, `run([read])`, true},
		{"tuple-nested", `const [[f]]: readonly [readonly [() => string]] = [[read]];`, `f()`, true},
		{"tuple-alias", `const [a] = [[read] as const]; const [f] = a;`, `f()`, true},
		{"tuple-branch", `function safe() { return "ok"; } function get(): readonly [() => string] { if (flag) return [read]; return [safe]; } const [f] = get();`, `f()`, true},
		{"tuple-apply", `function safe() { return "ok"; } function run(f: () => string) { return f(); } function get(): [() => string] { if (flag === false) return [safe]; return [read]; }`, `run.apply(undefined, get())`, true},
		{"tuple-forward", `function run(f: () => string) { return f(); } function via(fs: readonly [() => string]) { return run(...fs); }`, `via([read])`, true},
		{"tuple-bind-spread", `function run(f: () => string) { return f(); } const [fs] = [[read] as const];`, `run.bind(undefined, ...fs)()`, true},
		{"tuple-conditional", `function safe() { return "ok"; } function run(f: () => string) { return f(); } const fs: [() => string] = flag ? [read] : [safe];`, `run(...fs)`, false},
		{"recursive-list", `function parts(next: boolean): readonly string[] { if (next) return parts(false); return []; } function run(x: string = text) { return x; }`, `run(...parts(true))`, true},
		{"recursive", `function safe() { return "ok"; } function run(f: () => string, next: boolean): string { if (next) return run(read, false); return f(); }`, `run(safe, true)`, true},
		{"property", "", `({ read }).read()`, false},
		{"choice", `function safe() { return "ready"; }`, `(flag ? read : safe)()`, false},
		{"logical", `function safe() { return "ready"; } const f = flag && read || safe;`, `Reflect.apply(f, undefined, [])`, true},
		{"nested", `function run() { return read.call(undefined); }`, `run()`, true},
		{"default", `function run(f = read) { return f(); }`, `run()`, true},
		{"bound-default", `function run(f: () => string = read.bind(undefined)) { return f(); }`, `run()`, true},
		{"bound-callback", `function run(f: () => string) { return f(); }`, `run(read.bind(undefined))`, true},
		{"tagged-default", `function run(parts: TemplateStringsArray, f: () => string = read.bind(undefined)) { return f(); }`, "run`ok`", false},
		{"tagged-callback", `function run(parts: TemplateStringsArray, f: () => string) { return f(); }`, "run`${read}`", false},
		{"callback-call", `function run(f: () => string) { return f.call(undefined); }`, `run(read.bind(undefined))`, true},
		{"callback-frame", `function run(f = read) { function next() { return f(); } return next(); }`, `run()`, true},
		{"callback-forward", `function next(cb: () => string) { return cb(); } function run(f = read) { return next(f); }`, `run()`, true},
		{"callback-apply", `function next(cb: () => string) { return cb(); } function run(f = read) { return next.apply(undefined, [f]); }`, `run()`, true},
		{"callback-return", `function get(): () => string { return read; } function run(f: () => string) { const g = f; return g(); }`, `run(get())`, true},
		{"callback-spread", `function run(f: () => string) { return f(); } const fs: [() => string] = [read];`, `run(...fs)`, true},
		{"apply-spread", `function run(f: () => string) { return f(); } const fs: [() => string] = [read];`, `run.apply(undefined, [...fs])`, true},
		{"bind-spread", `function run(f: () => string) { return f(); } const fs: [() => string] = [read];`, `run.bind(undefined, ...fs)()`, true},
		{"call-spread", `function run(f: () => string) { return f(); } const fs: [() => string] = [read];`, `run.call(undefined, ...fs)`, true},
		{"undefined", `function run(f = read) { return f(); }`, `run(undefined)`, true},
		{"default-arrow", `function run(f = () => text) { return f(); }`, `run()`, false},
		{"default-call", `function get(value: string = text) { return value; }`, `get.call(undefined, undefined)`, true},
		{"default-apply", `function get(value: string = text) { return value; }`, `get.apply(undefined, [])`, true},
		{"default-bound", `function get(value: string = text) { return value; }`, `get.bind(undefined)()`, true},
		{"getter", `const obj = { get value() { return text; } };`, `obj.value`, false},
	} {
		t.Run("12-indirect-"+tc.name, func(t *testing.T) {
			t.Parallel()
			head := `export function test(flag: boolean) { function read(): string { return text; } ` + tc.setup
			const init = `const text = "ready";`
			call := `const output = ` + tc.call + `;`
			const end = `return output; } test(true);`
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				p := soundProgram(head+init+call+end, core.TSTrue)
				checkSoundRejections(t, p)
				if tc.checked {
					result, err := p.EmitChecked(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					if err := p.ReplaySoundEmit(t.Context(), *result); err != nil {
						t.Fatal(err)
					}
				}
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				p := soundProgram(head+call+init+end, core.TSTrue)
				if tc.checked {
					if result, err := p.EmitChecked(t.Context()); err == nil || result != nil {
						t.Error("issued evidence for a call before initialization")
					}
				}
				checkSoundRejection(t, p, 100080, tc.call)
			})
		})
	}
	for _, tc := range []struct {
		name, valid, invalid string
		code                 int32
		read                 string
	}{
		{
			"05-merge-symbol",
			`const a = Symbol("n"), b = Symbol("n");
const data = { [a]: 1 }; Object.assign({}, data, { [b]: "ok" })[a].toFixed();`,
			`const a = Symbol.for("n"), b = Symbol.for("n");
Object.assign({}, { [a]: 1 }, { [b]: "bad" })[a].toFixed();`,
			2339, "toFixed",
		},
		{
			"05-assign-create-symbols",
			`const a = Symbol("same"), b = Symbol("same");
const x = Object.assign(Object.create({}), { [a]: 1 }, { [b]: "ok" }); x[a].toFixed();`,
			`const a = Symbol.for("same"), b = Symbol.for("same");
const x = Object.assign(Object.create({}), { [a]: 1 }, { [b]: "wrong" }); x[a].toFixed();`,
			2339, "toFixed",
		},
		{
			"05-merge-getter",
			`const n = 1; const data = { n };
Object.assign(Object.create({ tag: "data" }), data).n.toFixed();`,
			`const data = { get n() { return later; } };
Object.assign({}, data).n.toFixed();
const later = 1;`,
			100080, "Object.assign",
		},
		{
			"05-assign-create-object-view",
			`const x: object = Object.assign(Object.create({}), { label: "ok" }); x.toString();`,
			`const x: object = Object.assign(Object.create({}), { toString: 1 }); x.toString();`,
			100093, "x.toString",
		},
		{
			"05-merge-null",
			`const left = { a: 1 }, right = { b: 2 };
Object.assign(Object.create(null), left, right).b.toFixed();`,
			`interface Tree { [key: string]: { index: number } }
function merge(left: Tree, right: Tree): Tree { return Object.assign(Object.create(null), left, right); }
merge({ n: { index: 1 } }, { n: { index: 2 } }).toString();`,
			100093, "merge({ n:",
		},
		{
			"05-metadata-open",
			`type Metadata = { readonly [key: string]: number | string };
function merge(previous: Metadata, metadata: Metadata) {
  const a = previous.count, b = metadata.count;
  if (typeof a === "number" && typeof b === "number")
    return Object.assign({}, { count: a }, { count: b }).count.toFixed();
}
merge({ count: 1 }, { count: 2 });`,
			`type Metadata = { readonly [key: string]: number | string };
function merge(previous: Metadata, metadata: Metadata) {
  return Object.assign({}, previous, metadata).toString();
}
merge({ count: 1 }, { toString: "data" });`,
			100093, "Object.assign({}, previous, metadata).toString",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				if ds := soundDiagnostics(t, tc.valid, core.TSTrue); len(ds) != 0 {
					t.Fatal(ds)
				}
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				checkSoundRejections(t, soundProgram(tc.invalid, core.TSTrue),
					soundRejection{"/input.ts", 100093, "Object.assign"},
					soundRejection{"/input.ts", tc.code, tc.read})
			})
		})
	}
	t.Run("06-parser-receiver", func(t *testing.T) {
		t.Parallel()
		const leaf = `interface Leaf { readonly tag: "leaf"; parse(): string }
type Tree = Leaf | { readonly tag: "node" };
function read<T>(t: Tree, value: T): string { return t.tag; }
const Leaf: new () => Leaf = class {
  readonly tag = "leaf";
`
		const call = `
};
const other: Leaf = { tag: "leaf", parse: () => "ok" };
new Leaf().parse.call(other).toUpperCase();`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkSoundRejections(t, soundProgram(leaf+`private more = "ok"; parse() { return read(this, this.more.toUpperCase()); }`+strings.Replace(call, ".parse.call(other)", ".parse()", 1), core.TSTrue))
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			code := leaf + `private more = "ok"; parse() { return read(this, this.more.toUpperCase()); }` + call
			checkSoundRejections(t, soundProgram(code, core.TSTrue),
				soundRejection{"/input.ts", 100093, "other)"})
		})
	})
	t.Run("06-void-static", func(t *testing.T) {
		t.Parallel()
		const base = finish + `class Base { static work(): void {} static go() { finish(this.work()); } }
`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			const valid = base + `class Child extends Base { static work() { return undefined; } } Child.go();`
			if ds := soundDiagnostics(t, valid, core.TSTrue); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			const invalid = base + `class Child extends Base { static work() { return 42; } } Child.go();`
			checkSoundRejections(t, soundProgram(invalid, core.TSTrue),
				soundRejection{"/input.ts", 2417, "Child extends"},
				soundRejection{"/input.ts", 2684, "Child.go()"},
			)
		})
	})
	t.Run("14-executor-augmentation", func(t *testing.T) {
		t.Parallel()
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			const valid = `export {}; declare global { interface Promise<T> { readonly label?: string } }` + listen + discarded
			checkSoundRejections(t, soundProgram(valid, core.TSTrue))
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			const invalid = `export {}; declare global { interface Promise<T> { (): void } }
function listen(done: (n: number) => void): () => void { done(42); return new Promise<number>((_, reject) => reject("lost")); }` + discarded
			checkSoundRejections(t, soundProgram(invalid, core.TSTrue),
				soundRejection{"/input.ts", 100093, "Promise<T>"},
				soundRejection{"/input.ts", 2322, "return new Promise"},
			)
		})
	})
	t.Run("14-executor-rejection", func(t *testing.T) {
		t.Parallel()
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkSoundRejections(t, soundProgram(`function run() { return new Promise<number>(resolve => { resolve(42); }); }`, core.TSTrue))
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			for _, body := range []string{`resolve => { resolve(42); return Promise.reject("lost"); }`, `async resolve => { resolve(42); throw "lost"; }`} {
				checkSoundRejections(t, soundProgram(`function run() { return new Promise<number>(`+body+`); }`, core.TSTrue),
					soundRejection{"/input.ts", 2345, body},
					soundRejection{"/input.ts", 100079, body},
				)
			}
		})
	})
	t.Run("15-indirect", func(t *testing.T) {
		t.Parallel()
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			const valid = resource + `class Sub extends Handle { get state() { return this.open; } read() { return this.state; } }
function use() { using h = new Sub(); return h.read(); }`
			if ds := soundDiagnostics(t, valid, core.TSTrue); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			const invalid = resource + `let saved: Handle;
class Sub extends Handle { get state() { saved = this; return this.open; } read() { return this.state; } }
function use() { using h = new Sub(); return h.read(); }`
			checkSoundRejections(t, soundProgram(invalid, core.TSTrue),
				soundRejection{"/input.ts", 100092, "h.read()"},
			)
		})
	})
}

func TestSoundJudgments(t *testing.T) {
	t.Parallel()
	const defs = `export type A = { readonly next?: A; readonly value: number };
export type B = { readonly next?: B; readonly value: string | number };
export type Event = "a" | "b"`
	const use = `import type { A, B, Event } from "./defs.js";
declare const a: A, b: B;
function visit(x: Event) { switch (x) { case "a": return; case "b": return; } }
`
	const good = `const ok: B = a;`
	const bad = `const fail: A = b;`
	for _, single := range []core.Tristate{core.TSTrue, core.TSFalse} {
		for _, reverse := range []bool{false, true} {
			roots := []string{"/input.ts", "/defs.ts"}
			order := good + bad
			if reverse {
				slices.Reverse(roots)
				order = bad + good
			}
			var warm *incremental.Program
			for _, added := range []string{"", ` | "new"`, ""} {
				opts := &core.CompilerOptions{
					Sound: core.TSTrue, Target: core.ScriptTargetES2022, Strict: core.TSTrue, SingleThreaded: single,
				}
				files := map[string]string{"/defs.ts": defs + added, "/input.ts": use + order}
				p := soundProject(files, roots, opts)
				warm = incremental.NewProgram(p, warm, nil, nil, true)
				for _, ds := range [][]*ast.Diagnostic{warm.GetSemanticDiagnostics(t.Context(), nil), soundProgramDiagnostics(t, soundProject(files, roots, opts))} {
					if added != "" {
						if len(ds) == 0 || ds[0].Code() != 100083 || !strings.Contains(fmt.Sprint(ds[0]), "new") {
							t.Fatalf("missing new variant: %v", ds)
						}
						ds = ds[1:]
					}
					if len(ds) != 1 || ds[0].Code() != 2375 || !strings.HasPrefix(ds[0].File().Text()[ds[0].Pos():], "fail: A") {
						t.Fatalf("single=%v, reverse=%v, added=%q: %v", single, reverse, added, ds)
					}
				}
			}
		}
	}
}

func TestSoundCellJudgments(t *testing.T) {
	t.Parallel()
	types := [...]string{"", "number", "string", "number | string"}
	var source, judgments strings.Builder
	var failures []string
	for _, permission := range []string{"readonly ", ""} {
		for s := 1; s <= 3; s++ {
			for d := 1; d <= 3; d++ {
				name := fmt.Sprintf("view%d", judgments.Len())
				fmt.Fprintf(&source, "function check%s(cell: {value: %s}) { const %s: {%svalue: %s} = cell; }\n",
					name, types[s], name, permission, types[d])
				if s&^d != 0 || permission == "" && d&^s != 0 {
					failures = append(failures, name+":")
					judgments.WriteByte('0')
				} else {
					judgments.WriteByte('1')
				}
			}
		}
	}
	ds := soundDiagnostics(t, source.String(), core.TSTrue)
	if len(ds) != len(failures) {
		t.Fatalf("expected failures on %v, got %v", failures, ds)
	}
	for i, d := range ds {
		if d.Code() != 2322 || !strings.HasPrefix(source.String()[d.Pos():], failures[i]) {
			t.Fatalf("expected TS2322 on %s, got %v", failures[i], d)
		}
	}
	t.Logf("cell judgments: %s", judgments.String())
}

func TestSoundGeneratedBounds(t *testing.T) {
	t.Parallel()
	const lookup = `function lookup(xs: string, /* @sound requires index xs */ i: number): string { return xs[i]; }`
	guards := []string{"Number.isSafeInteger(i)", "i >= 0", "i < xs.length"}
	for mask := range 1 << len(guards) {
		var checks []string
		for bit, test := range guards {
			if mask&(1<<bit) != 0 {
				checks = append(checks, test)
			}
		}
		checks = append(checks, "true")
		code := lookup + `function read(xs: string, i: number) { if (` + strings.Join(checks, " && ") + `) return lookup(xs, i); return ""; }`
		safe := len(checks) == len(guards)+1
		if safe {
			if ds := soundDiagnostics(t, code, core.TSTrue); len(ds) != 0 {
				t.Fatal(ds)
			}
		} else {
			checkSoundRejection(t, soundProgram(code, core.TSTrue), 100093, "i);")
		}
		p := soundProgram(code, core.TSFalse)
		if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
			t.Fatal(ds)
		}
		var js string
		p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			if name == "/input.js" {
				js = text
			}
			return nil
		}})
		t.Run(strconv.Itoa(mask), func(t *testing.T) {
			t.Parallel()
			jstest.SkipIfNoNodeJS(t)
			out, err := exec.CommandContext(t.Context(), "node", "-e", js+`
console.log([-1, 0, 0.5, 1, Infinity, NaN].every(i => typeof read("x", i) === "string"));`).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != strconv.FormatBool(safe) {
				t.Fatalf("%s: expected safe=%v, got %q, %v", code, safe, out, err)
			}
		})
	}
}

func TestSoundRuntime(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, code, run, want string
	}{
		{
			"05-metadata-stream",
			`function merge(count: number, done: boolean) {
  const previous = { source: "start", count: 1, done: false };
  const metadata = { count, done };
  return Object.assign({}, previous, metadata, { count: 3 });
}`,
			`const result = merge(2, true);
console.log(result.source, result.count, result.done);`,
			"start 3 true",
		},
		{
			"06-choice",
			`function run(flag: boolean) {
  const fn = flag ? () => "ok" : (n: number) => String(n);
  return fn(42);
}`,
			`console.log(run(true), run(false));
const bad = (s = "ok") => s.toUpperCase();
try { bad(42); } catch (e) { console.log(e.name); }`,
			"ok 42\nTypeError",
		},
		{
			"06-fallback",
			`function run(opts?: { readonly text?: (n: number) => string }) {
  const { text = () => "missing" } = opts ?? {};
  const other = opts?.text ?? (() => "none");
  return text(42) + "/" + other(42);
}`,
			`console.log(run(), run({ text: String }));
const { text = (s = "ok") => s.toUpperCase() } = {};
try { text(42); } catch (e) { console.log(e.name); }`,
			"missing/none 42/42\nTypeError",
		},
		{
			"07-filter-rest",
			`type Checks<T> = { readonly items: readonly [T, ...T[]] };
const texts: Checks<string> = { items: ["ok", "next"] };
const view: Checks<unknown> = texts;`,
			`console.log(view.items.join(" "));
const box = { data: ["ok"] }, alias = box;
alias.data[0] = 42;
try { box.data[0].toUpperCase(); } catch (e) { console.log(e.name); }`,
			"ok next\nTypeError",
		},
		{
			"07-own-snapshot",
			`function read(k: string) {
  const d: Record<string, string[]> = { x: ["ok"] }, alias = d;
  if (Object.hasOwn(d, k)) {
    const saved = d[k];
    delete alias[k];
    saved.push("kept");
    return saved.join(" ");
  }
  return "missing";
}`,
			`console.log(read("x"), read("toString"));
const d = { x: ["ok"] }, alias = d;
if (Object.hasOwn(d, "x")) {
  delete alias.x;
  try { d.x.push("lost"); } catch (e) { console.log(e.name); }
}`,
			"ok kept missing\nTypeError",
		},
		{
			"05-dict-filter",
			`type Filter = { readonly toJsonSchema?: ((input: number) => { [key: string]: unknown }) | undefined };
const held = { pattern: "ok" };
function render(annotations?: Filter) {
  const run = (o: Filter) => o.toJsonSchema?.(42);
  return run({ toJsonSchema: () => ({ pattern: held.pattern }), ...annotations });
}`,
			`const a = render(), b = render();
a.pattern = 42;
console.log(a !== b, b.pattern, render({ toJsonSchema: n => ({ pattern: n }) }).pattern, render({ toJsonSchema: undefined }));
render({ toJsonSchema: () => held }).pattern = 42;
try { held.pattern.toUpperCase(); } catch (e) { console.log(e.name); }`,
			"true ok 42 undefined\nTypeError",
		},
		{
			"06-spread-callback",
			`const getContent = (path: string) => path.toUpperCase();
type Options = { readonly getContent?: typeof getContent };
function serve(a: Options) {
  const read = (o: { readonly getContent: (path: string, context: number) => string }) => o.getContent("asset", 42);
  return read({ ...a, getContent });
}`,
			`let reads = 0;
const options = { get getContent() { reads++; return (path, suffix = "ok") => suffix.toUpperCase(); } };
console.log(serve(options), reads);
try { ({ getContent, ...options }).getContent("asset", 42); } catch (e) { console.log(e.name, reads); }`,
			"ASSET 1\nTypeError 2",
		},
		{
			"06-spread-annotations",
			`type Filter = { readonly toCode?: ((input: { readonly schemas: readonly string[] }) => { readonly runtime: string; readonly imports?: readonly string[] | undefined }) | undefined };
function render(annotations?: Filter) {
  const run = (o: Filter) => o.toCode?.({ schemas: [] })?.runtime;
  return run({ toCode: () => ({ runtime: "default" }), ...annotations });
}`,
			`console.log(render(), render({ toCode: ({ schemas }) => ({ runtime: "override" + schemas.length }) }), render({ toCode: undefined }));
try { render({ toCode: (tail = "ok") => ({ runtime: tail.toUpperCase() }) }); } catch (e) { console.log(e.name); }`,
			"default override0 undefined\nTypeError",
		},
		{
			"06-receiver-bound",
			`function match(this: { name: string }, path: string) { return this.name.toUpperCase() + path; }
const router = { name: "ok", match };
const bound = router.match.bind(router);
const forward = (path: string) => router.match(path);`,
			`console.log(router.match("/"), bound("/"), forward("/"));`,
			"OK/ OK/ OK/",
		},
		{
			"09-interleaving",
			`async function read(box: { text?: string }, pause: Promise<void, never>) {
  const text = box.text;
  if (text) { await pause; return text.toUpperCase(); }
}`,
			`const box = { text: "ok" };
let resume;
const result = read(box, new Promise(resolve => { resume = resolve; }));
delete box.text;
resume();
result.then(console.log);`,
			"OK",
		},
		{
			"11-decoder",
			`function decode(input: unknown): { value: string } | undefined {
  try {
    if (typeof input === "object" && input !== null && "value" in input) {
      const value = input.value;
      if (typeof value === "string") return { value };
    }
  } catch { return undefined; }
}`,
			`let reads = 0;
const data = decode({ get value() { return reads++ === 0 ? "ok" : 42; } });
const hostile = new Proxy({value: 42}, { get() { decode(null); throw "trap"; } });
console.log(data.value, reads, decode(hostile), decode({value: 42}));`,
			"ok 1 undefined undefined",
		},
		{
			"12-order",
			`let log = "";
function mark(s: string) { log += s; return s; }
class Base {
  static { mark("static:"); }
  a = mark("a");
  constructor(arg = mark("b")) { mark(arg); }
}
class Derived extends Base {
  read = () => this.value;
  value = mark("v");
  constructor() { super(); mark("d"); }
}`,
			`const item = new Derived();
console.log(log, item.read());`,
			"static:abbvd v",
		},
		{
			"12-indirect-order",
			`function test() {
  function read(x: string = text) { return x; }
  const f = read.bind(undefined);
  const a = f("first");
  const text = "ready";
  return a + " " + f();
}`,
			`console.log(test());
try {
  function read(x = text) { return x; }
  const f = read.bind(undefined);
  f();
  const text = "late";
} catch (e) { console.log(e.name); }`,
			"first ready\nReferenceError",
		},
		{
			"14-observation",
			`async function fail(reason: string) { throw reason; }
function handled() { fail("early").catch(() => 0); }`,
			`process.on("unhandledRejection", reason => console.log(reason));
process.on("rejectionHandled", () => console.log("handled"));
handled();
const late = fail("late");
setImmediate(() => late.catch(() => 0));`,
			"late\nhandled",
		},
		{
			"15-async-disposal",
			`/// <reference lib="esnext.disposable" />
let log = "";
class Lease {
  constructor(readonly name: string) {}
  async [Symbol.asyncDispose]() { await 0; log += this.name; if (this.name === "b") throw "close"; }
}
async function use() {
  await using first = new Lease("a");
  await using second = new Lease("b");
  return "done";
}`,
			`use().then(console.log, error => console.log(log, error));`,
			"ba close",
		},
		{
			"15-disposal",
			`/// <reference lib="esnext.disposable" />
let log = "";
class Resource {
  constructor(readonly id: string, readonly fail: boolean) {}
  [Symbol.dispose]() { log += this.id; if (this.fail) throw "dispose"; }
}
function acquire(fail: boolean) { if (fail) throw "acquire"; return new Resource("b", false); }
function use(mode: string) {
  do {
    using a = new Resource("a", mode === "both");
    using b = acquire(mode === "acquire");
    if (mode === "break") break;
    if (mode === "return") return;
    if (mode === "throw" || mode === "both") throw "body";
  } while (false);
}`,
			`for (const mode of ["normal", "break", "return", "throw", "acquire", "both"]) {
  log = "";
  try { use(mode); } catch (error) {
    log += typeof error === "string" ? error : error.error + "/" + error.suppressed;
  }
  console.log(log);
}`,
			"ba\nba\nba\nbabody\naacquire\nbadispose/body",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := soundProgram(tc.code, core.TSTrue)
			if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
				t.Fatal(ds)
			}
			var js string
			result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
				if name == "/input.js" {
					js = text
				}
				return nil
			}})
			if js == "" || result.EmitSkipped || len(result.Diagnostics) != 0 {
				t.Fatal(result)
			}
			jstest.SkipIfNoNodeJS(t)
			out, err := exec.CommandContext(t.Context(), "node", "-e", js+"\n"+tc.run).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != tc.want {
				t.Fatalf("node: %v, got %q, want %q", err, out, tc.want)
			}
		})
	}
}

func TestSoundAssumptions(t *testing.T) {
	t.Parallel()
	const source = `/* @sound assume pkg */
import {read} from "pkg";
declare function native(): string;
export const text: string = read() + native();`
	p := soundFiles(map[string]string{
		"/input.ts":                    source,
		"/node_modules/pkg/index.d.ts": `export declare function read(): string;`,
	}, core.TSTrue)
	if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
		t.Fatal(ds)
	}
	var sites []string
	for _, d := range p.SoundAssumptions() {
		if d.File().FileName() == "/input.ts" {
			sites = append(sites, source[d.Pos():d.End()])
		}
	}
	if !slices.Equal(sites, []string{`"pkg"`, `declare function native(): string;`}) {
		t.Fatalf("unaccounted boundaries: %q", sites)
	}
	if result, err := p.EmitChecked(t.Context()); err == nil || result != nil {
		t.Fatal("unchecked producer accepted")
	}
	if ds := soundProgram(`export const answer = 42;`, core.TSTrue).SoundAssumptions(); len(ds) != 0 {
		t.Fatal(ds)
	}
}

func TestSoundCheckedEmit(t *testing.T) {
	t.Parallel()
	const library = `export function join(data: string, /* @sound requires split data; returns data */ k: number): string {
  const left = data.slice(0, k);
  const right = data.slice(k);
  return left + right;
}`
	const client = `import { join } from "./parts.js";
export function decode(payload: { readonly text: string }, close: () => void, k: number): string {
  try {
    const data = payload.text;
    if (Number.isSafeInteger(k) && k >= 0 && k <= data.length) return join(data, k);
    throw "bounds";
  } finally { close(); }
}`
	makeProgram := func(parts string) *compiler.Program {
		return soundFiles(map[string]string{"/input.ts": client, "/parts.ts": parts}, core.TSTrue)
	}
	p := makeProgram(library)
	result, err := p.EmitChecked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ReplaySoundEmit(t.Context(), *result); err != nil {
		t.Fatal(err)
	}
	if len(result.Proofs) != 2 {
		t.Fatalf("expected split and reassembly evidence, got %v", result.Proofs)
	}
	for i := range result.Proofs {
		corrupt := *result
		corrupt.Proofs = slices.Clone(result.Proofs)
		corrupt.Proofs[i].Premises = nil
		if p.ReplaySoundEmit(t.Context(), corrupt) == nil {
			t.Fatalf("missing premises accepted for %s", result.Proofs[i].Goal)
		}
		t.Logf("%s:%d: %s from %v", result.Proofs[i].File, result.Proofs[i].Site, result.Proofs[i].Goal, result.Proofs[i].Premises)
	}
	dir := t.TempDir()
	for file, content := range result.JavaScript {
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(file)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"type":"module"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("runtime", func(t *testing.T) {
		t.Parallel()
		jstest.SkipIfNoNodeJS(t)
		cmd := exec.CommandContext(t.Context(), "node", "--input-type=module", "-e", `import {decode} from "./input.js";
for (const data of ["", "a", "🌱", "AB", "x".repeat(8192)]) {
  for (const k of [-1, 0, 0.5, 1, data.length, data.length + 1]) {
    let reads = 0, closes = 0;
    const payload = { get text() { reads++; return data; } };
    const valid = Number.isSafeInteger(k) && 0 <= k && k <= data.length;
    try {
      const output = decode(payload, () => { closes++; }, k);
      if (!valid || output !== data) throw new Error("invalid result");
    } catch (e) { if (valid || e !== "bounds") throw e; }
    if (reads !== 1 || closes !== 1) throw new Error("invalid trace");
  }
}`)
		cmd.Dir = dir
		if output, runErr := cmd.CombinedOutput(); runErr != nil {
			t.Fatalf("packet round trip: %v %s", runErr, output)
		}
	})
	for _, tc := range []struct{ file, good, bad string }{
		{"/parts.js", "left + right", "right + left"},
		{"/input.js", "payload.text", "payload.text + payload.text"},
		{"/input.js", "close();", ""},
		{"/input.js", "close();", "close(); close();"},
		{"/input.js", "throw \"bounds\"", "return \"bounds\""},
		{"/input.js", "data.length", "data?.length"},
		{"/input.js", "k >= 0", "k >= 00"},
		{"/input.js", "return join", "return\njoin"},
		{"/input.js", "function decode", "function *decode"},
		{"/parts.js", "const left", "let left"},
	} {
		original := result.JavaScript[tc.file]
		changed := strings.Replace(original, tc.good, tc.bad, 1)
		if changed == original {
			t.Fatalf("missing %q: %s", tc.good, original)
		}
		result.JavaScript[tc.file] = changed
		if err := p.ReplaySoundEmit(t.Context(), *result); err == nil {
			t.Fatalf("stale evidence accepted: %s", changed)
		}
		if next, err := p.CheckSoundEmit(t.Context(), result.JavaScript); next != nil || err == nil {
			t.Fatalf("issued replacement evidence for %s", changed)
		}
		result.JavaScript[tc.file] = original
	}
	if err := makeProgram(library+"\n").ReplaySoundEmit(t.Context(), *result); err == nil {
		t.Fatal("accepted changed dependency")
	}
	if _, err := makeProgram(strings.Replace(library, "left + right", "42", 1)).EmitChecked(t.Context()); err == nil {
		t.Fatal("issued evidence despite invalid source")
	}
	if _, err := makeProgram(strings.Replace(library, "left + right", "right + left", 1)).EmitChecked(t.Context()); err == nil {
		t.Fatal("issued evidence for a producer violating the order contract")
	}
	if _, err := makeProgram(library + "\nexport class State {}").EmitChecked(t.Context()); err == nil {
		t.Fatal("issued evidence for unsupported syntax")
	}
}

const vectorRoundTrip = `export function restore<T>(/* @sound requires dense */ data: readonly T[], /* @sound requires split data; returns data */ k: number) {
  const [a,b] = take(data,k);
  if (a.length + b.length <= 4294967295) return cat(a,b);
  throw "bounds";
}`

func TestSoundVectorReplay(t *testing.T) {
	t.Parallel()
	const client = `import { take, cat, packetOf } from "./parts.js";
export function join(data: string, k: number) {
  const xs = Object.freeze(data.split(""));
  if (Number.isSafeInteger(k) && k >= 0 && k <= xs.length) {
    const [a,b] = take(xs,k);
    if (a.length + b.length <= 4294967295) {
      const result = cat(a,b);
      return packetOf(result, a.length + b.length);
    }
  }
  throw "bounds";
}`
	p := soundFiles(map[string]string{"/parts.ts": vectorLibrary, "/input.ts": client + "\n" + vectorRoundTrip}, core.TSTrue)
	result, err := p.EmitChecked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ReplaySoundEmit(t.Context(), *result); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range [][3]string{
		{"/input.js", "return cat(a, b)", "return cat(b, a)"},
		{"/parts.js", "...xs, ...ys", "...ys, ...xs"},
		{"/parts.js", "Object.freeze(xs.slice(k))", "xs.slice(k)"},
		{"/input.js", "4294967295", "4294967296"},
	} {
		file, from, to := mutation[0], mutation[1], mutation[2]
		js := result.JavaScript[file]
		result.JavaScript[file] = strings.Replace(js, from, to, 1)
		if _, err := p.CheckSoundEmit(t.Context(), result.JavaScript); err == nil {
			t.Fatalf("expected rejection for %s -> %s in %s", from, to, js)
		}
		result.JavaScript[file] = js
	}
}

func TestSoundPacketReplay(t *testing.T) {
	t.Parallel()
	const library = `export function packet(data: string, /* @sound requires length data; returns packet */ n: number) {
  return [n, data] as const;
}
export function split(data: string, /* @sound requires split data; returns parts */ k: number) {
  return [data.slice(0, k), data.slice(k)] as const;
}`
	const client = `import { packet, split } from "./parts.js";
export function rejoin(data: string, /* @sound requires split data; returns data */ k: number) {
  const [head, tail] = split(data,k);
  return head + tail;
}
export function decode(input: string) {
  const [size, text] = packet(input,input.length);
  if (size > 0) return rejoin(text,size);
  return "";
}
export function last(input: string) {
  const [size, text] = packet(input, input.length);
  if (size > 0) return text[size - 1];
  return "";
}`
	p := soundFiles(map[string]string{"/parts.ts": library, "/input.ts": client}, core.TSTrue)
	result, err := p.EmitChecked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Proofs) != 8 {
		t.Fatal(result.Proofs)
	}
	if err = p.ReplaySoundEmit(t.Context(), *result); err != nil {
		t.Fatal(err)
	}
	evidence, err := json.Marshal(result.Proofs)
	if err != nil {
		t.Fatal(err)
	}
	ordinary := soundFiles(map[string]string{"/parts.ts": library, "/input.ts": client}, core.TSFalse)
	emit := ordinary.Emit(t.Context(), compiler.EmitOptions{
		EmitOnly: compiler.EmitOnlyJs,
		WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			if checked, ok := result.JavaScript[name]; !ok || checked != text {
				t.Errorf("%s: changed runtime output", name)
			}
			return nil
		},
	})
	if emit.EmitSkipped || len(emit.Diagnostics) != 0 || len(emit.EmittedFiles) != len(result.JavaScript) {
		t.Fatal(emit)
	}
	t.Logf("%d bytes of JSON derivations + %d bytes of identity, %d bytes of identical JS", len(evidence), len(result.Identity), len(result.JavaScript["/parts.js"])+len(result.JavaScript["/input.js"]))
	for _, proof := range result.Proofs {
		t.Logf("%s:%d: %s from %v", proof.File, proof.Site, proof.Goal, proof.Premises)
	}
	for _, tc := range []struct{ path, before, after string }{
		{"/parts.js", "[n, data]", "[n + 1, data]"},
		{"/parts.js", "data.slice(k)", "data.slice(0, k)"},
		{"/input.js", "head + tail", "tail + head"},
		{"/input.js", "[size, text]", "[text, size]"},
		{"/input.js", "text[size - 1]", "text[size]"},
	} {
		before := result.JavaScript[tc.path]
		result.JavaScript[tc.path] = strings.Replace(before, tc.before, tc.after, 1)
		if result.JavaScript[tc.path] == before {
			t.Fatalf("did not perturb %s in %s", tc.before, before)
		}
		if _, err := p.CheckSoundEmit(t.Context(), result.JavaScript); err == nil {
			t.Fatalf("accepted %s in %s", tc.after, tc.path)
		}
		result.JavaScript[tc.path] = before
	}
}

func TestSoundRefinementReplay(t *testing.T) {
	t.Parallel()
	const code = `export function divide(n: number, /* @sound requires finite nonzero */ d: number) { return n / d; }
export function lookup(xs: string, /* @sound requires index xs */ i: number) { return xs[i]; }
export function use(xs: string, d: number, i: number) {
  divide(i, 0.25);
  lookup("😀", 1);
  if (Number.isFinite(d) && d !== 0) divide(i, d);
  if (Number.isFinite(d) && (d < 0 || d > 0)) divide(i, d);
  if (Number.isSafeInteger(i) && 0 < i && i <= xs.length) return lookup(xs,i-1);
  if (Number.isSafeInteger(i) && i >= 0 && i < xs.length) return lookup(xs, i);
  return "";
}`
	p := soundProgram(code, core.TSTrue)
	result, err := p.EmitChecked(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Proofs) != 7 {
		t.Fatal(result.Proofs)
	}
	if err := p.ReplaySoundEmit(t.Context(), *result); err != nil {
		t.Fatal(err)
	}
	for _, proof := range result.Proofs {
		if len(proof.Premises) == 0 {
			t.Fatal(proof)
		}
		for i := range proof.Premises {
			proof.Premises[i]++
			if err := p.ReplaySoundEmit(t.Context(), *result); err == nil {
				t.Fatalf("accepted a substituted premise: %v", proof)
			}
			proof.Premises[i]--
		}
	}
	result.Proofs = nil
	if p.ReplaySoundEmit(t.Context(), *result) == nil {
		t.Fatal("accepted an empty proof with the original hash")
	}
}

func TestSoundModuleCycle(t *testing.T) {
	t.Parallel()
	program := func(body string) *compiler.Program {
		return soundFiles(map[string]string{
			"/input.ts": `import { text } from "./other"; export const id = 1; ` + body,
			"/other.ts": `import { id } from "./input"; export const text = "ok"; export function read() { return id; }`,
		}, core.TSTrue)
	}
	if ds := soundProgramDiagnostics(t, program(`export function label() { return text.length; }`)); len(ds) != 0 {
		t.Fatal(ds)
	}
	checkSoundRejection(t, program(`export const label = text.length;`), 100080, "text.length")
	checkSoundRejection(t, program(`function read() { return text.length; } export const label = read();`), 100080, "text.length")
	checkSoundRejection(t, program(`import * as ns from "./other"; export const label = ns.text.length;`), 100080, "ns.text")
	checkSoundRejection(t, program(`const label = (() => text.length)();`), 100080, "text.length")
	checkSoundRejection(t, program(`await 0; export const label = text.length;`), 100080, "text.length")
	checkSoundRejections(t, program(`export interface I { readonly [text]: string; }
declare class D { readonly [text]: string; }
export abstract class A { abstract [text](): void; }
export class C { declare readonly [text]: string; }`))
	checkSoundRejection(t, program(`export class C { readonly [text] = "ok"; }`), 100080, "text]")
	checkSoundRejection(t, program(`export abstract class A { [text]() {} }`), 100080, "text]")
	const accessor = `const o = { get v() { return text.length; }, set v(n: number) { text.slice(n); } }; `
	checkSoundRejections(t, program(accessor+`export function later() { return o.v; }`))
	checkSoundRejection(t, program(accessor+`export const n = o.v;`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`export const n = o["v"];`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`const key = "v"; export const n = o[key];`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`export const { v } = o;`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`export const copy = { ...o };`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`let v: number; ({ v } = o);`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`const k = "v"; let x: number; ({ [k]: x } = o);`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`let out: object; ({ ...out } = o);`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`const view: { readonly v: number } = o; export const n = view.v;`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`const view: { readonly v: number } = o; export const { v } = view;`), 100080, "text.length")
	checkSoundRejections(t, program(`const o = { get v() { return text.length; }, other: 1 };
const view: { readonly other: number } = o;
const k = "other"; let x: number; ({ [k]: x } = view); export const n = view.other;`))
	checkSoundRejection(t, program(accessor+`export const n = Reflect.get(o, "v");`), 100080, "text.length")
	checkSoundRejections(t, program(accessor+`Reflect.set(o, "v", 1);`), soundRejection{"/input.ts", 100080, "text.slice"}, soundRejection{"/input.ts", 100093, "Reflect.set"})
	checkSoundRejection(t, program(`const o = { get v() { return text.length; } }; export const n = JSON.stringify(o);`), 100080, "text.length")
	checkSoundRejection(t, program(accessor+`o.v = 1;`), 100080, "text.slice")
	checkSoundRejections(t, program(accessor+`o.v++;`), soundRejection{"/input.ts", 100080, "text.length"}, soundRejection{"/input.ts", 100080, "text.slice"})
	checkSoundRejection(t, program(`export const n = ({ read() { return text.length; } }).read();`), 100080, "text.length")
	checkSoundRejection(t, program(`class C { static read() { return text.length; } } export const n = C.read();`), 100080, "text.length")
	checkSoundRejection(t, program(`const f = () => text.length; export const n = f.call(undefined);`), 100080, "text.length")
	checkSoundRejection(t, program(`const f = () => text.length; export const n = f["call"](undefined);`), 100080, "text.length")
	checkSoundRejection(t, program(`const f = () => text.length; const g = f.bind(undefined); export const n = g();`), 100080, "text.length")
	checkSoundRejection(t, program("const f = (s: TemplateStringsArray) => text.length; export const n = f`ok`;"), 100080, "text.length")
	for _, verbatim := range []core.Tristate{core.TSFalse, core.TSTrue} {
		for _, clause := range []string{"import {type T, type U}", "export {type T}", "import {}", "export {}", "import {type T, f}", "export {type T, f}"} {
			lib := clause + ` from "./input.js"; export const text = "ok";`
			if clause == "import {type T, f}" {
				lib += ` export function read() { return f(); }`
			}
			p := soundProject(map[string]string{
				"/input.ts": `import { text } from "./lib.js"; export type T = string; export type U = number; export function f() {} export const n = text.length;`,
				"/lib.ts":   lib,
			}, []string{"/input.ts", "/lib.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Module: core.ModuleKindESNext, VerbatimModuleSyntax: verbatim, Sound: core.TSTrue, Strict: core.TSTrue,
			})
			if verbatim.IsTrue() || strings.Contains(clause, ", f") {
				checkSoundRejection(t, p, 100080, "text.length")
			} else {
				checkSoundRejections(t, p)
			}
		}
	}
}

const registryRead = `
function read(pair: readonly [typeof a, string] | readonly [typeof b, number]): string {
  const [key, value] = pair;
  if (key === a) return value;
  return "miss";
}
export const result: string = read([b, 42] as const);`

func TestSoundSeparateCompilation(t *testing.T) {
	t.Parallel()
	const cycleInput = `import { text } from "./lib.js"; export type T = string; `
	const cycleBack = `import "./input.js"; `
	const cycleText = `export const text = "ok";`
	const cycleRead = cycleText + ` export function read() { return text.length; }`
	for _, tc := range []struct {
		name, input, safe, unsafe, site string
	}{
		{"import", cycleInput + `export const n = text.length;`, `import type { T } from "./input.js"; ` + cycleText, `import { type T } from "./input.js"; ` + cycleText, "text.length"},
		{"export", cycleInput + `export const n = text.length;`, `export type { T } from "./input.js"; ` + cycleText, `export { type T } from "./input.js"; ` + cycleText, "text.length"},
		{"namespace", cycleInput + `export const n = text.length;`, `import type * as M from "./input.js"; ` + cycleText, `import * as M from "./input.js"; ` + cycleText, "text.length"},
		{"side-effect", cycleInput + `export const n = text.length;`, `export type * from "./input.js"; ` + cycleText, cycleBack + cycleText, "text.length"},
		{"shorthand", cycleInput + `export const o = { text };`, cycleText, cycleBack + cycleText, "text }"},
		{"destructured", cycleInput + `export const n = text.length;`, `export const { text } = { text: "ok" };`, cycleBack + `export const { text } = { text: "ok" };`, "text.length"},
		{"default", `import text from "./lib.js"; export const n = text.length;`, `export default "ok";`, cycleBack + `export default "ok";`, "text.length"},
		{"redirect", cycleInput + `export const n: number = text.length; export const orig = "ok";`, cycleText, `export { orig as text } from "./input.js";`, "text.length"},
		{"alias", `import { read } from "./lib.js"; const f = read; export const n = f();`, cycleRead, cycleBack + cycleRead, "read;"},
		{"call", `import { read } from "./lib.js"; export const n = read.call(undefined);`, cycleRead, cycleBack + cycleRead, "read.call"},
		{"tagged-callback", cycleInput + "function run(parts: TemplateStringsArray, f: () => string) { return f(); } function read() { return text; } export const n = run`${read}`;", cycleText, cycleBack + cycleText, "text;"},
		{"member", `import { read } from "./lib.js"; const o = { read }; export const n = o.read();`, cycleRead, cycleBack + cycleRead, "read }"},
		{"base", `import { Base } from "./lib.js"; export class Sub extends Base {}`, `export class Base {}`, cycleBack + `export class Base {}`, "Base {"},
		{"method", cycleInput + `export const o = { [text]() {} };`, cycleText, cycleBack + cycleText, "text]"},
		{"class", cycleInput + `export class C { [text]() {} }`, cycleText, cycleBack + cycleText, "text]"},
	} {
		t.Run("cycle-"+tc.name, func(t *testing.T) {
			t.Parallel()
			program := func(lib string) *compiler.Program {
				return soundProject(map[string]string{"/input.ts": tc.input, "/lib.ts": lib}, []string{"/input.ts", "/lib.ts"}, &core.CompilerOptions{
					Target: core.ScriptTargetES2022, Module: core.ModuleKindESNext, VerbatimModuleSyntax: core.TSTrue, Sound: core.TSTrue, Strict: core.TSTrue,
				})
			}
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				checkSoundRejections(t, program(tc.safe))
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				checkSoundRejection(t, program(tc.unsafe), 100080, tc.site)
			})
		})
	}
	checkClient := func(t *testing.T, lib, input string, expected ...soundRejection) {
		t.Helper()
		checkSoundRejections(t, soundFiles(map[string]string{"/lib.ts": lib, "/input.ts": input}, core.TSTrue), expected...)
		p := soundProject(map[string]string{"/lib.ts": lib}, []string{"/lib.ts"}, &core.CompilerOptions{
			Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, Declaration: core.TSTrue,
		})
		checkSoundRejections(t, p)
		client := map[string]string{"/input.ts": input}
		result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			client[name] = text
			return nil
		}})
		if result.EmitSkipped || len(result.Diagnostics) != 0 || client["/lib.d.ts"] == "" || client["/lib.js"] == "" {
			t.Fatal(result)
		}
		checkSoundRejections(t, soundFiles(client, core.TSTrue), expected...)
	}
	t.Run("live-binding", func(t *testing.T) {
		t.Parallel()
		const lib = `export let state: { kind: "on"; value: string } | { kind: "off" } = { kind: "on", value: "x" };
export function reset() { state = { kind: "off" }; }`
		const input = `import { state, reset } from "./lib.js";
function getOn(): "on" { reset(); return "on"; }
function isOn(s: typeof state) { reset(); return s.kind === "on"; }
`
		checkClient(t, lib, input+`function read(flag: boolean) {
  const kind = state.kind;
  let n = 0;
  if (flag) n = 1;
  if (kind === "on") return state.value.length + n;
}
if (state.kind === "on") {
  const v = state.value;
  reset();
  v.length;
  if (state.kind === "on") state.value.length;
}
const { kind } = state;
if (kind === "on") state.value.length;
const copy = state;
if (isOn(copy)) copy.value.length;
let local = state;
function refresh() { local = state; }
if (isOn(local)) local.value.length;
class View {
  current = state;
  read(): typeof this.current { return this.current; }
}
switch (state.kind) { case "off": break; default: state.value.length; }
if (getOn() === state.kind) state.value.length;`)
		missing := soundRejection{"/input.ts", 2339, "value.length"}
		checkClient(t, lib, input+`if (state.kind === "on") { reset(); state.value.length; }`, missing)
		checkClient(t, lib, input+`const { kind } = state; reset(); if (kind === "on") state.value.length;`, missing)
		checkClient(t, lib, input+`if (state.kind === getOn()) state.value.length;`, missing)
		checkClient(t, lib, input+`switch (state.kind) { case getOn(): state.value.length; break; default: break; }`, missing)
		checkClient(t, lib, input+`function getOff(): "off" { reset(); return "off"; }
switch (state.kind) { default: state.value.length; break; case getOff(): break; }`, missing)
		checkClient(t, lib, input+`if (isOn(state)) state.value.length;`, missing)
		checkClient(t, lib, input+"function tag(parts: TemplateStringsArray) { reset(); }\n"+
			"if (state.kind === 'on') { tag`x`; state.value.length; }", missing)
		checkClient(t, lib, `import * as lib from "./lib.js";
function* read() { if (lib.state.kind === "on") { yield 1; return lib.state.value.length; } }`, missing)
		const classes = `export class Ready { value = "x"; }
class Idle { other = true; }
export let state: Ready | Idle = new Ready();
export function readyClass() { state = new Idle(); return Ready; }`
		const client = `import { state, readyClass } from "./lib.js"; `
		checkClient(t, classes, client+`if (state instanceof readyClass()) state.value.length;`, missing)
		checkClient(t, classes, client+`const Ready = readyClass(); if (state instanceof Ready) state.value.length;`)
	})
	t.Run("live-string", func(t *testing.T) {
		t.Parallel()
		const lib = `export let text: string = "on"; export const fixed: string = text; export function reset() { text = "off"; }`
		const input = `import { text as current, fixed } from "./lib.js"; `
		checkClient(t, lib, input+`async function read() { if (current === "on") { await 1; const v: "on" = current; } }`,
			soundRejection{"/input.ts", 2322, "v: "})
		checkClient(t, lib, input+`async function read() {
  if (current === "on") { const copy = current; await 1; const v: "on" = copy; }
  if (fixed === "on") { await 1; const v: "on" = fixed; }
}`)
	})
	t.Run("registry-key", func(t *testing.T) {
		t.Parallel()
		const input = `import { a } from "./lib.js"; const b = Symbol.for("*/");` + registryRead
		checkClient(t, `export const a = Symbol.for("other");`, input)
		checkClient(t, `export const /* @sound registry "*\x2f" */ a = Symbol("*/");`, input)
		checkClient(t, `export const a = Symbol.for("*/");`, input, soundRejection{"/input.ts", 2322, "return value"})
		checkClient(t, `export const a: (unique symbol) = Symbol.for("*/");`, input, soundRejection{"/input.ts", 2322, "return value"})
	})
	t.Run("registry-local-name", func(t *testing.T) {
		t.Parallel()
		p := soundProject(map[string]string{
			"/other.ts": `export const a = Symbol.for("key");`,
			"/lib.ts":   `export const k = Symbol.for("key"); export const box = { [k]: 1 }; export const pair = [k] as const;`,
		}, []string{"/other.ts", "/lib.ts"}, &core.CompilerOptions{
			Target: core.ScriptTargetES2022, Sound: core.TSTrue, Declaration: core.TSTrue, SingleThreaded: core.TSTrue,
		})
		checkSoundRejections(t, p)
		client := map[string]string{"/input.ts": `import { box, pair } from "./lib.js"; export const n: number = box[pair[0]];`}
		result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			if name == "/lib.d.ts" || name == "/lib.js" {
				client[name] = text
			}
			return nil
		}})
		if result.EmitSkipped || len(result.Diagnostics) != 0 {
			t.Fatal(result)
		}
		checkSoundRejections(t, soundFiles(client, core.TSTrue))
	})
	t.Run("tagged-callback", func(t *testing.T) {
		t.Parallel()
		const tag = `export function run(parts: TemplateStringsArray, f: () => string) `
		const input = `import { run } from "./lib";
function read() { return text; }
` + "run`${read}`;" + `
const text = "ok";`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkClient(t, tag+`{ return () => f(); }`, input)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkClient(t, tag+`{ return f(); }`, input, soundRejection{"/input.ts", 100080, "run`${read}`"})
		})
	})
	t.Run("filter", func(t *testing.T) {
		t.Parallel()
		const input = `import { type Box, use } from "./lib";
const box: Box<string> = { data: ["ok"] };
const view: Box<unknown> = box; use(view); box.data[0]?.toUpperCase();`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkClient(t, `export interface Box<T> { readonly data: readonly [T, ...T[]] }
export function use(view: Box<unknown>) { return view.data[0]; }`, input)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkClient(t, `export interface Box<T> { readonly data: Array<T> }
export function use(view: Box<unknown>) { view.data[0] = 42; }`, input, soundRejection{"/input.ts", 2322, "view:"})
		})
	})
	t.Run("own", func(t *testing.T) {
		t.Parallel()
		const input = `import { type Dict, use } from "./lib";
const d: Dict<string> = { x: "ok" };
const view: Dict<unknown> = d; use(view);
function read(k: string) { if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("x");`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkClient(t, `export interface Dict<T> { readonly [key: string]: T }
export function use(view: Dict<unknown>) { return view.x; }`, input)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkClient(t, `export interface Dict<T> { [key: string]: T }
export function use(view: Dict<unknown>) { view.x = 42; }`, input, soundRejection{"/input.ts", 2322, "view:"})
		})
	})
	t.Run("own-declaration", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, modifier, action string, expected ...soundRejection) {
			t.Helper()
			for _, shape := range []string{"[key: string]", "[K in string]"} {
				files := map[string]string{
					"/lib.d.ts": `export type Dict<T> = { ` + modifier + shape + `: T };`,
					"/input.ts": `import type { Dict } from "./lib";
const d: Dict<string> = { x: "ok" };
function use(view: Dict<unknown>) { ` + action + ` }
use(d);
function read(k: string) { if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("x");`,
				}
				checkSoundRejections(t, soundFiles(files, core.TSTrue), expected...)
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, "readonly ", "return view.x;")
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, "", "view.x = 42;", soundRejection{"/input.ts", 2345, "d);"})
		})
	})
	t.Run("own-wrapper", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, modifier, action string, expected ...soundRejection) {
			t.Helper()
			for _, annotation := range []string{"", "out "} {
				files := map[string]string{
					"/lib.d.ts": `export interface Box<` + annotation + `T> { readonly data: { ` + modifier + `[key: string]: T } }`,
					"/input.ts": `import type { Box } from "./lib";
const d: Record<string, string> = { x: "ok" };
const a: Box<string> = { data: d };
const b: Box<unknown> = a; ` + action + `
function read(k: string) { if (Object.hasOwn(d, k)) return d[k].toUpperCase(); } read("x");`,
				}
				checkSoundRejections(t, soundProject(files, []string{"/input.ts"}, &core.CompilerOptions{
					Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, SkipLibCheck: core.TSTrue,
				}), expected...)
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, "readonly ", `void b.data.x;`)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, "", `b.data.x = 42;`, soundRejection{"/input.ts", 2322, "b:"})
		})
	})
	t.Run("dictionary", func(t *testing.T) {
		t.Parallel()
		const input = `import { build, held } from "./lib.ts";
const make: (n: number) => { [key: string]: unknown } = build;
make(1).pattern = 42; held.pattern.toUpperCase();`
		check := func(t *testing.T, lib string, expected ...soundRejection) {
			t.Helper()
			checkSoundRejections(t, soundProject(map[string]string{
				"/lib.ts":   `export const held = { pattern: "ok" }; export const build = (n: number) => ` + lib + `;`,
				"/input.ts": input,
			}, []string{"/input.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, RewriteRelativeImportExtensions: core.TSTrue,
			}), expected...)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, `({ pattern: held.pattern })`)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, `held`, soundRejection{"/input.ts", 2322, "make:"})
		})
	})
	t.Run("choice", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, spec string, expected ...soundRejection) {
			t.Helper()
			files := map[string]string{
				"/lib.ts": `const constant = <T>(x: T) => () => x;
export const noop: () => void = constant(undefined);`,
				"/lib.js": `export const noop = (s = "ok") => s.toUpperCase();`,
				"/input.ts": `import { noop } from "` + spec + `";
function run(flag: boolean) { const fn = flag ? noop : (n: number) => {}; fn(42); } run(true);`,
			}
			checkSoundRejections(t, soundProject(files, []string{"/input.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Strict: core.TSTrue, Sound: core.TSTrue, RewriteRelativeImportExtensions: core.TSTrue,
			}), expected...)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, "./lib.ts")
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, "./lib.js", soundRejection{"/input.ts", 100093, "42);"})
		})
	})
	t.Run("spread", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, fields string, expected ...soundRejection) {
			t.Helper()
			const lib = `const bad: () => string = (tail = "ok") => tail.toUpperCase();
const options: { readonly f?: typeof bad } = { f: bad };
export const out = { `
			const input = `import { out } from "./lib"; out.f(42);`
			checkClient(t, lib+fields+` };`, input, expected...)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, `...options, f: (n: number) => "ok"`)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, `f: (n: number) => "ok", ...options`, soundRejection{"/input.ts", 100093, "42);"})
		})
	})
	for _, test := range []struct{ name, binding, value string }{
		{"accum-named", "{ pair }", "pair"},
		{"accum-namespace", "* as lib", "lib.pair"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			check := func(t *testing.T, spec string, expected ...soundRejection) {
				t.Helper()
				for _, lib := range []string{
					`export function pair(s: number, x: number) { return "ok"; }`,
					`export const pair = (s: number, x: number) => "ok";`,
				} {
					files := map[string]string{
						"/lib.ts": lib,
						"/lib.js": `export const pair = (s, x, tail = "ok") => tail.toUpperCase();`,
						"/input.ts": `import ` + test.binding + ` from "` + spec + `";
const step = (f: (s: number, x: number, i: number) => string) => f(1, 2, 3);
step(` + test.value + `);`,
					}
					checkSoundRejections(t, soundProject(files, []string{"/input.ts"}, &core.CompilerOptions{
						Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, RewriteRelativeImportExtensions: core.TSTrue,
					}), expected...)
				}
			}
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				check(t, "./lib.ts")
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				check(t, "./lib.js", soundRejection{"/input.ts", 2345, test.value + ");"})
			})
		})
	}
	t.Run("accum", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, call string, expected ...soundRejection) {
			t.Helper()
			const lib = `export const pair = (s: number, x: number) => "ok"; export type Pair = typeof pair;`
			const declarations = `export declare const pair: (s: number, x: number) => string; export type Pair = typeof pair;`
			const client = `import type { Pair } from "./lib.js";
const step = (f: (s: number, x: number, i: number) => string) => f(1, 2, 3);
const suffix = (s: number, x: number, tail = "ok") => tail.toUpperCase();
function run(f: Pair) { return `
			for name, content := range map[string]string{"/lib.ts": lib, "/lib.d.ts": declarations} {
				files := map[string]string{name: content, "/input.ts": client + call + `; } run(suffix);`}
				for _, roots := range [][]string{{name, "/input.ts"}, {"/input.ts", name}} {
					checkSoundRejections(t, soundProject(files, roots, &core.CompilerOptions{
						Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue,
					}), expected...)
				}
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, `step((s, x) => f(s, x))`)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, "step(f)", soundRejection{"/input.ts", 2345, "f);"})
		})
	})
	t.Run("executor", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, declarations, result, value string, expected ...soundRejection) {
			t.Helper()
			files := map[string]string{
				"/lib.d.ts": `export {}; declare global { ` + declarations + ` }`,
				"/input.ts": `import type {} from "./lib.js";
function listen(done: (n: number) => void): ` + result + ` { done(42); return ` + value + `; }
function run() { return new Promise<number>(resolve => { listen(resolve); }); }`,
			}
			for _, roots := range [][]string{{"/lib.d.ts", "/input.ts"}, {"/input.ts", "/lib.d.ts"}} {
				p := soundProject(files, roots, &core.CompilerOptions{
					Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, SkipLibCheck: core.TSTrue,
				})
				checkSoundRejections(t, p, expected...)
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, "interface Promise<T> { readonly label?: string }", "() => void", "() => {}")
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			want := soundRejection{"/input.ts", 2322, "return Promise.reject"}
			check(t, "interface Promise<T> { (): void }", "() => void", `Promise.reject("lost")`, want)
			check(t, "interface Promise<T> { new(): object }", "new () => object", `Promise.reject("lost")`, want)
			check(t, "interface Promise<T> extends Callable {} interface Callable { (): void }", "() => void", `Promise.reject("lost")`, want)
		})
	})
	t.Run("widening", func(t *testing.T) {
		t.Parallel()
		const mutable = `export function read(full: boolean) { return full ? { tag: "full" as const, value: 1 } : { tag: "empty" as const }; }`
		const frozen = `export function read(full: boolean) { return full ? { tag: "full", value: 1 } as const : { tag: "empty" } as const; }`
		check := func(t *testing.T, first, second string, expected ...soundRejection) {
			t.Helper()
			files := map[string]string{"/first.ts": first, "/lib.ts": second}
			for _, roots := range [][]string{{"/first.ts", "/lib.ts"}, {"/lib.ts", "/first.ts"}} {
				for _, count := range []int{1, 4} {
					p := soundProject(files, roots, &core.CompilerOptions{
						Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, Declaration: core.TSTrue, Checkers: &count,
					})
					checkSoundRejections(t, p)
					client := map[string]string{"/input.ts": `import { read } from "./lib"; const row = read(false); if (row.tag === "empty") delete row.value;`}
					result := p.Emit(t.Context(), compiler.EmitOptions{
						TargetSourceFiles: []*ast.SourceFile{p.GetSourceFile("/lib.ts")},
						WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
							client[name] = text
							return nil
						},
					})
					if result.EmitSkipped || len(result.Diagnostics) != 0 || client["/lib.d.ts"] == "" {
						t.Fatal(result)
					}
					checkSoundRejections(t, soundFiles(client, core.TSTrue), expected...)
				}
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, frozen, mutable)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, mutable, frozen, soundRejection{"/input.ts", 2704, "row.value"})
		})
	})
	t.Run("variance", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, member string, expected ...soundRejection) {
			t.Helper()
			files := map[string]string{
				"/lib.ts":   `export interface Cell<out T, E> { readonly error: E; ` + member + ` }`,
				"/input.ts": `import type { Cell } from "./lib"; export interface Filter<out A, B> { (): Cell<A, B> }`,
			}
			for _, roots := range [][]string{{"/input.ts", "/lib.ts"}, {"/lib.ts", "/input.ts"}} {
				for _, count := range []int{1, 2, 4} {
					p := soundProject(files, roots, &core.CompilerOptions{
						Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, Checkers: &count,
					})
					checkSoundRejections(t, p, expected...)
				}
			}
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			check(t, `readonly value: T`)
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			check(t, `readonly put: (v: T) => void`, soundRejection{"/lib.ts", 2636, "out T"})
		})
	})
	t.Run("discard", func(t *testing.T) {
		t.Parallel()
		const imported = `import { check as invoke } from "./lib.ts"; `
		const helper = `function finish(x: void | string) { if (x !== undefined) x.toUpperCase(); }
export function check(work: () => void, error?: string, ..._: never[]) { `
		const ignore = helper + `try { work(); } catch { if (error === undefined) throw Error(); } }`
		const call = imported + `invoke(() => 42);`
		for _, test := range []struct {
			name, good, bad, client, site string
		}{
			{"try", ignore, helper + `finish(work()); }`, call, "42);"},
			{"saved", ignore, helper + `const saved = work; finish(saved()); }`, call, "42);"},
			{"capture", ignore, helper + `return () => { work(); }; }`, call, "42);"},
			{"default", ignore, `export function check(work: () => void, result = work()) { return result; }`, call, "42);"},
			{"arguments", ignore, helper + `work(); return arguments; }`, call, "42);"},
			{
				"second", `export function check(n: number, work: (x: number) => void, ..._: never[]) { work(n); }`,
				`export function check(n: number, work: (x: number) => void, ..._: never[]) { return work(n); }`,
				imported + `invoke(1, n => n + 1);`, "n + 1",
			},
			{"union", ignore, helper + `return work(); }`, imported + `invoke(() => Math.random() ? "a" : 42);`, "Math.random()"},
			{"promise", ignore, helper + `return work(); }`, imported + `invoke(() => Promise.resolve(42));`, "Promise.resolve("},
		} {
			t.Run(test.name, func(t *testing.T) {
				t.Parallel()
				project := func(lib string) *compiler.Program {
					return soundProject(map[string]string{"/input.ts": test.client, "/lib.ts": lib}, []string{"/input.ts"},
						&core.CompilerOptions{Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, RewriteRelativeImportExtensions: core.TSTrue})
				}
				t.Run("accept", func(t *testing.T) {
					t.Parallel()
					if ds := soundProgramDiagnostics(t, project(test.good)); len(ds) != 0 {
						t.Fatal(ds)
					}
				})
				t.Run("reject", func(t *testing.T) {
					t.Parallel()
					checkSoundRejection(t, project(test.bad), 2322, test.site)
				})
			})
		}
		for _, spec := range []string{"./lib.js", "runner"} {
			t.Run("shadow-"+spec, func(t *testing.T) {
				t.Parallel()
				project := func(client string) *compiler.Program {
					const observed = `export function check(work) { const x = work(); if (x !== undefined) x.toUpperCase(); }`
					paths := &collections.OrderedMap[string, []string]{}
					paths.Set("runner", []string{"./lib.ts"})
					return soundProject(map[string]string{
						"/input.ts":                     `import { check } from "` + spec + `"; ` + client,
						"/lib.ts":                       ignore,
						"/lib.js":                       observed,
						"/node_modules/runner/index.js": observed,
					}, []string{"/input.ts"}, &core.CompilerOptions{Target: core.ScriptTargetES2022, Sound: core.TSTrue, Strict: core.TSTrue, Paths: paths})
				}
				t.Run("accept", func(t *testing.T) {
					t.Parallel()
					if ds := soundProgramDiagnostics(t, project(`check(() => { Math.abs(-42); });`)); len(ds) != 0 {
						t.Fatal(ds)
					}
				})
				t.Run("reject", func(t *testing.T) {
					t.Parallel()
					checkSoundRejection(t, project(`check(() => 42);`), 2322, "42);")
				})
			})
		}
	})
	t.Run("receiver", func(t *testing.T) {
		t.Parallel()
		const source = `export class Route<T> {
  constructor(public name: T) {}
  match(path: string): string { return String(this.name) + path; }
}
export const route = new Route("ok");
export const match = route.match;
export const bound = match.bind(route);
export function load() { return route.match; }`
		producer := soundProgram(source, core.TSTrue)
		if ds := soundProgramDiagnostics(t, producer); len(ds) != 0 {
			t.Fatal(ds)
		}
		files := map[string]string{}
		producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
			files[name] = text
			return nil
		}})
		client := func(body string, declaration bool) *compiler.Program {
			input := `import { route, match, bound, load } from "./router"; ` + body
			if declaration {
				return soundFiles(map[string]string{
					"/input.ts": input, "/router.d.ts": files["/input.d.ts"], "/router.js": files["/input.js"],
				}, core.TSTrue)
			}
			return soundFiles(map[string]string{"/input.ts": input, "/router.ts": source}, core.TSTrue)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			for _, declaration := range []bool{false, true} {
				if ds := soundProgramDiagnostics(t, client(`const f = route.match.bind(route); f("/"); route.match("/"); bound("/"); match.call(route, "/"); load().call(route, "/");`, declaration)); len(ds) != 0 {
					t.Fatal(ds)
				}
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			for _, declaration := range []bool{false, true} {
				checkSoundRejection(t, client(`const f = route.match; f("/");`, declaration), 2684, `f("/")`)
				checkSoundRejection(t, client(`match("/");`, declaration), 2684, `match("/")`)
				checkSoundRejection(t, client(`load()("/");`, declaration), 2684, `load()("/")`)
			}
		})
	})
	t.Run("formatter", func(t *testing.T) {
		t.Parallel()
		project := func(field string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts": `import * as net from "./net.js";
interface View { readonly address: string }
const format = (x: View) => net.render(x.address);
const proto = { toString(this: View) { return format(this); } };
String(Object.assign(Object.create(proto), { address: ` + field + ` }));`,
				"/net.ts": `export const render = (s: string) => s.toUpperCase();`,
			}, core.TSTrue)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			if ds := soundProgramDiagnostics(t, project(`"host"`)); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkSoundRejection(t, project("42"), 100093, "Object.assign")
		})
	})
	t.Run("prototype-spread", func(t *testing.T) {
		t.Parallel()
		project := func(source string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts": `import * as lib from "./lib.js";
const proto = { ...lib.base, toJSON(this: { readonly name: string }) { return { name: this.name }; } };
const child = Object.assign(Object.create(proto), { name: "x" });
String(child); Number(child);`,
				"/lib.ts": `const inspect = Symbol.for("inspect");
interface Printable { toJSON(this: Printable): unknown; toString(this: Printable): string; [inspect](this: Printable): unknown }
function format(x: unknown) { return typeof x; }
const methods = { valueOf(this: { name: number }) { return this.name.toFixed(); },
  toJSON() { return {}; }, [inspect]() { return this.toJSON(); }, toString() { return format(this.toJSON()); } };
export const base: Printable = ` + source + `;`,
			}, core.TSTrue)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			if ds := soundProgramDiagnostics(t, project(`{ toJSON() { return {}; }, [inspect]() { return this.toJSON(); }, toString() { return format(this.toJSON()); } }`)); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkSoundRejections(t, project(`{ ...methods }`),
				soundRejection{"/input.ts", 100093, "Object.assign"},
				soundRejection{"/lib.ts", 2322, "base: Printable"},
			)
		})
	})
	t.Run("import-errors", func(t *testing.T) {
		t.Parallel()
		const client = `import { check as assert } from "./helpers.js";
assert.equal(1, 1);
assert.equal(2, 2);`
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			p := soundFiles(map[string]string{
				"/input.ts":   client,
				"/helpers.ts": `export const check = { equal(a: number, b: number) { return a === b; } };`,
			}, core.TSTrue)
			if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkSoundRejection(t, soundFiles(map[string]string{
				"/input.ts":   client,
				"/helpers.ts": `export {};`,
			}, core.TSTrue), 2305, "check as assert")
		})
		checkSoundRejection(t, soundProgram(`import { describe, expect } from "./missing.js";
describe("test", () => expect(1).toBe(1));`, core.TSTrue), 2307, `"./missing.js"`)
	})
	for _, file := range []string{"/item.ts", "/item.d.ts"} {
		t.Run("union"+file, func(t *testing.T) {
			t.Parallel()
			project := func(body string) *compiler.Program {
				return soundFiles(map[string]string{
					file:        `export type Item = { kind: "n"; data: number } | { kind: "s"; data: string };`,
					"/input.ts": `import type {Item} from "./item.js"; function change(it: Item) { ` + body + ` }`,
				}, core.TSTrue)
			}
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				if ds := soundProgramDiagnostics(t, project(`if (it.kind === "s") it.data = "ok";`)); len(ds) != 0 {
					t.Fatal(ds)
				}
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				checkSoundRejection(t, project(`it.kind = "s";`), 100070, "it.kind")
			})
		})
	}
	t.Run("private-import", func(t *testing.T) {
		t.Parallel()
		build := func(body string) map[string]string {
			p := soundFiles(map[string]string{
				"/input.ts": `import { raw } from "./child.js"; export function label(): string { return raw(); }`,
				"/child.ts": `export function raw(): string { return ` + body + `; }`,
			}, core.TSTrue)
			p.Options().SingleThreaded = core.TSTrue
			files := map[string]string{}
			result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
				files["/node_modules/pkg"+name] = text
				return nil
			}})
			if result.EmitSkipped || len(result.Diagnostics) != 0 || len(files) != 4 {
				t.Fatal(result)
			}
			files["/input.ts"] = `import { label } from "pkg/input.js"; label().toUpperCase();`
			return files
		}
		files, other := build(`"ok"`), build(`"changed"`)
		if ds := soundProgramDiagnostics(t, soundFiles(files, core.TSTrue)); len(ds) != 0 {
			t.Fatal(ds)
		}
		for _, file := range []string{"/node_modules/pkg/child.js", "/node_modules/pkg/child.d.ts"} {
			files[file] = other[file]
			checkSoundRejection(t, soundFiles(files, core.TSTrue), 100094, `"pkg/input.js"`)
		}
	})
	t.Run("invalid-producer", func(t *testing.T) {
		t.Parallel()
		p := soundProgram(`export const x: string = 42;`, core.TSTrue)
		result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			t.Errorf("wrote %s for unchecked producer", name)
			return nil
		}})
		if !result.EmitSkipped || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code() != 2322 {
			t.Fatal(result)
		}
	})
	t.Run("mutable-binding", func(t *testing.T) {
		t.Parallel()
		checkSoundRejection(t, soundFiles(map[string]string{"/input.ts": `export let s: string | number = "x";
function set() { s = 1; }
if (typeof s === "string") { set(); s.length; }`}, core.TSTrue), 2339, "length;")
		checkSoundRejection(t, soundFiles(map[string]string{"/input.ts": `export function f() {
  var s: string | number = "x";
  const set = () => { s = 1; };
  if (typeof s === "string") { set(); s.length; }
}`}, core.TSTrue), 2339, "length;")
		script := func(text string) *compiler.Program {
			return soundProject(map[string]string{
				"/state.ts": `let s: string | number = "x"; function set() { s = 1; }`,
				"/input.ts": text,
			}, []string{"/state.ts", "/input.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Module: core.ModuleKindCommonJS, Sound: core.TSTrue, Strict: core.TSTrue,
			})
		}
		if ds := soundProgramDiagnostics(t, script(`if (typeof s === "string") { const v = s; set(); v.length; }`)); len(ds) != 0 {
			t.Fatal(ds)
		}
		checkSoundRejection(t, script(`if (typeof s === "string") { set(); s.length; }`), 2339, "length;")
	})
	t.Run("global", func(t *testing.T) {
		t.Parallel()
		project := func(text string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts": "/// <reference types=\"magic\" />\n" + text,
				"/node_modules/@types/magic/index.d.ts": `declare global { var magic: { go(): number }; }
declare module "magic" { export const magic: { go(): number }; }
export {};`,
			}, core.TSTrue)
		}
		if ds := soundProgramDiagnostics(t, project(`export {};
/* @sound assume magic */
import { magic } from "magic"; magic.go().toFixed(1);`)); len(ds) != 0 {
			t.Fatal(ds)
		}
		checkSoundRejection(t, project(`magic.go().toFixed(1); export {};`), 18046, "magic.go")
		checkSoundRejection(t, project(`globalThis.magic.go().toFixed(1); export {};`), 18046, "globalThis.magic")
	})
	t.Run("foreign", func(t *testing.T) {
		t.Parallel()
		project := func(text string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts": `import {read, label, retain} from "pkg"; ` + text,
				"/node_modules/pkg/index.d.ts": `export declare function read(): string;
export declare const label: string;
export declare function retain(box: {n: number}): void;`,
				"/node_modules/pkg/index.js": `export function read() { return 42; }
export const label = 42; export function retain(box) { box.n = false; }`,
			}, core.TSTrue)
		}
		if ds := soundProgramDiagnostics(t, project(`const x: unknown = label; if (typeof x === "string") x.toUpperCase();`)); len(ds) != 0 {
			t.Fatal(ds)
		}
		checkSoundRejection(t, project(`const x = read();`), 18046, "read()")
		checkSoundRejection(t, project(`const x: string = label;`), 2322, "x: string")
		checkSoundRejection(t, project(`retain(1);`), 18046, "retain(1)")
		if ds := soundProgramDiagnostics(t, project(`const f: unknown = retain; if (typeof f === "function") { f(1, "a"); f`+"`n${1}`"+`; }`)); len(ds) != 0 {
			t.Fatal(ds)
		}
		checkSoundRejection(t, project(`const box = {n: 42}; const f: unknown = retain; if (typeof f === "function") f(box);`), 100093, "box);")
		checkSoundRejection(t, project(`const box = {n: 42}; const f: unknown = (b: {n: number | string}) => { b.n = "x"; };
if (typeof f === "function") f`+"`n${box}`"+`;`), 100093, "box}")
		checkSoundRejection(t, project(`async function f() { const x: string = (await import("pkg")).label; }`), 2571, `(await import`)
		checkSoundRejection(t, project(`async function f(name: string) { const x: string = await import(name); }`), 2322, "x: string")
		checkSoundRejection(t, project(`import * as pkg from "pkg"; const x: string = pkg.label;`), 18046, "pkg.label")
		p := soundFiles(map[string]string{
			"/input.ts":                    `import { retain } from "pkg"; retain({ n: 1 });`,
			"/node_modules/pkg/index.d.ts": `export { retain } from "./missing";`,
		}, core.TSTrue)
		p.Options().SkipLibCheck = core.TSTrue
		checkSoundRejection(t, p, 18046, "retain({")
		files := map[string]string{
			"/input.ts": `/* @sound assume pkg */
import { read, retain } from "pkg"; const x: string = read(); retain({ n: 1 });`,
			"/node_modules/pkg/index.d.ts": `export declare function read(): string;
export declare function retain(box: {n: number}): void;`,
			"/re.ts": `/* @sound assume pkg */
import { read } from "pkg"; export { read };`,
			"/node_modules/cjs/index.d.ts": `declare function cf(n: number): number; export = cf;`,
		}
		if ds := soundProgramDiagnostics(t, soundFiles(files, core.TSTrue)); len(ds) != 0 {
			t.Fatal(ds)
		}
		files["/input.ts"] = `/* @sound assume ./re */
import { read } from "./re"; read();`
		checkSoundRejection(t, soundFiles(files, core.TSTrue), 18046, "read();")
		cjs := func(text string) *compiler.Program {
			files["/input.ts"] = text
			return soundProject(files, []string{"/input.ts"}, &core.CompilerOptions{
				Target: core.ScriptTargetES2022, Module: core.ModuleKindCommonJS, Sound: core.TSTrue, Strict: core.TSTrue,
			})
		}
		if ds := soundProgramDiagnostics(t, cjs(`/* @sound assume cjs */
import cf = require("cjs"); const y: number = cf(1);`)); len(ds) != 0 {
			t.Fatal(ds)
		}
		checkSoundRejection(t, cjs(`import cf = require("cjs"); cf(1);`), 18046, "cf(1)")
	})
	t.Run("dependent", func(t *testing.T) {
		t.Parallel()
		producer := soundProgram(vectorLibrary+`export function lookup(xs: string, /* @sound requires index xs */ i: number): string {
  return xs[i];
}
export function cut(xs: string, /* @sound requires split xs; returns parts */ k: number) {
  return [xs.slice(0, k), xs.slice(k)] as const;
}
export function check(xs: string, /* @sound requires length xs */ n: number) {
  return n;
}
export function pack(xs: string, /* @sound requires length xs; returns packet */ n: number) {
  return [n,xs] as const;
}
export function at<T>(/* @sound requires dense */ xs: readonly T[], /* @sound requires index xs */ i: number): T {
  return xs[i];
}`, core.TSTrue)
		producer.Options().RemoveComments = core.TSTrue
		if ds := soundProgramDiagnostics(t, producer); len(ds) != 0 {
			t.Fatal(ds)
		}
		files := map[string]string{}
		producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
			files[name] = text
			return nil
		}})
		js, decl := files["/input.js"], files["/input.d.ts"]
		if !strings.Contains(decl, "/* @sound requires index xs */") || strings.Contains(js, "@sound") {
			t.Fatal(files)
		}
		client := func(body string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts": `import { lookup, cut, check, pack, at, take, packetOf, cat } from "./lib"; function read(data: string, k: number) { ` + body + ` }`,
				"/lib.js":   js, "/lib.d.ts": decl,
			}, core.TSTrue)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			if ds := soundProgramDiagnostics(t, client(`const xs = Object.freeze(data.split(""));
if (Number.isSafeInteger(k) && k >= 0 && k <= xs.length) {
  const [a,b] = take(xs,k);
  const [n,left] = packetOf(a,k);
  if (n > 0) { const last: string = at(left,n-1); return last; }
  if (a.length + b.length <= 4294967295) {
    const joined = cat(a,b); return packetOf(joined,a.length + b.length);
  }
}`)); len(ds) != 0 {
				t.Fatal(ds)
			}
			if ds := soundProgramDiagnostics(t, client(`const [n,xs] = pack(data,data.length);
  check(xs,n); const ys = Object.freeze(xs.split("")); if (ys.length > 0) return at(ys,ys.length - 1);`)); len(ds) != 0 {
				t.Fatal(ds)
			}
			if ds := soundProgramDiagnostics(t, client(`if (data.length > 0) return lookup(data, data.length - 1);`)); len(ds) != 0 {
				t.Fatal(ds)
			}
			if ds := soundProgramDiagnostics(t, client(`if (Number.isSafeInteger(k) && k >= 0 && k <= data.length) {
  const [a,b] = cut(data, k);
  return check(a, k) + check(b, data.length - k);
}`)); len(ds) != 0 {
				t.Fatal(ds)
			}
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			checkSoundRejection(t, client(`const ys = new Array<string>(1); if (ys.length > 0) return at(ys,ys.length - 1);`), 100093, "ys,ys.length")
			checkSoundRejection(t, client(`return lookup(data, data.length);`), 100093, "data.length")
			checkSoundRejection(t, client(`if (Number.isSafeInteger(k) && k >= 0 && k <= data.length) {
  const [a,b] = cut(data, k);
  return check(b, k);
}`), 100093, "k);")
		})
	})
	t.Run("initialization-contract", func(t *testing.T) {
		t.Parallel()
		p := soundProgram(`#!/usr/bin/env node
export function test() {
  function read(): string { return text; }
  function run(f: () => string = read.bind(undefined)) { return f(); }
  const text = "ok";
  return run();
}`, core.TSTrue)
		files := map[string]string{}
		result := p.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
			files[name] = text
			return nil
		}})
		js := files["/input.js"]
		if result.EmitSkipped || len(result.Diagnostics) != 0 || len(files) != 2 || !strings.HasPrefix(js, "#!/usr/bin/env node\n") {
			t.Fatal(result, files)
		}
		client := func(runtime string) *compiler.Program {
			return soundFiles(map[string]string{
				"/input.ts":                    `import { test } from "pkg"; test();`,
				"/node_modules/pkg/index.d.ts": files["/input.d.ts"],
				"/node_modules/pkg/index.js":   runtime,
			}, core.TSTrue)
		}
		t.Run("accept", func(t *testing.T) {
			t.Parallel()
			checkSoundRejections(t, client(js))
		})
		t.Run("reject", func(t *testing.T) {
			t.Parallel()
			early := strings.Replace(js, "const text =", "run(); const text =", 1)
			checkSoundRejection(t, client(early), 100094, `"pkg"`)
		})
	})
	t.Run("binding", func(t *testing.T) {
		t.Parallel()
		const source = `export function label(): string { return "ok"; }`
		producer := soundProgram(source, core.TSTrue)
		if ds := soundProgramDiagnostics(t, producer); len(ds) != 0 {
			t.Fatal(ds)
		}
		files := map[string]string{}
		producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
			files[name] = text
			return nil
		}})
		const client = `import { label } from "pkg"; label().toUpperCase();`
		checkSoundRejections(t, soundFiles(map[string]string{
			"/input.ts": client, "/node_modules/pkg/index.ts": source,
		}, core.TSTrue))
		js, decl := files["/input.js"], files["/input.d.ts"]
		withoutHeader := strings.TrimPrefix(decl, core.SoundContractHeader)
		if !strings.Contains(decl, "/* @sound runtime ") || !strings.Contains(js, `"ok"`) {
			t.Fatal(files)
		}
		for _, use := range []string{`import type { label } from "pkg";`, `export type { label } from "pkg";`, `export type * from "pkg";`} {
			consumer := func(contract string) *compiler.Program {
				return soundFiles(map[string]string{"/input.ts": use, "/node_modules/pkg/index.d.ts": contract, "/node_modules/pkg/index.js": js}, core.TSTrue)
			}
			checkSoundRejections(t, consumer(decl))
			checkSoundRejection(t, consumer(withoutHeader), 100094, `"pkg"`)
			checkSoundRejection(t, soundFiles(map[string]string{
				"/input.ts": use, "/node_modules/pkg/index.d.ts": decl,
			}, core.TSTrue), 100094, `"pkg"`)
		}
		var warm *incremental.Program
		for _, tc := range []struct {
			runtime, contract string
			reject            bool
		}{
			{js, decl, false},
			{js, withoutHeader, true},
			{js, decl, false},
			{strings.Replace(js, `"ok"`, "42", 1), decl, true},
			{js, strings.Replace(decl, "label()", "label(): string; export declare function fake()", 1), true},
			{"", decl, true},
			{js, strings.Split(decl, "/* @sound runtime ")[0], true},
			{js, decl, false},
		} {
			p := soundFiles(map[string]string{"/input.ts": client, "/node_modules/pkg/index.d.ts": tc.contract, "/node_modules/pkg/index.js": tc.runtime}, core.TSTrue)
			warm = incremental.NewProgram(p, warm, nil, nil, true)
			ds := warm.GetSemanticDiagnostics(t.Context(), nil)
			if tc.contract == withoutHeader {
				if len(ds) != 2 || !slices.ContainsFunc(ds, func(d *ast.Diagnostic) bool { return d.Code() == 100094 }) {
					t.Errorf("warm build accepted declaration without header: %v", ds)
				}
				checkSoundRejections(t, p, soundRejection{"/input.ts", 100094, `"pkg"`}, soundRejection{"/input.ts", 18046, "label()"})
				continue
			}
			if tc.reject && (len(ds) != 1 || ds[0].Code() != 100094) || !tc.reject && len(ds) != 0 {
				t.Errorf("warm build with %q: got %v, want rejection %t", tc.runtime, ds, tc.reject)
			}
			if tc.reject {
				checkSoundRejection(t, p, 100094, `"pkg"`)
			} else if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
				t.Fatal(ds)
			}
		}
		for _, mode := range []string{"module", "commonjs"} {
			for _, swap := range []bool{false, true} {
				selected := core.IfElse(mode == "module", "esm.mjs", "cjs.cjs")
				runtime := core.IfElse(swap, strings.Replace(js, `"ok"`, "42", 1), js)
				p := soundProject(map[string]string{
					"/input.ts": client, "/package.json": `{"type":"` + mode + `"}`,
					"/node_modules/pkg/package.json": `{"exports":{".":{"import":{"types":"./esm.d.mts","default":"./esm.mjs"},"require":{"types":"./cjs.d.cts","default":"./cjs.cjs"}}}}`,
					"/node_modules/pkg/esm.d.mts":    decl, "/node_modules/pkg/cjs.d.cts": decl,
					"/node_modules/pkg/" + selected: runtime,
				}, []string{"/input.ts"}, &core.CompilerOptions{
					Target: core.ScriptTargetES2024, Module: core.ModuleKindNodeNext, Sound: core.TSTrue, Strict: core.TSTrue,
				})
				if swap {
					checkSoundRejection(t, p, 100094, `"pkg"`)
				} else if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
					t.Errorf("%s: %v", mode, ds)
				}
			}
		}
	})
	const library = `export function reset(box: { value: number | string }) { box.value = "one"; }`
	producer := soundProgram(library, core.TSTrue)
	if ds := soundProgramDiagnostics(t, producer); len(ds) != 0 {
		t.Fatal(ds)
	}
	files := map[string]string{}
	result := producer.Emit(t.Context(), compiler.EmitOptions{WriteFile: func(name, text string, data *compiler.WriteFileData) error {
		files[name] = text
		return nil
	}})
	decl := files["/input.d.ts"]
	if result.EmitSkipped || len(result.Diagnostics) != 0 || !strings.Contains(decl, "/* @sound writes value */") || files["/input.js"] == "" {
		t.Fatalf("emit: %+v, files: %v", result, files)
	}
	const use = `import { reset } from "./library";` + "\n"
	for _, tc := range []struct {
		name, file, text string
	}{
		{"source", "/library.ts", library},
		{"declaration", "/library.d.ts", decl},
		{"stripped", "/library.d.ts", `export declare function reset(box: { value: number | string }): void;`},
		{"reexport", "/library.d.ts", `export { reset } from "./impl";`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := func(code string) *compiler.Program {
				input := use + code
				if tc.name == "stripped" {
					input = "/* @sound assume ./library */\n" + input
				}
				return soundFiles(map[string]string{
					"/input.ts": input, tc.file: tc.text, "/impl.d.ts": decl,
					"/impl.js": files["/input.js"], "/library.js": files["/input.js"],
				}, core.TSTrue)
			}
			t.Run("accept", func(t *testing.T) {
				t.Parallel()
				p := client(`const box: { value: number | string } = { value: 1 };
reset(box);
if (typeof box.value === "number") box.value.toFixed();`)
				if ds := soundProgramDiagnostics(t, p); len(ds) != 0 {
					t.Fatal(ds)
				}
			})
			t.Run("reject", func(t *testing.T) {
				t.Parallel()
				p := client(`const box = { value: 1 }; reset(box); box.value.toFixed();`)
				checkSoundRejection(t, p, 2345, "box);")
			})
		})
	}
}
