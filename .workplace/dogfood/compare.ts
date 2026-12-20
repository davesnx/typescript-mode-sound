// Compare two measurement labels.
//
//   node --experimental-strip-types compare.ts <labelA> <labelB> [--no-increase]
//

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
    config: string;
    binarySha256: string;
    sound: boolean;
    soundEnv: Record<string, string>;
    runs: number;
    incomplete?: boolean;
    exitCode: number;
    unstable: boolean;
    diagCount: number;
    grepCount: number;
    capacityCount: number;
    capacity: string[];
    crash: boolean;
    timeout: boolean;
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
    let binary: string | undefined;
    let mode: boolean | undefined;
    for (const f of readdirSync(dir)) {
        if (!f.endsWith(".json") || f === "summary.json") continue;
        const r = JSON.parse(readFileSync(join(dir, f), "utf8")) as ProjectResult;
        if (
            f !== `${r.project}.json` || !/^[a-f0-9]{64}$/.test(r.binarySha256) || typeof r.sound !== "boolean"
            || (binary !== undefined && binary !== r.binarySha256) || (mode !== undefined && mode !== r.sound)
        ) {
            console.error(`compare: mixed or invalid measurement in ${label}/${f}`);
            process.exit(2);
        }
        binary = r.binarySha256;
        mode = r.sound;
        m.set(r.project, r);
    }
    return m;
}

function excess(entries: string[], baseline: string[]): string[] {
    const remaining = new Map<string, number>();
    for (const d of baseline) remaining.set(d, (remaining.get(d) ?? 0) + 1);
    return entries.filter(d => {
        const count = remaining.get(d) ?? 0;
        if (count === 0) return true;
        remaining.set(d, count - 1);
        return false;
    });
}

const argv = process.argv.slice(2);
const [a, b] = argv;
const noIncrease = argv.includes("--no-increase");
if (!a || !b || argv.slice(2).some(arg => arg !== "--no-increase")) {
    console.error("usage: compare.ts <labelA> <labelB> [--no-increase]");
    process.exit(2);
}

const corpus = JSON.parse(readFileSync(join(HERE, "corpus.json"), "utf8")) as { projects: { id: string; releaseExcluded?: string; }[]; };
const excluded = new Map(corpus.projects.flatMap(p => noIncrease && p.releaseExcluded ? [[p.id, p.releaseExcluded] as const] : []));
const required = new Set(corpus.projects.filter(p => !excluded.has(p.id)).map(p => p.id));
const A = load(a);
const B = load(b);
let fail = A.size === 0 || B.size === 0 || required.size === 0;

const w = (s: string, n: number): string => s.padEnd(n);
const col = Math.max(a.length, b.length) + 8;
console.log(`${w("project", 24)}${w(`${a} diags`, col)}${w(`${b} diags`, col)}${w("onlyA", 8)}${w("onlyB", 8)}flags`);

for (const id of [...new Set([...A.keys(), ...B.keys(), ...(noIncrease ? required : [])])].sort()) {
    if (excluded.has(id)) {
        console.log(`${w(id, 24)}EXCLUDED: ${excluded.get(id)}`);
        continue;
    }
    const ra = A.get(id);
    const rb = B.get(id);
    if (!ra || !rb) {
        console.log(`${w(id, 24)}${ra ? String(ra.diagCount) : "MISSING"}  ${rb ? String(rb.diagCount) : "MISSING"}`);
        fail = true;
        continue;
    }
    const onlyA = excess(ra.diagnostics, rb.diagnostics);
    const onlyB = excess(rb.diagnostics, ra.diagnostics);
    const newCapacity = excess(rb.capacity, ra.capacity);

    const flags: string[] = [];
    for (const r of [ra, rb]) {
        if (
            r.crash !== false || r.timeout !== false || r.unstable !== false || r.incomplete
            || !Number.isSafeInteger(r.runs) || r.runs < 1 || ![0, 1, 2].includes(r.exitCode)
            || (r.exitCode === 0) !== (r.diagCount === 0) || r.diagCount !== r.diagnostics.length
            || r.diagCount !== r.grepCount || r.capacityCount !== r.capacity.length
            || !(r.wall > 0 && r.rssMb > 0)
        ) {
            flags.push(`INCOMPLETE ${r === ra ? a : b}`);
        }
    }
    if (newCapacity.length > 0) flags.push(`+${newCapacity.length} capacity`);
    if (noIncrease) {
        if (
            !required.has(id) || ra.config !== rb.config || ra.sound !== rb.sound
            || JSON.stringify(ra.soundEnv) !== JSON.stringify(rb.soundEnv)
        ) flags.push("MISMATCH");
        if (rb.wall > 2 * ra.wall && rb.wall > 1) flags.push("TIME >2x");
        if (rb.rssMb > 2 * ra.rssMb && rb.rssMb > 256) flags.push("RSS >2x");
        if (!rb.sound && JSON.stringify(ra.diagnostics) !== JSON.stringify(rb.diagnostics)) flags.push("ORDINARY CHANGED");
        if (rb.sound && (onlyB.length > 0 || rb.diagCount > ra.diagCount)) flags.push("REVIEW");
    }
    if (flags.length) fail = true;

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
