//// [tests/cases/compiler/soundValueFlowSites.ts] ////

//// [soundValueFlowSites.ts]
// Every kind of value-flow site asks the sound relation, because each one writes a value
// somewhere the program declared. The element types are declared here, in sound-compiled
// source, so the array is a value this program can write through.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

declare const dogs: Dog[];

// assignment through a variable declaration
const viaDeclaration: Animal[] = dogs;

// assignment through an expression
declare let viaAssignment: Animal[];
viaAssignment = dogs;

// argument
declare function take(animals: Animal[]): void;
take(dogs);

// return
function viaReturn(): Animal[] {
    return dogs;
}

// property initializer
class Holder {
    pets: Animal[] = dogs;
}

// element of an array literal being widened
const viaElement: Animal[][] = [dogs];

// default parameter
function viaDefault(animals: Animal[] = dogs): void {}
const listen = (done: (value: number) => void) => { done(42); return () => {}; };
function viaExecutor() {
    return new Promise<number>(resolve => listen(resolve));
}
function viaUnknownObserver(subscribe: typeof listen) {
    return new Promise<number>(resolve => subscribe(resolve));
}
function viaComma() {
    return new Promise<number>(resolve => { (Promise.reject("lost"), resolve(42)); });
}
interface Job { (): void }
class Job extends Promise<number> {}
const pair = (s: number, x: number) => "ok";
const step = (f: (s: number, x: number, i: number) => string) => f(1, 2, 3);
function viaForward(f: typeof pair) {
    step((s, x) => f(s, x));
    step(f);
}
viaForward((s, x, tail = "ok") => tail.toUpperCase());
function viaIterator(xs: Iterable<string>, other: Iterable<string>) {
    const apply = Reflect.apply;
    apply(xs[Symbol.iterator], xs, []);
    apply(xs[Symbol.iterator], other, []);
    return { read: xs[Symbol.iterator] };
}
const read = () => "ok";
const serve = (o: { readonly read: (n: number) => string }) => o.read(42);
function viaSpread(key: string, options?: { readonly read?: typeof read }) {
    serve({ ...options, read });
    serve({ read, ...options });
    serve({ read: (n: number) => "ok", ...options });
    ({ read: (n: number) => "ok", ...options }).read(42);
    serve({ read: () => "ok", [key]: options?.read ?? read });
}
viaSpread("read", { read: (tail = "ok") => tail.toUpperCase() });
interface Dict { [name: string]: unknown }
const held = { pattern: "ok" };
const exportSchema = (make: (n: number) => Dict) => make(1);
exportSchema(() => ({ pattern: held.pattern }));
exportSchema(() => ({ ...held }));
exportSchema(() => held).pattern = 42;
held.pattern.toUpperCase();
function viaDictionary(d: Dict, k: string) {
    d[k] = 42;
    d.toString();
}
viaDictionary({}, "toString");
function viaOwn(key: string) {
    const values: Record<string, string> = { x: "ok" };
    const alias = values;
    if (Object.hasOwn(values, key)) {
        const saved = values[key];
        delete alias[key];
        saved.toUpperCase();
        values[key].toUpperCase();
    }
}
viaOwn("x");
interface Checks<T> { readonly values: readonly [T, ...Array<T>] }
interface Batch<T> { readonly values: Array<T> }
function viaBatch(checks: Checks<string>, batch: Batch<string>) {
    const readable: Checks<unknown> = checks;
    const writable: Batch<unknown> = batch;
    writable.values[0] = 42;
    batch.values[0]?.toUpperCase();
    return readable.values[0];
}
viaBatch({ values: ["ok"] }, { values: ["ok"] });
function viaChoice(flag: boolean) {
    const short = () => "ok";
    const hidden: typeof short = (s = "ok") => s.toUpperCase();
    const long = (n: number) => String(n);
    const safe = flag ? short : long;
    const unsafe = flag ? hidden : long;
    return [safe(42), unsafe(42)];
}
viaChoice(true);
function viaFallback(options?: { readonly f?: (n: number) => string }) {
    const hidden: () => string = (s = "ok") => s.toUpperCase();
    const { f = () => "ok" } = options ?? {};
    const unsafe = options?.f ?? hidden;
    return [f(42), unsafe(42)];
}
viaFallback();
function viaIndirect() {
    function read(): string { return text; }
    function run(f: () => string = read) { return f(); }
    const bound = run.bind(undefined);
    const early = bound();
    const text = "ready";
    return [early, bound()];
}
viaIndirect();
function viaProperty() {
    function run({ x = text }: { x?: string }) { return x; }
    const supplied = run({ x: "ok" });
    const early = run({});
    const text = "ready";
    return [supplied, early, run({})];
}
viaProperty();


//// [soundValueFlowSites.js]
"use strict";
// Every kind of value-flow site asks the sound relation, because each one writes a value
// somewhere the program declared. The element types are declared here, in sound-compiled
// source, so the array is a value this program can write through.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// assignment through a variable declaration
const viaDeclaration = dogs;
viaAssignment = dogs;
take(dogs);
// return
function viaReturn() {
    return dogs;
}
// property initializer
class Holder {
    pets = dogs;
}
// element of an array literal being widened
const viaElement = [dogs];
// default parameter
function viaDefault(animals = dogs) { }
const listen = (done) => { done(42); return () => { }; };
function viaExecutor() {
    return new Promise(resolve => listen(resolve));
}
function viaUnknownObserver(subscribe) {
    return new Promise(resolve => subscribe(resolve));
}
function viaComma() {
    return new Promise(resolve => { (Promise.reject("lost"), resolve(42)); });
}
class Job extends Promise {
}
const pair = (s, x) => "ok";
const step = (f) => f(1, 2, 3);
function viaForward(f) {
    step((s, x) => f(s, x));
    step(f);
}
viaForward((s, x, tail = "ok") => tail.toUpperCase());
function viaIterator(xs, other) {
    const apply = Reflect.apply;
    apply(xs[Symbol.iterator], xs, []);
    apply(xs[Symbol.iterator], other, []);
    return { read: xs[Symbol.iterator] };
}
const read = () => "ok";
const serve = (o) => o.read(42);
function viaSpread(key, options) {
    serve({ ...options, read });
    serve({ read, ...options });
    serve({ read: (n) => "ok", ...options });
    ({ read: (n) => "ok", ...options }).read(42);
    serve({ read: () => "ok", [key]: options?.read ?? read });
}
viaSpread("read", { read: (tail = "ok") => tail.toUpperCase() });
const held = { pattern: "ok" };
const exportSchema = (make) => make(1);
exportSchema(() => ({ pattern: held.pattern }));
exportSchema(() => ({ ...held }));
exportSchema(() => held).pattern = 42;
held.pattern.toUpperCase();
function viaDictionary(d, k) {
    d[k] = 42;
    d.toString();
}
viaDictionary({}, "toString");
function viaOwn(key) {
    const values = { x: "ok" };
    const alias = values;
    if (Object.hasOwn(values, key)) {
        const saved = values[key];
        delete alias[key];
        saved.toUpperCase();
        values[key].toUpperCase();
    }
}
viaOwn("x");
function viaBatch(checks, batch) {
    const readable = checks;
    const writable = batch;
    writable.values[0] = 42;
    batch.values[0]?.toUpperCase();
    return readable.values[0];
}
viaBatch({ values: ["ok"] }, { values: ["ok"] });
function viaChoice(flag) {
    const short = () => "ok";
    const hidden = (s = "ok") => s.toUpperCase();
    const long = (n) => String(n);
    const safe = flag ? short : long;
    const unsafe = flag ? hidden : long;
    return [safe(42), unsafe(42)];
}
viaChoice(true);
function viaFallback(options) {
    const hidden = (s = "ok") => s.toUpperCase();
    const { f = () => "ok" } = options ?? {};
    const unsafe = options?.f ?? hidden;
    return [f(42), unsafe(42)];
}
viaFallback();
function viaIndirect() {
    function read() { return text; }
    function run(f = read) { return f(); }
    const bound = run.bind(undefined);
    const early = bound();
    const text = "ready";
    return [early, bound()];
}
viaIndirect();
function viaProperty() {
    function run({ x = text }) { return x; }
    const supplied = run({ x: "ok" });
    const early = run({});
    const text = "ready";
    return [supplied, early, run({})];
}
viaProperty();
