//// [tests/cases/compiler/soundArrayIdentityDeterminism.ts] ////

//// [soundArrayIdentityDeterminism.ts]
class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

// A conditional type's `extends` clause is a classification question, not a value flow:
// nothing is written anywhere, the program is only asking which branch applies. So it keeps
// TypeScript's covariant answer, and `Dog[] extends Animal[]` is true. The assignment below
// writes a value into a target this program declared, so it is checked by the sound rule and
// rejected. The two answers differ on purpose: that is what selecting the relation per site
// buys, and what reading the rule off whichever node the checker was on could not express.
type Assignable<S, T> = S extends T ? "yes" : "no";
const throughConditional: Assignable<Dog[], Animal[]> = "yes";
declare const dogs: Dog[];
const throughAssignment: Animal[] = dogs;

// A generic element inside a conditional type is still not decided before instantiation. The
// permissive instantiation replaces T with the wildcard type, which is related to and from
// every type, and answering the element question by identity there would resolve the
// conditional to its false branch for every T, including T = the element type itself.
type WrapsTo<T> = T[] extends Animal[] ? "yes" : "no";
const wrapsDog: WrapsTo<Dog> = "yes";
const wrapsAnimal: WrapsTo<Animal> = "yes";


//// [soundArrayIdentityDeterminism.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const throughConditional = "yes";
const throughAssignment = dogs;
const wrapsDog = "yes";
const wrapsAnimal = "yes";
