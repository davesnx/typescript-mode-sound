//// [tests/cases/compiler/soundFreshnessReturn.ts] ////

//// [soundFreshnessReturn.ts]
// A function that returns an object literal constructs it right there, so at the moment it is
// returned nothing else holds a reference to it and widening it to the declared return type is
// safe. The inferred-return-type widening erases that fact before any comparison runs, so the
// carrier restores it on the source side.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface Holder {
    pet: Animal;
}

declare const dog: Dog;

// Accepted: the literal is constructed in the return expression.
const makeDirect: () => Holder = () => ({ pet: dog });
function makeStatement(): Holder {
    return { pet: dog };
}

// Rejected: the value goes through a variable first, which is a live binding of its own, so
// widening it there is observable through that binding.
const makeBound: () => Holder = () => {
    const held = { pet: dog };
    return held;
};


//// [soundFreshnessReturn.js]
"use strict";
// A function that returns an object literal constructs it right there, so at the moment it is
// returned nothing else holds a reference to it and widening it to the declared return type is
// safe. The inferred-return-type widening erases that fact before any comparison runs, so the
// carrier restores it on the source side.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// Accepted: the literal is constructed in the return expression.
const makeDirect = () => ({ pet: dog });
function makeStatement() {
    return { pet: dog };
}
// Rejected: the value goes through a variable first, which is a live binding of its own, so
// widening it there is observable through that binding.
const makeBound = () => {
    const held = { pet: dog };
    return held;
};
