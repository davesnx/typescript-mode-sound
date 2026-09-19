//// [tests/cases/compiler/soundPropertyFresh.ts] ////

//// [soundPropertyFresh.ts]
// A fresh object literal has exactly one live binding at the point it is written, so widening
// it there cannot be observed through another alias. Once it has been assigned to a variable
// the variable is a live binding of its own, and the widening is observable again.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface AnimalHolder {
    pet: Animal;
}

declare const dog: Dog;

// Accepted: the literal is constructed at the target's type.
const direct: AnimalHolder = { pet: dog };

// Rejected: `bound` is a live binding whose own type has a narrower property.
const bound = { pet: dog };
const viaBinding: AnimalHolder = bound;


//// [soundPropertyFresh.js]
"use strict";
// A fresh object literal has exactly one live binding at the point it is written, so widening
// it there cannot be observed through another alias. Once it has been assigned to a variable
// the variable is a live binding of its own, and the widening is observable again.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// Accepted: the literal is constructed at the target's type.
const direct = { pet: dog };
// Rejected: `bound` is a live binding whose own type has a narrower property.
const bound = { pet: dog };
const viaBinding = bound;
