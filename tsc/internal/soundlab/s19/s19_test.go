package s19

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestMissingMergedMembers(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `interface Person { name: string; greet(): string }
class Person {}
new Person().name.toUpperCase();
new Person().greet();
`, "bug:1", "bug:1")
}

func TestImplementedAndOptionalControls(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `interface Person { name: string; greet(): string; nickname?: string }
class Person {
  name = "Ada";
  greet() { return this.name; }
}
interface Inherited { name: string }
class Parent { name = "Ada" }
class Inherited extends Parent {}
interface Shape { area(): number }
interface Shape { label?: string }
class Shape { area() { return 1; } }
`)
}

func TestConstructorInstallationNeedsReview(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `interface Person { name: string }
class Person {
  constructor(install: boolean) {
    if (install) this.name = "Ada";
  }
}
`, "review:1")
}
