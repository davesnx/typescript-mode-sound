//// [tests/cases/compiler/soundArrayDeepNesting.ts] ////

//// [soundArrayDeepNesting.ts]
// A type nested far past the element-identity fast path's nesting bound must still produce an
// answer rather than a stack overflow. The identity question runs in a fresh relater, which
// starts with every recursion guard empty, so a nested question declines instead of recursing;
// a declined question is not a verdict and falls through to the comparison the asking relater
// makes with its cycle guard, depth backstop and work budget intact.

interface Tree {
    children: Tree[];
    label: string;
}
interface Tree2 {
    children: Tree2[];
    label: string;
}
declare const forest: Tree[];
const forest2: Tree2[] = forest;

declare const deep: string[][][][][][][][][][];
const deepSame: string[][][][][][][][][][] = deep;
const deepWide: (string | number)[][][][][][][][][][] = deep;


//// [soundArrayDeepNesting.js]
"use strict";
// A type nested far past the element-identity fast path's nesting bound must still produce an
// answer rather than a stack overflow. The identity question runs in a fresh relater, which
// starts with every recursion guard empty, so a nested question declines instead of recursing;
// a declined question is not a verdict and falls through to the comparison the asking relater
// makes with its cycle guard, depth backstop and work budget intact.
const forest2 = forest;
const deepSame = deep;
const deepWide = deep;
