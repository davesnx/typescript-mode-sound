package s07

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestDefaultParameterHiddenThenLengthened(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = (n: number = 1) => n.toFixed();
const g: () => string = f;
const h: (s: string) => string = g;
h("hello");`, "bug:3")
}

func TestOptionalParameterHiddenThenLengthened(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = (n?: number) => (n ?? 1).toFixed();
const g: () => string = f;
const h: (s: string) => string = g;`, "bug:3")
}

func TestRestParameterHiddenThenLengthened(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = (...values: number[]) => values.length.toFixed();
const g: () => string = f;
const h: (s: string) => string = g;`, "bug:3")
}

func TestWrapperAndCompatibleLengthening(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = (n: number = 1) => n.toFixed();
const g: () => string = f;
const safe: (s: string) => string = () => f();
const compatible: (n: number) => string = g;
safe("hello");
compatible(2);`)
}

func TestFunctionIgnoringAdditionalArguments(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = () => "ok";
const g: () => string = f;
const h: (s: string) => string = g;`)
}

func TestLongerAliasChain(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const f = (n: number = 1) => n.toFixed();
const g: () => string = f;
const alias = g;
const h: (s: string) => string = alias;`, "bug:4")
}

func TestExternalOrMutableAliasNeedsReview(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `declare const external: () => string;
const unknown: (s: string) => string = external;
const f = (n: number = 1) => n.toFixed();
let g: () => string = f;
const h: (s: string) => string = g;`, "review:2", "review:5")
}
