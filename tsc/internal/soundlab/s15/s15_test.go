package s15

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

const animals = `type Animal = { name: string };
type Dog = Animal & { bark(): void };
`

func TestCopyMethodReturnsBackingArray(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, animals+`class Kennel<T> {
  constructor(private dogs: T[]) {}
  copy(): T[] { return this.dogs; }
}`, "review:5")
}

func TestShallowCopySameElementType(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, animals+`function copy(rows: Dog[][]): Dog[][] {
  return rows.slice();
}
function spread(rows: Dog[][]): Dog[][] {
  return [...rows];
}
class Kennel<T> {
  constructor(private dogs: T[]) {}
  copy(): T[] { return this.dogs.slice(); }
}`)
}

func TestFreshOuterArrayAndReadonlyView(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, animals+`function copy(dogs: readonly Dog[]): Animal[] {
  const out: Animal[] = [];
  for (const dog of dogs) out.push(dog);
  return out;
}
function view(dogs: Dog[]): readonly Animal[] {
  return dogs;
}`)
}
