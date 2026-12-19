package checker_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/repo"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

func checkSoundDiagnostics(t *testing.T, source string, sound bool, want ...int32) {
	t.Helper()
	fs := bundled.WrapFS(vfstest.FromMap(map[string]string{
		"/test.ts":       source,
		"/tsconfig.json": `{"compilerOptions":{"strict":true},"files":["test.ts"]}`,
	}, false))
	host := compiler.NewCompilerHost("/", fs, bundled.LibPath(), nil, nil, nil)
	options := &core.CompilerOptions{Sound: core.BoolToTristate(sound)}
	config, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", options, nil, host, nil)
	assert.Equal(t, len(errors), 0)
	p := compiler.NewProgram(compiler.ProgramOptions{Config: config, Host: host})
	file := p.GetSourceFile("/test.ts")
	assert.Equal(t, len(p.GetSyntacticDiagnostics(t.Context(), file)), 0)
	var got []int32
	for _, d := range p.GetSemanticDiagnostics(t.Context(), file) {
		got = append(got, d.Code())
	}
	if !slices.Equal(got, want) {
		t.Errorf("sound=%v: got diagnostics %v, want %v", sound, got, want)
	}
}

func TestSoundUnionIdentity(t *testing.T) {
	t.Parallel()
	checkSoundDiagnostics(t, `
interface Box<T> { check(): T extends { x: 1 } ? "yes" : "no" }
type N = 0|1|2|3|4|5|6|7|8|9|10|11|12|13|14|15;
type IDs = `+"`${N}-${N}-${N}`"+`;
type A = { [K in IDs]: { x: { id: K } } }[IDs];
type B = { [K in IDs]: { x: { id: K } } }[IDs];
declare const a: Box<A>;
const b: Box<B> = a;
declare const pair: Box<{ x: 1 } | { x: 2 }>;
const reversed: Box<{ x: 2 } | { x: 1 }> = pair;
const wrong: Box<{ x: 2 } | { x: 3 }> = pair;`, true, 2322)
}

func TestSoundRecursiveConditional(t *testing.T) {
	t.Parallel()
	const source = `
type Keys<M> = M extends Machine<infer A, any, any> ? keyof A : never;
interface Machine<A, V, E = never> {
    provide<B>(): Machine<{ added: A, value: B }, V, E>;
    run(): Keys<this>;
    schema(): V extends string ? 1 : 0;
    event: E;
}
type Names = Keys<Machine<{ on: 1 }, string>>;
const ok: Names = "on";
const bad: Names = "off";`
	checkSoundDiagnostics(t, source, true, 2322)
	checkSoundDiagnostics(t, source, false, 2322)
}

func TestSoundConditionalPattern(t *testing.T) {
	t.Parallel()
	checkSoundDiagnostics(t, `
interface Pair<K, V> {
    key: K;
    value: V;
    schema(): V extends string ? 1 : 0;
}
type Key<P> = P extends Pair<infer K, any> ? K : never;
type StrictKey<P> = P extends Pair<infer K, unknown> ? K : never;
type Data = Pair<"id", string>;
const key: Key<Data> = "id";
const wrong: Key<Data> = "other";
const strict: StrictKey<Data> = "id";
declare const pair: Pair<string, any>;
const value: string = pair.value;`, true, 2322, 2322, 2322)
}

func TestSoundInvalidConstructorReturn(t *testing.T) {
	t.Parallel()
	checkSoundDiagnostics(t, `
declare class Query<T extends object> {
    constructor(n: number);
    next(): Query<{ value: T }>;
    schema(): T extends string ? 1 : 0;
}
function valid(): Query<{ key: string }> { return new Query(1); }
function invalid(): Query<any> { return new Query("bad"); }
function unrelated(): Query<any> { return 1; }`, true, 2344, 2345, 2344, 2322)
}

func TestSoundSwitchCoverage(t *testing.T) {
	t.Parallel()
	const source = `
enum Phase { Start, End }
function run(x: "a" | "b" | "c", flag: boolean, phase: Phase, key: string, value: string | number) {
    switch (x) { case "a": break; }
    switch (flag) { case true: break; }
    switch (phase) { case Phase.Start: break; }
    switch (typeof value) { case "string": break; }
    switch (x) { case "a": case "a": break; default: break; }
    switch (x) { case "a": case "b": break; case "c": break; }
    switch (key) { case "a": break; }
    switch (true) { case x === "a" && flag: break; case x === "b": case x === "c": break; }
    if (x === "a") return;
    switch (x) { case "b": case "c": break; }
}
function optional(o: { tag?: "a" | "b" }) {
    switch (o.tag) { case "a": case "b": case undefined: break; }
}
function guarded(x: "a" | "b", ok: boolean): number {
    switch (true) {
        case x === "a" && ok: return 1;
        case x === "a": return 2;
        case x === "b": return 3;
    }
}
function both(b: boolean): number {
    switch (true) { case b: return 1; case !b: return 2; }
}
function split(x: "a" | "b", flag: boolean): number {
    switch (true) {
        case x === "a" && flag: return 1;
        case !flag && x === "a": return 2;
        case x === "b": return 3;
    }
}
function skip(x: "a" | "b", flag: boolean): number {
    switch (true) { case flag: return 1; case x === "a": return 2; case x === "b": return 3; }
}
function separate(x: "a" | "b", left: boolean, right: boolean) {
    switch (true) { case x === "a" && left: case x === "a" && !right: case x === "b": break; }
}
function kinds(x: unknown): number {
    switch (true) {
        case typeof x === "object": case typeof x === "undefined": case typeof x === "symbol":
        case typeof x === "boolean": case typeof x === "function": case typeof x === "string":
        case typeof x === "number": case typeof x === "bigint": return 1;
    }
}`
	checkSoundDiagnostics(t, source, false, 2366, 2366, 2366, 2366, 2366)
	checkSoundDiagnostics(t, source, true, 100083, 100083, 100083, 100083, 100084, 100083, 100083)
}

func TestSoundSwitchGetterReads(t *testing.T) {
	t.Parallel()
	const source = `
let reads = 0;
const source = {
    get tag(): "a" | "b" { return ++reads === 1 ? "b" : "a"; },
    get ready() { return ++reads > 1; },
    get current() { return { tag: this.tag }; },
    get value(): number | string { return this.ready ? 0 : "ready"; }
};
function repeated(): number {
    switch (true) { case source.tag === "a": return 1; case source.tag === "b": return 2; }
}
function nested(): number {
    switch (true) { case source.current.tag === "a": return 1; case source.current.tag === "b": return 2; }
}
function mixed(obj: { get tag(): "a" | "b" } | { tag: "a" | "b" }): number {
    switch (true) { case obj.tag === "a": return 1; case obj.tag === "b": return 2; }
}
function flag(): number {
    switch (true) { case source["ready"]: return 1; case !source.ready: return 2; }
}
function kind(): number {
    switch (true) { case typeof source.value === "string": return 1; case typeof source.value === "number": return 2; }
}
function reread(): "a" {
    switch (source.tag) { case "a": return source.tag; case "b": return "a"; }
}
function once(): number {
    switch (source.tag) { case "a": return 1; case "b": return 2; }
}
function snapshot(): number {
    const tag = source.tag;
    switch (true) { case tag === "a": return 1; case tag === "b": return 2; }
}
function stored(obj: { tag: "a" | "b" }): number {
    switch (true) { case obj.tag === "a": return 1; case obj.tag === "b": return 2; }
}`
	checkSoundDiagnostics(t, source, false, 2366, 2366, 2366, 2366, 2366, 2366, 2366)
	checkSoundDiagnostics(t, source, true, 2366, 2366, 2366, 2366, 2366, 2322)
}

func TestSoundSwitchNested(t *testing.T) {
	t.Parallel()
	const source = `
type R = { meta: { tags: ["a"] }, data: number } | { meta: { tags: ["b" | "c"] }, data: string };
function run(r: R) {
    switch (r.meta.tags[0]) {
        case "b": case "c": return r.data.toUpperCase();
        default: return r.data.toFixed();
    }
}
function early(r: R) {
    if ("a" !== r.meta.tags[0]) return r.data.toUpperCase();
    return r.data.toFixed();
}
function aliases(r: R) {
    const tag = r.meta.tags[0];
    if (tag === "a") r.data.toFixed();
    const [key] = r.meta.tags;
    switch (key) { case "a": break; default: r.data.toUpperCase(); }
    const { meta: { tags: [nested] } } = r;
    if (nested === "a") r.data.toFixed();
}
function shared(r: R | { meta: { tags: ["a"] }, data: string }) {
    if (r.meta.tags[0] === "a") r.data.toFixed();
}
function unrelated(left: R, right: R, index: number) {
    if (left.meta.tags[0] === "a") right.data.toFixed();
    if (left.meta.tags[index] === "a") left.data.toFixed();
}`
	checkSoundDiagnostics(t, source, false, 2339, 2339, 2339, 2339, 2339, 2339, 2339, 2339, 2339, 2339)
	checkSoundDiagnostics(t, source, true, 2339, 2339, 2339)
}

func TestSoundPredicate(t *testing.T) {
	t.Parallel()
	const source = `
type R = { meta: { tag: "a" }, data: number } | { meta: { tag: "b" }, data: string };
function isA(r: R) {
    switch (r.meta.tag) { case "a": return true; case "b": return false; }
}
function mixed(r: R): number {
    switch (true) {
        case r.meta.tag === "b": return 1;
        case isA(r): return 2;
    }
}
function byTag(r: R) {
    if (isTagA(r.meta.tag)) r.data.toFixed();
}
function isTagA(tag: "a" | "b") { return tag === "a"; }
function scalar(x: unknown) {
    if (typeof x === "number") return true;
    return typeof x === "string";
}
function small(x: number | string) {
    if (typeof x === "string") return false;
    return x < 10;
}
function changed(x: number | string) {
    if (typeof x === "string") return false;
    x = "changed";
    return true;
}
function partial(x: number | string) {
    if (typeof x === "string") return false;
    if (x > 0) return true;
}
function withDefault(x: number | string = "default") {
    if (typeof x === "string") return true;
    return false;
}
function single(x: number | string = "default") { return typeof x === "string"; }
function dead(x: unknown) {
    if (typeof x === "string") return true;
    return false;
    return true;
}
declare const values: unknown[], r: R, x: string | number;
const filtered: (string | number)[] = values.filter(scalar);
if (isA(r)) r.data.toFixed(); else r.data.toUpperCase();
if (!small(x)) x.toUpperCase();
if (changed(x)) x.toFixed();
if (partial(x)) x.toFixed();
if (withDefault(x)) x.toUpperCase();
declare const input: string | number | undefined;
if (single(input)) input.toUpperCase();
if (dead(x)) x.toUpperCase();
switch (true) { case isA(r): break; }`
	checkSoundDiagnostics(t, source, false, 2366, 2339, 2322, 2339, 2339, 2339, 2339, 2339, 2339, 2339)
	checkSoundDiagnostics(t, source, true, 2339, 2339, 2339, 2339, 18048, 2339, 100083)
}

func TestGetSymbolAtLocation(t *testing.T) {
	t.Parallel()

	content := `interface Foo {
  bar: string;
}
declare const foo: Foo;
foo.bar;`
	fs := vfstest.FromMap(map[string]string{
		"/foo.ts": content,
		"/tsconfig.json": `
				{
					"compilerOptions": {},
					"files": ["foo.ts"]
				}
			`,
	}, false /*useCaseSensitiveFileNames*/)
	fs = bundled.WrapFS(fs)

	cd := "/"
	host := compiler.NewCompilerHost(cd, fs, bundled.LibPath(), nil, nil, nil)

	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", &core.CompilerOptions{}, nil, host, nil)
	assert.Equal(t, len(errors), 0, "Expected no errors in parsed command line")

	p := compiler.NewProgram(compiler.ProgramOptions{
		Config: parsed,
		Host:   host,
	})
	p.BindSourceFiles()
	c, done := p.GetTypeChecker(t.Context())
	defer done()
	file := p.GetSourceFile("/foo.ts")
	interfaceId := file.Statements.Nodes[0].Name()
	varId := file.Statements.Nodes[1].AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes[0].Name()
	propAccess := file.Statements.Nodes[2].Expression()
	nodes := []*ast.Node{interfaceId, varId, propAccess}
	for _, node := range nodes {
		symbol := c.GetSymbolAtLocation(node)
		if symbol == nil {
			t.Fatalf("Expected symbol to be non-nil")
		}
	}
}

func BenchmarkNewChecker(b *testing.B) {
	fs := bundled.WrapFS(osvfs.FS())
	rootPath := tspath.NormalizeSlashes(filepath.Join(repo.TestDataPath(), "fixtures/compiler"))
	host := compiler.NewCompilerHost(rootPath, fs, bundled.LibPath(), nil, nil, nil)
	parsed, errors := tsoptions.GetParsedCommandLineOfConfigFile(tspath.CombinePaths(rootPath, "tsconfig.json"), &core.CompilerOptions{}, nil, host, nil)
	assert.Equal(b, len(errors), 0, "Expected no errors in parsed command line")
	program := compiler.NewProgram(compiler.ProgramOptions{
		Config: parsed,
		Host:   host,
	})

	b.ReportAllocs()
	for b.Loop() {
		checker.NewChecker(program, nil)
	}
}
