//// [tests/cases/compiler/soundCatchAny.ts] ////

//// [soundCatchAny.ts]
// An explicit `: any` annotation on a catch variable defeats every other sound-mode gate, since
// `any` is assignable to and from everything. `--strict` already makes a bare `catch (e)`
// `unknown` via useUnknownInCatchVariables; only the explicit `any` annotation still gets
// through, and sound mode closes that.
try {
    // ...
} catch (e: any) {
    console.log(e);
}

// `unknown` is the sound, recommended replacement, and stays accepted.
try {
    // ...
} catch (e: unknown) {
    console.log(e);
}

// A bare, unannotated catch variable is already `unknown` under `--strict` and stays accepted.
try {
    // ...
} catch (e) {
    console.log(e);
}


//// [soundCatchAny.js]
"use strict";
// An explicit `: any` annotation on a catch variable defeats every other sound-mode gate, since
// `any` is assignable to and from everything. `--strict` already makes a bare `catch (e)`
// `unknown` via useUnknownInCatchVariables; only the explicit `any` annotation still gets
// through, and sound mode closes that.
try {
    // ...
}
catch (e) {
    console.log(e);
}
// `unknown` is the sound, recommended replacement, and stays accepted.
try {
    // ...
}
catch (e) {
    console.log(e);
}
// A bare, unannotated catch variable is already `unknown` under `--strict` and stays accepted.
try {
    // ...
}
catch (e) {
    console.log(e);
}
