package s05

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestReadonlyAssignment(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const view: { readonly name: string } = { name: "Ada" };
const editable: { name: string } = view;
editable.name = "Grace";`, "bug:2")
}

func TestGetterOnlyAndAssignmentExpression(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Source {
  get name(): string { return "Ada"; }
}
let editable: { name: string } = { name: "Grace" };
editable = new Source();
editable.name = "Other";`, "bug:5")
}

func TestInheritedAndMappedReadonly(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `interface Base { readonly name: string }
interface View extends Base {}
type Editable = { -readonly [K in keyof View]: View[K] };
declare const view: View;
const editable: Editable = view;`, "bug:5")
}

func TestSafeViewAndCopy(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const mutable: { name: string } = { name: "Ada" };
const view: { readonly name: string } = mutable;
const copy: { name: string } = { ...view };
copy.name = "Grace";
const another: { name: string } = { name: view.name };`)
}
