package s16_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s16"
)

func TestDirectCallAndCatch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `function fail() { throw "bad"; }
/** @throws {"good"} */
function wrong() { fail(); }
/** @throws {never} */
function handled() { try { fail(); } catch (e) { return e; } }
/** @throws {"bad"} */
function propagates() { fail(); }
/** @throws {never} */
function uncertain(f: () => void) { f(); }
/** @throws {"good"} */
function direct() { throw "bad"; }
void wrong; void handled; void propagates; void uncertain; void direct;
`, "bug:3", "bug:11", "review:9")
}

func TestHandlerAndFinally(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `function fail() { throw "bad"; }
/** @throws {never} */
function handler() { try { fail(); } catch { throw "bad"; } }
/** @throws {never} */
function cleanup() { try { return 1; } finally { throw "bad"; } }
/** @throws {never} */
function caughtUnknown(f: () => void) { try { f(); } catch {} }
/** @throws {never} */
function rethrow(f: () => void) { try { f(); } catch (e) { throw e; } }
void handler; void cleanup; void caughtUnknown; void rethrow;
`, "bug:3", "bug:5", "review:9")
}

func TestDeferredBodiesAndNestedMethods(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `async function later() { throw "bad"; }
function* iterator() { throw "bad"; }
/** @throws {never} */
function callDeferred() { later(); iterator(); }
/** @throws {never} */
function nested() { class Inner { method() { throw "bad"; } } return Inner; }
/** @throws {never} */
async function asyncBody() { throw "bad"; }
/** @throws {never} */
function* generatorBody() { throw "bad"; }
void callDeferred; void nested; void asyncBody; void generatorBody;
`)
}

func TestAlternativeThrowsContracts(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `/** @throws {"good"}
 * @throws {"bad"} */
function allowed() { throw "bad"; }
/** @throws {"good"}
 * @throws {"other"} */
function rejected() { throw "bad"; }
void allowed; void rejected;
`, "bug:6")
}

func TestRethrowAndReturnedPromise(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `function parse() { throw "invalid"; }
/** @throws {"invalid"} */
function again() { try { parse(); } catch (e) { throw e; } }
/** @throws {"wrong"} */
function other() { try { parse(); } catch (e) { throw e; } }
/** @throws {never} */
function load() { return Promise.reject("offline"); }
/** @throws {never} */
function call() { return load(); }
/** @throws {never} */
function impossible() { try { return 1; } catch { throw "never"; } }
/** @throws {never} */
function operand() { return Promise.resolve(parse()); }
`, "bug:5", "bug:13")
}

func TestTypedErrorsAndReplacedCompletions(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `/** @throws {Error} */
function allowed() { throw new Error("file"); }
/** @throws {never} */
function wrong() { throw new Error("file"); }
/** @throws {never} */
function replaced() { try { throw "bad"; } finally { return 1; } }
/** @throws {"last"} */
function finalThrow() { try { throw "first"; } finally { throw "last"; } }
/** @throws {unknown} */
function arbitrary(f: () => void) { f(); }
/** @throws {never} */
function early() { return 1; throw "unreachable"; }
`, "bug:4")
}

func TestDiamondCallGraphBudget(t *testing.T) {
	t.Parallel()
	var code strings.Builder
	code.WriteString("function f0() { throw \"bad\"; }\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&code, "function f%d() { f%d(); f%d(); }\n", i, i-1, i-1)
	}
	code.WriteString("/** @throws {never} */\nfunction root() { f12(); }\n")
	labtest.Check(t, s16.Analyze, code.String(), "bug:15")
	reachable := strings.Replace(code.String(), `throw "bad"`, `if (flag) throw "bad"`, 1)
	labtest.Check(t, s16.Analyze, reachable+"declare const flag: boolean;\n", "review:15")
}

func TestUntypedDocumentation(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `/** @throws Error if options are invalid */
function validate() { throw new Error("bad"); }
/** @throws {never} */
function use() { validate(); }`, "bug:4")
}

func TestConstructorAndGetterEffects(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `class Base { constructor() { throw "base"; } }
class Child extends Base {}
const item = { get value() { throw "getter"; } };
/** @throws {never} */
function construct() { new Child(); }
/** @throws {never} */
function read() { return item.value; }
/** @throws {unknown} */
function permissive() { new Child(); return item.value; }
`, "bug:5", "bug:7")
}

func TestTypedDeclarationsAndMethodCalls(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `declare const api: {
  /** @throws {"remote"} */
  fetch(): void;
};
class Reader { read() { throw "method"; } }
/** @throws {never} */
function external() { api.fetch(); }
/** @throws {never} */
function local(r: Reader) { r.read(); }
/** @throws {"method"} */
function allowed(r: Reader) { r.read(); }
`, "bug:7", "bug:9")
}

func TestImportedConstructor(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s16.Analyze, map[string]string{
		"/tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.ts","dep.ts"]}`,
		"/dep.ts":        `export class Bomb { constructor() { throw "imported"; } }`,
		"/main.ts":       "import { Bomb } from \"./dep.js\";\n/** @throws {never} */\nfunction use() { new Bomb(); }",
	}, "bug:3")
}

func TestDeclaredErrorsAndCallbacks(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s16.Analyze, map[string]string{
		"/tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.ts","api.d.ts"]}`,
		"/api.d.ts": `/** @throws {"network"} */
export declare function request(): void;
/** @throws {never} */
export declare function safe(): void;`,
		"/main.ts": `/* @sound assume ./api.js */ import { request, safe } from "./api.js";
/** @throws {never} */
function wrong() { request(); }
/** @throws {"network"} */
function allowed() { request(); safe(); }
/** @throws {never} */
function callback() { run(() => { throw "callback"; }); }
function run(work: () => void) { work(); }`,
	}, "bug:3", "bug:7")
}

func TestLibraryContractAndGetterFromImportedModule(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s16.Analyze, map[string]string{
		"/tsconfig.json": `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.ts","dep.ts"]}`,
		"/dep.ts":        `export const source = { get field() { throw "getter"; } };`,
		"/main.ts": `import { source } from "./dep.js";
/** @throws {never} */
function read() { return source.field; }
/** @throws {never} */
function parse() { return JSON.parse("{}"); }`,
	}, "bug:3", "bug:5")
}

func TestInstanceInitializerThrowsOnNew(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `function fail(): number { throw "field"; }
class Model { field = fail(); }
/** @throws {never} */
function construct() { new Model(); }
/** @throws {"field"} */
function allowed() { new Model(); }
	`, "bug:4")
}

func TestBlockThrowsPreservesDeclaredErrorType(t *testing.T) {
	t.Parallel()
	labtest.Check(t, func(c *lab.Context) {
		lab.Walk(c.File.AsNode(), func(n *ast.Node) {
			if !ast.IsTryStatement(n) {
				return
			}
			errors, complete := effects.BlockThrows(c, n.AsTryStatement().TryBlock)
			if !complete || len(errors) != 1 || errors[0].Value != nil || errors[0].Type == nil {
				c.Review(n, "typed external error was not preserved")
			}
		})
	}, `/** @throws {"remote"} */
declare function request(): void;
try { request(); } catch (e) {}
`)
}

func TestUnprovedIteratorStepsRemainVisible(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s16.Analyze, `/** @throws {never} */
function loop(items: Iterable<number>) { for (const item of items) { void item; } }
/** @throws {never} */
function spread(items: Iterable<number>) { return [...items]; }
`, "review:2", "review:4")
}

func TestDisposalRemainsAnEscapingError(t *testing.T) {
	t.Parallel()
	labtest.Files(t, s16.Analyze, map[string]string{
		"/tsconfig.json": `{"compilerOptions":{"target":"esnext","module":"nodenext","skipLibCheck":true},"files":["main.ts"]}`,
		"/main.ts": `declare const resource: { [Symbol.dispose](): void };
/** @throws {never} */
function use() { using value = resource; void value; }
/** @throws {never} */
function handled() { try { using value = resource; void value; } catch {} }`,
	}, "TS100092:3", "TS100092:5", "review:3")
}
