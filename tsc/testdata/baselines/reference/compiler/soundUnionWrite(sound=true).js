//// [tests/cases/compiler/soundUnionWrite.ts] ////

//// [soundUnionWrite.ts]
// #33911: writing a common property of a union type is checked far too loosely today — the
// checker permits the write as long as the assigned value is assignable to *some* member's
// property type, rather than every member's. Sound mode requires the intersection instead.
interface Cat {
    type: "cat";
    value: string;
}
interface Dog {
    type: "dog";
    value: number;
}

function set(entity: Cat | Dog) {
    entity.value = "oops";
}

// Once narrowed to a single member, this is an ordinary property write and never reaches the
// union-write intersection rule at all: accepted under sound mode too.
function narrowed(entity: Cat | Dog) {
    if (entity.type === "cat") {
        entity.value = "ok";
    }
}

// Compound assignment routes through the same write-type computation, so it is covered too.
// (Both members here are number-like so the numeric `+=` operator is itself valid; the
// underlying literal ranges still don't overlap, so the write is unsound.)
interface A {
    kind: "a";
    count: 1 | 2;
}
interface B {
    kind: "b";
    count: 3 | 4;
}
function bump(x: A | B) {
    x.count += 1;
}

// A readonly member of the union is rejected by the pre-existing readonly rule, unrelated to
// (and unaffected by) this gate.
interface RO {
    kind: "ro";
    readonly value: string;
}
interface RW {
    kind: "rw";
    value: string;
}
function readonlyWrite(x: RO | RW) {
    x.value = "z";
}


//// [soundUnionWrite.js]
"use strict";
function set(entity) {
    entity.value = "oops";
}
// Once narrowed to a single member, this is an ordinary property write and never reaches the
// union-write intersection rule at all: accepted under sound mode too.
function narrowed(entity) {
    if (entity.type === "cat") {
        entity.value = "ok";
    }
}
function bump(x) {
    x.count += 1;
}
function readonlyWrite(x) {
    x.value = "z";
}
