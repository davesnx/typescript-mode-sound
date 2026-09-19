//// [tests/cases/compiler/soundIdentityOptionalDepth.ts] ////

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

// `opts` is writable and declared here, so the property rule demands identity of `MainOpts` and
// `LibOpts`. Both spelling differences sit below it: `inner` at depth one, `flag` at depth two.
interface Holder {
    opts: LibOpts;
}

// Accepted: the two declarations say the same thing. The source is a live binding, so the
// freshness exemption does not apply and the rule really is what decides.
declare const own: { opts: MainOpts };
const accepted: Holder = own;

// Rejected: a real difference in the property type, which the normalisation does not touch.
declare const wrong: { opts: MainWrong };
const rejected: Holder = wrong;

// The other direction never reaches identity. The target property is declared here, so sound
// mode's exactOptionalPropertyTypes governs it, and the source's optional property comes from a
// declaration file, where it keeps its explicit `undefined`. Writing that `undefined` into the
// target is what the option forbids, and it is a different question from identity.
interface OwnHolder {
    opts: MainOpts;
}
declare const lib: { opts: LibOpts };
const intoOwn: OwnHolder = lib;

export { accepted, rejected, intoOwn };


//// [main.js]
const accepted = own;
const rejected = wrong;
const intoOwn = lib;
export { accepted, rejected, intoOwn };
