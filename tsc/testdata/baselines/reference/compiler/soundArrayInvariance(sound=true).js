//// [tests/cases/compiler/soundArrayInvariance.ts] ////

//// [soundArrayInvariance.ts]
class Animal {}
class Dog extends Animal {
    bark(): void {}
}
class Cat extends Animal {}

// Mutable array covariance lets a write through a wider-typed parameter corrupt the narrower
// array a caller still holds a reference to (study 01 §2.3): `Dog[]` must be invariant in
// its element type, not covariant, once it can be written through.
function fillWithCat(animals: Animal[]) {
    animals.push(new Cat());
}
const dogs: Dog[] = [new Dog()];
fillWithCat(dogs);

// A readonly view has no write position left to make unsound, so it stays covariant, exactly
// as today.
function readAll(animals: readonly Animal[]) {
    return animals.length;
}
readAll(dogs);

// Same rule for a plain array binding, not just a class hierarchy.
const s: string[] = ["a"];
const wide: (string | number)[] = s;

// A freshly built array literal has no other live binding to protect: nothing else aliases it
// yet, so widening it here is safe and this stays accepted under sound mode too.
const xs: (string | number)[] = ["a"];


//// [soundArrayInvariance.js]
"use strict";
class Animal {
}
class Dog extends Animal {
    bark() { }
}
class Cat extends Animal {
}
// Mutable array covariance lets a write through a wider-typed parameter corrupt the narrower
// array a caller still holds a reference to (study 01 §2.3): `Dog[]` must be invariant in
// its element type, not covariant, once it can be written through.
function fillWithCat(animals) {
    animals.push(new Cat());
}
const dogs = [new Dog()];
fillWithCat(dogs);
// A readonly view has no write position left to make unsound, so it stays covariant, exactly
// as today.
function readAll(animals) {
    return animals.length;
}
readAll(dogs);
// Same rule for a plain array binding, not just a class hierarchy.
const s = ["a"];
const wide = s;
// A freshly built array literal has no other live binding to protect: nothing else aliases it
// yet, so widening it here is safe and this stays accepted under sound mode too.
const xs = ["a"];
