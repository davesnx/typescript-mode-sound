package s09

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestHiddenProperty(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const actual = { id: 1, name: 42 };
const visible: { id: number } = actual;
const result = { name: "Ada", ...visible };
result.name.toUpperCase();`, "bug:3")
}

func TestOpaqueParameter(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function rename(visible: { id: number }) {
  return { name: "Ada", ...visible };
}`, "review:2")
}

func TestSafeControls(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const actual = { id: 1, name: "Grace" };
const visible: { id: number } = actual;
const same = { name: "Ada", ...visible };
const fresh = { name: "Ada", ...{ id: 2 } };
const inferred = { id: 3 };
const exact = { name: "Ada", ...inferred };
const last = { ...visible, name: "Ada" };
same.name.toUpperCase();
fresh.name.toUpperCase();
exact.name.toUpperCase();
last.name.toUpperCase();`)
}
