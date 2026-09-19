//// [tests/cases/compiler/soundValueFlowSites.ts] ////

//// [soundValueFlowSites.ts]
// Every kind of value-flow site asks the sound relation, because each one writes a value
// somewhere the program declared. The element types are declared here, in sound-compiled
// source, so the array is a value this program can write through.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

declare const dogs: Dog[];

// assignment through a variable declaration
const viaDeclaration: Animal[] = dogs;

// assignment through an expression
declare let viaAssignment: Animal[];
viaAssignment = dogs;

// argument
declare function take(animals: Animal[]): void;
take(dogs);

// return
function viaReturn(): Animal[] {
    return dogs;
}

// property initializer
class Holder {
    pets: Animal[] = dogs;
}

// element of an array literal being widened
const viaElement: Animal[][] = [dogs];

// default parameter
function viaDefault(animals: Animal[] = dogs): void {}


//// [soundValueFlowSites.js]
"use strict";
// Every kind of value-flow site asks the sound relation, because each one writes a value
// somewhere the program declared. The element types are declared here, in sound-compiled
// source, so the array is a value this program can write through.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// assignment through a variable declaration
const viaDeclaration = dogs;
viaAssignment = dogs;
take(dogs);
// return
function viaReturn() {
    return dogs;
}
// property initializer
class Holder {
    pets = dogs;
}
// element of an array literal being widened
const viaElement = [dogs];
// default parameter
function viaDefault(animals = dogs) { }
