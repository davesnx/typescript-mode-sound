package s04

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestDetachedReceiver(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Counter { count = 0; increment() { this.count++; } }
const counter = new Counter();
const increment = counter.increment;
increment();`, "bug:4")
}

func TestBoundAndReceiverFree(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Counter {
  count = 0;
  increment() { this.count++; }
  value() { return 1; }
  arrow = () => this.count;
}
const counter = new Counter();
const bound = counter.increment.bind(counter);
bound();
const value = counter.value;
value();
counter.increment();`)
}

func TestArrowPropertyNeedsNoReceiver(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Counter {
  count = 1;
  arrow = () => this.count;
}
const arrow = new Counter().arrow;
arrow();`)
}

func TestUnknownMethodBodyIsReview(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `interface Task { run(): void }
function invoke(task: Task) {
  const run = task.run;
  run();
}`, "review:4")
}

func TestOverrideAndArrowCapture(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Base { method() { return 1; } }
class Derived extends Base { count = 5; method() { return this.count; } }
class Further extends Derived {}
function use(base: Base) {
  const method = base.method;
  method();
}
class Outer { count = 1; method() { const read = () => this.count; return read(); } }
const outer = new Outer().method;
outer();`, "bug:6", "bug:10")
}

func TestTransitiveOverride(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Base { method() { return 1; } }
class Middle extends Base {}
class Derived extends Middle { count = 5; method() { return this.count; } }
const base: Base = new Derived();
const method = base.method;
method();`, "bug:6")
}

func TestNestedFunctionDoesNotReadMethodReceiver(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const obj = {
  method() {
    function inner(this: { value: number }) { return this.value; }
    return inner.call({ value: 1 });
  },
};
const method = obj.method;
method();`)
}
