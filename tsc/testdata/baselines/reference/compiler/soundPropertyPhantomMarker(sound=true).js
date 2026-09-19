//// [tests/cases/compiler/soundPropertyPhantomMarker.ts] ////

//// [soundPropertyPhantomMarker.ts]
// A phantom variance marker carries a type argument that no holder of the value can observe.
// Calling it needs an argument of type `never`, which no expression produces: an assertion to
// `never` is rejected by sound mode, an ambient declaration is a trust boundary, and a
// narrowing branch that reaches `never` is unreachable. Every other observation on a function
// value ignores its type arguments. So the property is exempt from invariance.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

// Accepted: the property's type is a marker, callable only with `never`.
interface DogVariance {
    _A: (_: never) => Dog;
}
interface AnimalVariance {
    _A: (_: never) => Animal;
}
declare const dogVariance: DogVariance;
const widened: AnimalVariance = dogVariance;

// Rejected: the property's type has a member besides its call signature, and that member
// exposes the type argument.
interface DogExposed {
    marker: { (_: never): Dog; extra: Dog };
}
interface AnimalExposed {
    marker: { (_: never): Animal; extra: Animal };
}
declare const dogExposed: DogExposed;
const exposedWide: AnimalExposed = dogExposed;

// Rejected: a marker that can actually be called is observable through its return value.
interface DogCallable {
    marker: (x: string) => Dog;
}
interface AnimalCallable {
    marker: (x: string) => Animal;
}
declare const dogCallable: DogCallable;
const callableWide: AnimalCallable = dogCallable;


//// [soundPropertyPhantomMarker.js]
"use strict";
// A phantom variance marker carries a type argument that no holder of the value can observe.
// Calling it needs an argument of type `never`, which no expression produces: an assertion to
// `never` is rejected by sound mode, an ambient declaration is a trust boundary, and a
// narrowing branch that reaches `never` is unreachable. Every other observation on a function
// value ignores its type arguments. So the property is exempt from invariance.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const widened = dogVariance;
const exposedWide = dogExposed;
const callableWide = dogCallable;
