//// [tests/cases/compiler/soundElaborationNested.ts] ////

//// [soundElaborationNested.ts]
class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface Inv<T> {
    produce(): T;
    consume: (value: T) => void;
}

// The explanation walk has depth one. The outermost failure is explained member by member, so
// the chain names `inner`, the member that fails. The failure inside that member is reported
// as the variance verdict alone: it is not explained a second time, because a nested
// explanation is what turns the cost of this path from linear in the target's members into a
// tree that grows with nesting depth.
interface Outer<T> {
    inner: Inv<T>;
    other: Inv<T>;
}

declare const narrow: Outer<Dog>;
const wide: Outer<Animal> = narrow;


//// [soundElaborationNested.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const wide = narrow;
