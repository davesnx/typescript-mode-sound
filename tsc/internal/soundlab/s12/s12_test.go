package s12

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestDependentConstraintInDistributiveBranch(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Show<A, B extends A> = [A, B];
type Bad<A, B extends A> =
  A extends unknown ? [A, B] : never;
type Pair = Bad<"left" | "right", "left">;
`, "review:3")
}

func TestNonDistributiveAndGuardedBranches(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Show<A, B extends A> = [A, B];
type NonDistributive<A, B extends A> =
  [A] extends [unknown] ? Show<A, B> : never;
type Guarded<A, B extends A> =
  A extends unknown ? B extends A ? Show<A, B> : never : never;
type OnlyB<A, B extends A> =
  A extends unknown ? B : never;
`)
}

func TestOnlyDependentConstraintsAreReviewed(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `type Independent<A, B extends string> =
  A extends unknown ? [A, B] : never;
type BadFalse<A, B extends A> =
  A extends unknown ? B extends A ? never : [A, B] : never;
type SafeAlternative<A, B extends A> =
  A extends unknown ? B extends string ? [A] : [B] : never;
`, "review:4")
}
