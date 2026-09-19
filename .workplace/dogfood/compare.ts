// Compare two measurement labels.
//
//   node --experimental-strip-types compare.ts <labelA> <labelB> [--no-increase]
//
// Exit 1 when B crashes, when B has a capacity diagnostic A does not have, or,
// with --no-increase, when any project in B has more diagnostics than in A.

import {
    existsSync,
    readdirSync,
    readFileSync,
} from "node:fs";
import {
    dirname,
    join,
} from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));

type ProjectResult = {
    project: string;
    diagCount: number;
    capacityCount: number;
    capacity: string[];
    crash: boolean;
    timeout?: boolean;
    wall: number;
    rssMb: number;
    diagnostics: string[];
};

function load(label: string): Map<string, ProjectResult> {
    const dir = join(HERE, "results", label);
    if (!existsSync(dir)) {
        console.error(`compare: no results for label ${label} at ${dir}`);
        process.exit(2);
    }
    const m = new Map<string, ProjectResult>();
    for (const f of readdirSync(dir)) {
        if (!f.endsWith(".json") || f === "summary.json") continue;
        const r = JSON.parse(readFileSync(join(dir, f), "utf8")) as ProjectResult;
        m.set(r.project, r);
    }
    return m;
}

const argv = process.argv.slice(2);
const [a, b] = argv;
const noIncrease = argv.includes("--no-increase");
if (!a || !b) {
    console.error("usage: compare.ts <labelA> <labelB> [--no-increase]");
    process.exit(2);
}

const A = load(a);
const B = load(b);
let fail = false;

const w = (s: string, n: number): string => s.padEnd(n);
const col = Math.max(a.length, b.length) + 8;
console.log(`${w("project", 24)}${w(`${a} diags`, col)}${w(`${b} diags`, col)}${w("onlyA", 8)}${w("onlyB", 8)}flags`);

for (const id of [...new Set([...A.keys(), ...B.keys()])].sort()) {
    const ra = A.get(id);
    const rb = B.get(id);
    if (!ra || !rb) {
        console.log(`${w(id, 24)}${ra ? String(ra.diagCount) : "MISSING"}  ${rb ? String(rb.diagCount) : "MISSING"}`);
        continue;
    }
    const sa = new Set(ra.diagnostics);
    const sb = new Set(rb.diagnostics);
    const onlyA = ra.diagnostics.filter(d => !sb.has(d));
    const onlyB = rb.diagnostics.filter(d => !sa.has(d));
    const newCapacity = rb.capacity.filter(d => !new Set(ra.capacity).has(d));

    const flags: string[] = [];
    if (rb.crash) {
        flags.push("CRASH in B");
        fail = true;
    }
    if (newCapacity.length > 0) {
        flags.push(`+${newCapacity.length} capacity`);
        fail = true;
    }
    if (rb.timeout && !ra.timeout) {
        flags.push("TIMEOUT in B");
        fail = true;
    }
    // A timed-out run reports whatever it printed before the kill, so its set is
    // not a result and the diff below means nothing.
    if (ra.timeout || rb.timeout) flags.push("counts not comparable");
    else if (noIncrease && rb.diagCount > ra.diagCount) {
        flags.push("INCREASE");
        fail = true;
    }

    console.log(
        w(id, 24) + w(String(ra.diagCount), col) + w(String(rb.diagCount), col)
            + w(String(onlyA.length), 8) + w(String(onlyB.length), 8) + flags.join(" "),
    );
    for (const d of onlyA.slice(0, 10)) console.log(`    only in ${a}: ${d}`);
    for (const d of onlyB.slice(0, 10)) console.log(`    only in ${b}: ${d}`);
    for (const d of newCapacity.slice(0, 10)) console.log(`    new capacity: ${d}`);
}

console.log(fail ? "\nFAIL" : "\nOK");
process.exit(fail ? 1 : 0);
