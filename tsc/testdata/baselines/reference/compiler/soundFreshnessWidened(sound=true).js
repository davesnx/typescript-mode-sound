//// [tests/cases/compiler/soundFreshnessWidened.ts] ////

//// [soundFreshnessWidened.ts]
// Freshness is a property of the expression, not of the type. Once the literal has been
// widened into a declared variable, every later use is a use of that variable, and the
// carrier must not reach it.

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

// Rejected: the literal was widened into `stored` first.
const stored = { pet: dog };
function passThrough(): Holder {
    return stored;
}

// Rejected: returning a parameter, which the caller owns.
function fromParameter(given: { pet: Dog }): Holder {
    return given;
}

// Accepted: constructed in the return expression, even inside a conditional.
function conditional(flag: boolean): Holder {
    if (flag) {
        return { pet: dog };
    }
    return { pet: dog };
}


//// [soundFreshnessWidened.js]
"use strict";
// Freshness is a property of the expression, not of the type. Once the literal has been
// widened into a declared variable, every later use is a use of that variable, and the
// carrier must not reach it.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// Rejected: the literal was widened into `stored` first.
const stored = { pet: dog };
function passThrough() {
    return stored;
}
// Rejected: returning a parameter, which the caller owns.
function fromParameter(given) {
    return given;
}
// Accepted: constructed in the return expression, even inside a conditional.
function conditional(flag) {
    if (flag) {
        return { pet: dog };
    }
    return { pet: dog };
}
