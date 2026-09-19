//// [tests/cases/compiler/soundPropertyOptionalUndefined.ts] ////

//// [soundPropertyOptionalUndefined.ts]
// An optional property reads as `T | undefined` under every view, so whether its declared type
// carries the internal `missing` marker or an explicit `undefined` cannot change any read. The
// only difference is permission to write an explicit `undefined`, which
// exactOptionalPropertyTypes governs on its own. So the invariance question is about `T`, and
// the two spellings of the same optional property are identical for it.

interface Terse {
    a?: number;
}
interface Explicit {
    a?: number | undefined;
}

// Accepted, and this is the shape the rule exists for. Ordinary exactOptionalPropertyTypes
// accepts this direction, so before the normalisation it was the invariance rule that rejected
// it, because `number | missing` and `number | undefined` are not identical types. The source
// is a live binding, so the freshness exemption does not apply and the rule really is what
// decides.
declare const terse: Terse;
const toExplicit: Explicit = terse;

// Rejected: a real difference in the property type, which the normalisation does not touch.
interface Other {
    a?: string;
}
const toOther: Other = terse;

// Rejected: the target property is required, so a read through it is not `T | undefined` and
// the normalisation does not apply.
interface RequiredSlot {
    a: number | undefined;
}
const toRequired: RequiredSlot = terse;

// Control only. Ordinary exactOptionalPropertyTypes rejects this direction before the
// invariance rule is consulted, so it is not evidence about the rule either way.
declare const explicit: Explicit;
const toTerse: Terse = explicit;


//// [soundPropertyOptionalUndefined.js]
"use strict";
// An optional property reads as `T | undefined` under every view, so whether its declared type
// carries the internal `missing` marker or an explicit `undefined` cannot change any read. The
// only difference is permission to write an explicit `undefined`, which
// exactOptionalPropertyTypes governs on its own. So the invariance question is about `T`, and
// the two spellings of the same optional property are identical for it.
const toExplicit = terse;
const toOther = terse;
const toRequired = terse;
const toTerse = explicit;
