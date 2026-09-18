//// [tests/cases/compiler/soundArrayIsArrayNarrowing.ts] ////

//// [soundArrayIsArrayNarrowing.ts]
// `Array.isArray` is declared as `(arg: any) => arg is any[]`. Narrowing through it must keep
// working under sound mode: the predicate's target is a lib declaration and the narrowed value
// is not being written through.

function lengthOf(x: unknown): number {
    if (Array.isArray(x)) {
        return x.length;
    }
    return 0;
}

function joinOrSelf(x: string | string[]): string {
    if (Array.isArray(x)) {
        return x.join(",");
    }
    return String(x);
}

declare const maybeReadonly: readonly string[] | string;
function readonlyLength(): number {
    if (Array.isArray(maybeReadonly)) {
        return maybeReadonly.length;
    }
    return 0;
}


//// [soundArrayIsArrayNarrowing.js]
"use strict";
// `Array.isArray` is declared as `(arg: any) => arg is any[]`. Narrowing through it must keep
// working under sound mode: the predicate's target is a lib declaration and the narrowed value
// is not being written through.
function lengthOf(x) {
    if (Array.isArray(x)) {
        return x.length;
    }
    return 0;
}
function joinOrSelf(x) {
    if (Array.isArray(x)) {
        return x.join(",");
    }
    return String(x);
}
function readonlyLength() {
    if (Array.isArray(maybeReadonly)) {
        return maybeReadonly.length;
    }
    return 0;
}
