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
function entry(full: boolean) {
    return full ? { kind: "full" as const, score: 1 } : { kind: "empty" as const };
}
function clear(full: boolean) {
    const row = entry(full);
    if (row.kind === "empty") delete row.score;
    delete row.score;
}
function erase(row: { score: number; extra?: number }, key: "score" | "extra") {
    delete row[key];
}
function cleanup(node: { kind: "element"; e: string | undefined } | { kind: "text"; e?: string }) {
    if (node.kind === "text") delete node.e;
    delete node.e;
}
type Parsed = { [k: string]: unknown; _: string[] };
function reparse(saved: Parsed, parse: () => Parsed) {
    const view: { readonly [k: string]: unknown } = saved;
    const writable: { [k: string]: unknown } = saved;
    for (const k in saved) delete saved[k];
    saved._ = parse()._;
    for (const k in saved) saved[k] = 1;
}
function eraseIndex(data: { [k: string]: unknown; readonly [k: number]: number }) {
    delete data.extra;
    for (const k in data) delete data[k];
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
function entry(full) {
    return full ? { kind: "full", score: 1 } : { kind: "empty" };
}
function clear(full) {
    const row = entry(full);
    if (row.kind === "empty")
        delete row.score;
    delete row.score;
}
function erase(row, key) {
    delete row[key];
}
function cleanup(node) {
    if (node.kind === "text")
        delete node.e;
    delete node.e;
}
function reparse(saved, parse) {
    const view = saved;
    const writable = saved;
    for (const k in saved)
        delete saved[k];
    saved._ = parse()._;
    for (const k in saved)
        saved[k] = 1;
}
function eraseIndex(data) {
    delete data.extra;
    for (const k in data)
        delete data[k];
}
