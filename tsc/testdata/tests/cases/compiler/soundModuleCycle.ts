// @target: es2022
// @module: esnext
// @verbatimModuleSyntax: true
// @sound: true,false

// @filename: main.ts
import { text } from "./other.js";
export type Label = string;
export interface Keys { readonly [text]: string }
const lengths = { get current() { return text.length; } };
export const size = lengths.current;
export function later() { return { text }; }

// @filename: other.ts
import { type Label } from "./main.js";
export const text = "ok" satisfies Label;
