package s10

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestAssignOverwritesGenericTarget(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function corrupt<T extends { value: number }>(target: T): T {
  Object.assign(target, { value: "hello" });
  return target;
}
`, "bug:2")
}

func TestAssignSafeAndShadowed(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function update<T extends { value: number }>(target: T): T {
  Object.assign(target, { value: 42 });
  return target;
}
`)
	labtest.Check(t, Analyze, `function test() {
  const Object = { assign<T>(target: T, source: { value: string }): T { return target; } };
  Object.assign({ value: 1 }, { value: "hello" });
}
`)
}
