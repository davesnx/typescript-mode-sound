package s13

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

const variants = `type Value =
  | { kind: "number"; value: number }
  | { kind: "string"; value: string };
`

func TestPartialAssign(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value) {
  Object.assign(input, { value: 42 });
}`, "bug:5")
}

func TestNarrowedTarget(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value) {
  if (input.kind === "number") {
    Object.assign(input, { value: 42 });
  }
}`)
}

func TestDiscriminantWrite(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value) {
  Object.assign(input, { kind: "number" });
}`, "bug:5")
}

func TestCompatibleWrite(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value) {
  Object.assign(input, { extra: true });
}`)
}

func TestWholeReplacement(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value): Value {
  input = { kind: "number", value: 42 };
  return input;
}`)
}

func TestUnknownSource(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value, patch: { value: number }) {
  Object.assign(input, patch);
}`, "review:5")
}

func TestShadowedObject(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, variants+`function update(input: Value) {
  const Object = { assign(_: Value, __: { value: number }) {} };
  Object.assign(input, { value: 42 });
}`)
}
