//// [tests/cases/compiler/soundArrayIdentityDeterminism.ts] ////

//// [soundArrayIdentityDeterminism.ts]
class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

// The same array question, asked first through a conditional type and first through a plain
// assignment, must give the same answer: the rule is a property of the two types, not of the
// node the checker happens to be checking.
type Assignable<S, T> = S extends T ? "yes" : "no";
const throughConditional: Assignable<Dog[], Animal[]> = "no";
declare const dogs: Dog[];
const throughAssignment: Animal[] = dogs;

// A generic element inside a conditional type must not be decided before instantiation. The
// permissive instantiation replaces T with the wildcard type, which is related to and from
// every type; answering the element question by identity there would resolve the conditional
// to its false branch for every T, including T = the element type itself.
type WrapsTo<T> = T[] extends Animal[] ? "yes" : "no";
const wrapsDog: WrapsTo<Dog> = "no";
const wrapsAnimal: WrapsTo<Animal> = "yes";


//// [soundArrayIdentityDeterminism.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const throughConditional = "no";
const throughAssignment = dogs;
const wrapsDog = "no";
const wrapsAnimal = "yes";
