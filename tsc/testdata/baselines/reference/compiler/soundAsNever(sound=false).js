//// [tests/cases/compiler/soundAsNever.ts] ////

//// [soundAsNever.ts]
// `never` is comparable to everything as a source, so `x as never` always type-checks today:
// a four-character universal cast, shorter than `as unknown as T`. Sound mode bans it outright.
function toNever(x: string) {
    const n = x as never;
    return n;
}

// The ordinary exhaustiveness-check idiom does not use `as never`, and stays accepted.
function assertNever(x: never): never {
    throw new Error(String(x));
}
type Status = "a" | "b";
function handle(s: Status): number {
    switch (s) {
        case "a":
            return 1;
        case "b":
            return 2;
        default:
            return assertNever(s);
    }
}


//// [soundAsNever.js]
"use strict";
// `never` is comparable to everything as a source, so `x as never` always type-checks today:
// a four-character universal cast, shorter than `as unknown as T`. Sound mode bans it outright.
function toNever(x) {
    const n = x;
    return n;
}
// The ordinary exhaustiveness-check idiom does not use `as never`, and stays accepted.
function assertNever(x) {
    throw new Error(String(x));
}
function handle(s) {
    switch (s) {
        case "a":
            return 1;
        case "b":
            return 2;
        default:
            return assertNever(s);
    }
}
