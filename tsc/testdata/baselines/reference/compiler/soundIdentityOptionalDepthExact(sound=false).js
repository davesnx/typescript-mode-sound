//// [tests/cases/compiler/soundIdentityOptionalDepthExact.ts] ////

//// [lib.d.ts]
interface LibOpts {
    inner?: { flag?: boolean };
}

//// [main.ts]
interface MainOpts {
    inner?: { flag?: boolean };
}
interface MainWrong {
    inner?: { flag?: string };
}
interface Holder {
    opts: LibOpts;
}

declare const own: { opts: MainOpts };
const accepted: Holder = own;

declare const wrong: { opts: MainWrong };
const rejected: Holder = wrong;

export { accepted, rejected };


//// [main.js]
const accepted = own;
const rejected = wrong;
export { accepted, rejected };
