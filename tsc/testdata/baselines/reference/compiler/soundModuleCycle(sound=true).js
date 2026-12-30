//// [tests/cases/compiler/soundModuleCycle.ts] ////

//// [main.ts]
import { text } from "./other.js";
export type Label = string;
export interface Keys { readonly [text]: string }
const lengths = { get current() { return text.length; } };
export const size = lengths.current;
export function later() { return { text }; }

//// [other.ts]
import { type Label } from "./main.js";
export const text = "ok" satisfies Label;


//// [other.js]
import {} from "./main.js";
export const text = "ok";
//// [main.js]
import { text } from "./other.js";
const lengths = { get current() { return text.length; } };
export const size = lengths.current;
export function later() { return { text }; }
