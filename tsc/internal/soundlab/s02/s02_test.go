package s02

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestExplicitPredicates(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function isSmallNumber(x: unknown): x is number {
  return typeof x === "number" && x < 10;
}`, "bug:1")
	labtest.Check(t, Analyze, `function isNumber(x: unknown): x is number {
  return typeof x === "number";
}`)
	labtest.Check(t, Analyze, `const isString = (x: unknown): x is string => typeof x === "string";
const isNotNumber = (x: unknown): x is number => typeof x !== "number";`, "bug:2")
	labtest.Check(t, Analyze, `function uncertain(x: unknown): x is number {
  return Boolean(x);
}`, "review:1")
	labtest.Check(t, Analyze, `function short(x: unknown): x is string {
  return typeof x === "string" && x.length < 10;
}`, "review:1")
	labtest.Check(t, Analyze, `function unrelated(x: unknown, y: number): x is number {
  return typeof x === "number" && y < 10;
}`, "review:1")
	labtest.Check(t, Analyze, `function onlyOne(x: 1): x is 1 {
  return typeof x === "number" && x < 10;
}`, "review:1")
}
