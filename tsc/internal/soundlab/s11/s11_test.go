package s11_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s11"
)

func TestOverloadSwitchFlow(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function broken(x: string): string;
function broken(x: number): number;
function broken(x: string | number): string | number {
  switch (typeof x) {
    case "string": return 42;
    default: return x;
  }
}
function safe(x: "a"): number;
function safe(x: "b"): string;
function safe(x: "a" | "b"): number | string {
  switch (x) {
    case "a": return 42;
    default: return "ok";
  }
}
function wrong(x: "a"): number;
function wrong(x: "b"): string;
function wrong(x: "a" | "b"): number | string {
  switch (x) {
    case "a": return 42;
    default: return 42;
  }
}`, "bug:5", "bug:22")
}

func TestOverloadReturnsAfterSwitch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function broken(x: "a"): number;
function broken(x: "b"): string;
function broken(x: "a" | "b"): number | string {
  switch (x) {
    case "a": return 42;
    default: break;
  }
  return 42;
}
function safe(x: "a"): number;
function safe(x: "b"): string;
function safe(x: "a" | "b"): number | string {
  switch (x) {
    case "a": return 42;
    default: break;
  }
  return "ok";
}`, "bug:8")
}

func TestConstantReturnViolatesOverload(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  return 42;
}
convert("hello").toUpperCase();`, "bug:4")
}

func TestDirectIdentityPreservesEachOverload(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  return value;
}
convert("hello").toUpperCase();`)
}

func TestOverlappingOverloadsKeepBothPromises(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function classify(value: string): string;
function classify(value: "special"): number;
function classify(value: string): string | number {
  return "ordinary";
}`, "bug:4")
}

func TestSharedConstantCanSatisfyBothOverloads(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function constant(value: number): number;
function constant(value: string): number;
function constant(value: number | string): number {
  return 42;
}`)
}

func TestConditionalDispatchNeedsFlowProof(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  return typeof value === "string" ? value : 42;
}`)
}

func TestGuardedReturnsAreNotDefiniteMismatches(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  if (typeof value === "number") return 1;
  return "ok";
}`)
}

func TestNestedReturnDoesNotCountForOuterOverload(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  const nested = () => 42;
  return value;
}`)
}

func TestAsyncReturnIsWrapped(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): Promise<number>;
function convert(value: string): Promise<number>;
async function convert(value: number | string): Promise<number> {
  return 42;
}`)
}

func TestArityDispatch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function equals(a: number): (b: number) => boolean;
function equals(a: number, b: number): boolean;
function equals(): unknown {
  if (arguments.length === 1) {
    return (b: number) => arguments[0] === b;
  }
  return arguments[0] === arguments[1];
}
function mismatch(a: string, b?: number): string;
function mismatch(a: number, b: number): number;
function mismatch(): unknown {
  if (arguments.length === 1) return "one";
  return 2;
}`, "review:13")
}

func TestMethodOverloadReturn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `class Broken {
  convert(value: number): number;
  convert(value: string): string;
  convert(value: number | string): number | string {
    return 42;
  }
}
new Broken().convert("hello").toUpperCase();`, "bug:5")
}

func TestMethodOverloadIdentity(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `class Safe {
  convert(value: number): number;
  convert(value: string): string;
  convert(value: number | string): number | string {
    return value;
  }
}
new Safe().convert("hello").toUpperCase();`)
}

func TestGuardedOverloadBranches(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function broken(value: number): number;
function broken(value: string): string;
function broken(value: number | string): number | string {
  if (typeof value === "string") return 42;
  return value;
}
function safe(value: number): number;
function safe(value: string): string;
function safe(value: number | string): number | string {
  if (typeof value === "string") return value;
  return value;
}`, "bug:4")
}

func TestConditionalOverloadBranches(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function broken(value: number): number;
function broken(value: string): string;
function broken(value: number | string): number | string {
  return typeof value === "string" ? 42 : value;
}
function safe(value: number): number;
function safe(value: string): string;
function safe(value: number | string): number | string {
  return typeof value === "string" ? value : value;
}`, "bug:4")
}

func TestWidenedOverloadAssignment(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function consume(value: string): void;
function consume<T extends number>(value: T): void;
function consume(value: string | number): void { value.toString(); }
const anything: (value: unknown) => void = consume;
anything(null);`, "TS2322:4", "bug:4")
}

func TestNarrowedOverloadAssignment(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function consume(value: string): void;
function consume<T extends number>(value: T): void;
function consume(value: string | number): void { value.toString(); }
const strings: (value: string) => void = consume;
strings("ok");`)
}

func TestOverlappingGuardedBranches(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function broken(value: string): string;
function broken(value: "special"): number;
function broken(value: string): string | number {
  if (typeof value === "string") return "ordinary";
  return 42;
}
function safe(value: string): string;
function safe(value: "special"): string;
function safe(value: string): string {
  if (typeof value === "string") return value;
  return "ordinary";
}`, "bug:4")
}

func TestUnknownGuardDoesNotProveConstantReachable(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  if (Math.random() < 0) return 42;
  return value;
}`, "review:4")
}

func TestLiteralGuardStillMustHonorBroadOverload(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function classify(value: string): string;
function classify(value: "special"): number;
function classify(value: string): string | number {
  if (value === "special") return 42;
  return value;
}`, "bug:4")
}

func TestParameterMutationDoesNotPreserveIdentityProof(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  value = 42;
  return value;
}`, "review:5")
}

func TestOverloadedOverrideReturn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `class Base {
  convert(value: number): number;
  convert(value: string): string;
  convert(value: number | string): number | string { return value; }
}
class Derived extends Base {
  override convert(value: number): number;
  override convert(value: string): string;
  override convert(value: number | string): number | string { return 42; }
}`, "bug:9")
}

func TestGenericTargetNeedsUniversalProof(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function consume(value: string): void;
function consume<T extends number>(value: T): void;
function consume(value: string | number): void { value.toString(); }
const generic: <T extends number>(value: T) => void = consume;`, "review:4")
}

func TestCoveredOverloadAssignments(t *testing.T) {
	t.Parallel()
	labtest.Check(t, s11.Analyze, `function identity(x: number): number;
function identity<T>(x: T): T;
function identity(x: unknown): unknown { return x; }
const one: (value: string) => string = identity;
const ignored: (value: number) => void = identity;
const opaque: (value: number) => unknown = identity;
function consume(x: string): void;
function consume<T extends number>(x: T): void;
function consume(x: number | string): void {}
const both: (value: string | number) => void = consume;`, "TS2322:5")
}
