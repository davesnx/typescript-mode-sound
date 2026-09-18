//// [tests/cases/compiler/soundSpread.ts] ////

//// [soundSpread.ts]
// #50559: a conflicting key in a generic spread becomes `never`, and a `never`-typed value
// that exists at runtime is assignable to everything, so the checker's own claim (`T`) is false.
function modify<T extends { value: number }>(a: T): T {
    return { ...a, value: "abc" };
}

// A key not present in the constraint of T can never conflict, so this generic spread stays
// accepted under sound mode too (study 03 §6.2, the ordinary tagging pattern).
function tag<T extends object>(obj: T, tagValue: string) {
    return { ...obj, tag: tagValue };
}

// The #28234 case itself: a bare intersection return type is always assignable back to each of
// its constituents regardless of what the other constituent overwrote. Sound mode's Omit-based
// result is not assignable to `A & B` when a key genuinely conflicts.
function merge<A extends object, B extends object>(a: A, b: B): A & B {
    return { ...a, ...b };
}

// Two concrete spread operands with a conflicting property type silently produced `never` with
// no diagnostic at all; sound mode reports it instead of letting it flow.
const okSpread = { ...{ x: 1 }, ...{ x: 2 } };
const conflictSpread = { ...{ x: 1 }, ...{ x: "s" } };

// The options-over-defaults pattern is already sound via the concrete algorithm's optional-key
// handling (study 03 rule 1); this is a regression check that the generic-branch change above
// leaves the concrete path untouched.
interface Opts {
    a: number;
    b: string;
    c: boolean;
}
const defaults: Opts = { a: 1, b: "x", c: true };
function withDefaults(opts: Partial<Opts>): Opts {
    return { ...defaults, ...opts };
}


//// [soundSpread.js]
"use strict";
// #50559: a conflicting key in a generic spread becomes `never`, and a `never`-typed value
// that exists at runtime is assignable to everything, so the checker's own claim (`T`) is false.
function modify(a) {
    return { ...a, value: "abc" };
}
// A key not present in the constraint of T can never conflict, so this generic spread stays
// accepted under sound mode too (study 03 §6.2, the ordinary tagging pattern).
function tag(obj, tagValue) {
    return { ...obj, tag: tagValue };
}
// The #28234 case itself: a bare intersection return type is always assignable back to each of
// its constituents regardless of what the other constituent overwrote. Sound mode's Omit-based
// result is not assignable to `A & B` when a key genuinely conflicts.
function merge(a, b) {
    return { ...a, ...b };
}
// Two concrete spread operands with a conflicting property type silently produced `never` with
// no diagnostic at all; sound mode reports it instead of letting it flow.
const okSpread = { ...{ x: 1 }, ...{ x: 2 } };
const conflictSpread = { ...{ x: 1 }, ...{ x: "s" } };
const defaults = { a: 1, b: "x", c: true };
function withDefaults(opts) {
    return { ...defaults, ...opts };
}
