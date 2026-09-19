//// [tests/cases/compiler/soundFreshnessNested.ts] ////

//// [soundFreshnessNested.ts]
// The rule is recursive through property assignments only. Both objects in `{ a: { b } }` are
// constructed in the return expression, so both are unaliased at their own level. A property
// whose value is a binding carries a reference in, and that binding is judged on its own.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface Inner {
    pet: Animal;
}
interface Outer {
    inner: Inner;
}

declare const dog: Dog;

// Accepted: both levels are constructed in the return expression.
const nested: () => Outer = () => ({ inner: { pet: dog } });

// Rejected: the inner object is a live binding.
const held = { pet: dog };
const withBinding: () => Outer = () => ({ inner: held });


//// [soundFreshnessNested.js]
"use strict";
// The rule is recursive through property assignments only. Both objects in `{ a: { b } }` are
// constructed in the return expression, so both are unaliased at their own level. A property
// whose value is a binding carries a reference in, and that binding is judged on its own.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// Accepted: both levels are constructed in the return expression.
const nested = () => ({ inner: { pet: dog } });
// Rejected: the inner object is a live binding.
const held = { pet: dog };
const withBinding = () => ({ inner: held });
