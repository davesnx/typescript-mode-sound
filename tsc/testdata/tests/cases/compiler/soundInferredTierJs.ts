// @sound: true,false
// @allowJs: true
// @checkJs: true
// @noEmit: true

// The inferred tier. A JavaScript file under checkJs gets its types from JSDoc comments and
// from inference, never from annotation syntax a checker verified, so the sound gates do not
// apply to the code inside it. Its declarations are still consumed as checked from the
// outside: only the site moves the boundary, never the target.

// @filename: shapes.ts
export class Animal {
    private brand: void = undefined;
}
export class Dog extends Animal {
    bark(): void {}
}
export interface AnimalHolder {
    pet: Animal;
}
export declare function tsTake(animals: Animal[]): void;

// @filename: lib.js
/** @typedef {import("./shapes").Animal} Animal */
/** @typedef {import("./shapes").Dog} Dog */

/**
 * @param {Animal[]} animals
 * @returns {void}
 */
export function jsTake(animals) {}

/**
 * Inside the JavaScript file the gates do not apply: this write is accepted even though the
 * target is a JSDoc-annotated array of the wider type.
 * @param {Dog[]} dogs
 * @param {{pet: Dog}} dogHolder
 * @returns {void}
 */
export function insideJs(dogs, dogHolder) {
    jsTake(dogs);
    /** @type {import("./shapes").AnimalHolder} */
    const holder = dogHolder;
    // The site is JavaScript, so writing into a TypeScript-declared target is accepted too.
    tsTakeRef(dogs);
}

/** @param {Animal[]} animals */
function tsTakeRef(animals) {}

// @filename: main.ts
import { Dog, AnimalHolder } from "./shapes";
/* @sound assume ./lib */
import { jsTake } from "./lib";

declare const dogs: Dog[];
declare const dogHolder: { pet: Dog };

// Rejected: a TypeScript site writing into the JavaScript function's JSDoc-annotated
// parameter. The declaration is consumed as checked from the outside.
jsTake(dogs);

// Rejected: an ordinary TypeScript target, for contrast.
const holder: AnimalHolder = dogHolder;
