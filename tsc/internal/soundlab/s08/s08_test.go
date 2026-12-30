package s08

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestSparseForOf(t *testing.T) {
	t.Parallel()

	labtest.Check(t, Analyze, `const values = new Array<number>(1);
for (const value of values) {
  value.toFixed();
}`, "bug:3")
	labtest.Check(t, Analyze, `for (const value of new Array<number>(2)) {
  if (value !== undefined) value.toFixed();
}`)
	labtest.Check(t, Analyze, `for (const value of [1, 2]) {
  value.toFixed();
}`)
	labtest.Check(t, Analyze, `const values = new Array<number>(0);
for (const value of values) value.toFixed();`)
	labtest.Check(t, Analyze, `const values = new Array<number>(1);
values[0] = 2;
for (const value of values) value.toFixed();`, "review:3")
	labtest.Check(t, Analyze, `declare const items: number[];
for (const value of items) value.toFixed();`)
	labtest.Check(t, Analyze, `const values = new Array<number>(1);
for (const value of values) {
  if (value !== Math.random()) value.toFixed();
}`, "bug:3")
	labtest.Check(t, Analyze, `for (const value of new Array<number>(1)) {
  value?.toFixed();
}`)
	labtest.Check(t, Analyze, `const Array: new <T>(length: number) => T[] = globalThis.Array;
for (const value of new Array<number>(1)) value.toFixed();`)
}
