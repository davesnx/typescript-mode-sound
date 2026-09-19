//// [tests/cases/compiler/soundElaborationBounded.ts] ////

//// [soundElaborationBounded.ts]
class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

// `consume` is a function-typed property, so its parameter is contravariant under
// strictFunctionTypes alone. `Inv<T>` therefore measures Invariant with and without sound
// mode, and the assignment below fails either way. What differs is the explanation. The
// checker normally throws the variance verdict away and re-walks the structure to build a
// chain that restates it. Sound mode makes Invariant the common case, so that re-walk stops
// being an explanation and becomes the main path, and its cost grows with nesting depth.
interface Inv<T> {
    produce(): T;
    consume: (value: T) => void;
}

declare const narrow: Inv<Dog>;
const wide: Inv<Animal> = narrow;


//// [soundElaborationBounded.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const wide = narrow;
