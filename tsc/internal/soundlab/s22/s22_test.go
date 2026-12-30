package s22

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestValidatedFiniteArithmetic(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Finite = number & { readonly finite: unique symbol };
function finite(n: number): n is Finite { return Number.isFinite(n); }
function multiply(a: Finite, b: Finite): Finite {
  return (a * b) as Finite;
}
function checked(a: Finite, b: Finite): Finite | undefined {
  const product = a * b;
  return finite(product) ? product : undefined;
}
`, "bug:4")
}

func TestValidatedSafeIntegerOverflow(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Safe = number & { readonly safe: unique symbol };
function safe(n: number): n is Safe { return Number.isSafeInteger(n); }
function add(a: Safe, b: Safe): Safe {
  return (a + b) as Safe;
}
function checked(a: Safe, b: Safe): Safe | undefined {
  const sum = a + b;
  return safe(sum) ? sum : undefined;
}
`, "bug:4")
}

func TestNoGlobalTypeNameAssumptions(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type SafeInteger = number & { readonly marker: unique symbol };
const Number = { isSafeInteger(_n: number) { return true; } };
function fake(n: number): n is SafeInteger { return Number.isSafeInteger(n); }
function add(a: SafeInteger, b: SafeInteger): SafeInteger {
  return (a + b) as SafeInteger;
}
`)
}

func TestPlainNumberPredicateDoesNotOptIn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function numeric(n: number): n is number { return Number.isFinite(n); }
function add(a: number, b: number): number {
  return (a + b) as number;
}
`)
}
