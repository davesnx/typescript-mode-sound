package s03

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

const types = `type Animal = { name: string };
type Dog = Animal & { bark(): void };
type ByName<T> = { [key: string]: T };
`

func TestWritableIndexWidening(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, types+`declare const dogs: ByName<Dog>;
const animals: ByName<Animal> = dogs;
animals["new"] = { name: "Nemo" };`, "bug:5")
}

func TestReadonlyView(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, types+`declare const dogs: ByName<Dog>;
const animals: { readonly [key: string]: Animal } = dogs;`)
}

func TestSameValueType(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, types+`declare const dogs: ByName<Dog>;
const alsoDogs: ByName<Dog> = dogs;`)
}

func TestReassignment(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, types+`declare const dogs: ByName<Dog>;
let animals: ByName<Animal> = {};
animals = dogs;`, "bug:6")
}
