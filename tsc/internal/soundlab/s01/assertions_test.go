package s01

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestAssertionsAndWidening(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function examples(raw: unknown, loose: any, value: string | number) {
  const first = raw as string;
  const second = loose as number;
  const narrowed = value as string;
  const wider = "a" as string;
  const checked = typeof raw === "string" ? raw as string : "fallback";
  const frozen = { name: "Ada" } as const;
  const escaped = value as any;
  void [first, second, narrowed, wider, checked, frozen, escaped];
}
`, "review:2", "review:3", "review:4", "review:8")
}

func TestOtherAssertionForms(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function examples(raw: unknown, value: string) {
  const angle = <number>raw;
  const widened = value as unknown;
  const roundTrip = (value as unknown) as number;
  void [angle, widened, roundTrip];
}
`, "review:2", "bug:4")
}

func TestNonNullAndGuard(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function examples(value: string | null, uncertain: any, certain: string) {
  value!;
  uncertain!;
  certain!;
  if (value !== null) value!;
}
`, "review:2", "review:3")
}

func TestOptionalProperty(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function examples(person: { name?: string }) {
  person.name!;
  if (person.name !== undefined) person.name!;
}
`, "review:2")
}

func TestDefiniteNullAndDisjointBridge(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `function examples(value: string, nullable: null, fallback: string | null) {
  nullable!;
  const impossible = (value as unknown) as number;
  const sameKind = (value as unknown) as string;
  fallback!;
  void [impossible, sameKind];
}
`, "bug:2", "bug:3", "review:4", "review:5")
}
