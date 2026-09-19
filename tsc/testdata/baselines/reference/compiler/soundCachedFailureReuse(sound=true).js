//// [tests/cases/compiler/soundCachedFailureReuse.ts] ////

//// [soundCachedFailureReuse.ts]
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

// One failing pair, `Inv<Dog>` against `Inv<Animal>`, reached through three reporting sites.
// The relation cache records the failure once. Sound mode treats that record as authoritative
// while elaborating, rather than re-deriving the walk behind it at each site. The reuse is not
// meant to be visible: every site still reports, and every site reports the same text.
declare const narrow: Inv<Dog>;
declare function take(value: Inv<Animal>): void;

const assigned: Inv<Animal> = narrow;
take(narrow);
function returned(): Inv<Animal> {
    return narrow;
}


//// [soundCachedFailureReuse.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const assigned = narrow;
take(narrow);
function returned() {
    return narrow;
}
