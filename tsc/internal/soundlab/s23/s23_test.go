package s23

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestConcreteAndSafeGetTraps(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const target = { run: () => "ready" };
const broken = new Proxy(target, { get() { return 42; } });
broken.run();
const working = new Proxy(target, { get() { return target.run; } });
working.run();
const transparent = new Proxy(target, {});
transparent.run();
target.run();
new Proxy(target, { get: () => 42 }).run();`, "bug:3", "bug:9")
}

func TestUnknownHandlerAndReturn(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `const target = { run: () => "ready" };
const handler: ProxyHandler<typeof target> = { get(t, key) { return Reflect.get(t, key); } };
const dynamic = new Proxy(target, handler);
dynamic.run();
const uncertain = new Proxy(target, { get(t, key) { return Reflect.get(t, key); } });
uncertain.run();`, "review:4", "review:6")
}

func TestShadowedConstructorAndReassignedProxy(t *testing.T) {
	t.Parallel()
	labtest.Check(t, Analyze, `class Proxy {
  constructor(target: object, handler: object) {}
  run() { return "ready"; }
}
const target = { run: () => "ready" };
new Proxy(target, { get: () => 42 }).run();
let reassigned = new globalThis.Proxy(target, { get: () => 42 });
reassigned = new globalThis.Proxy(target, {});
reassigned.run();`)
}
