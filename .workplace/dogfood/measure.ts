// Dogfood acceptance harness: run the corpus under one compiler binary and
// record a diagnostic set per project.
//
//   node --experimental-strip-types measure.ts <binary> --label <name> [--sound]
//        [--projects a,b,c] [--runs N] [--parallel N]
//
// SOUND_EXP / SOUND_OFF / SOUND_ARRID_DEPTH / SOUND_VARCAP / SOUND_INSTCAP in
// the environment are passed to the compiler and recorded in the summary.

import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import {
    existsSync,
    mkdirSync,
    readdirSync,
    readFileSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import {
    dirname,
    join,
    relative,
    resolve,
} from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const TMP = process.env.DOGFOOD_TMP
    ?? "/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/harness";
const TIMEOUT_S = Number(process.env.DOGFOOD_TIMEOUT ?? 600);
const CRASH = /fatal error|panic:|^runtime:/m;
const DIAG = /^(.*?)\((\d+),(\d+)\): error (TS\d+)/;
const CAPACITY = new Set(["TS2589", "TS2859"]);
const SOUND_ENV = ["SOUND_EXP", "SOUND_OFF", "SOUND_ARRID_DEPTH", "SOUND_VARCAP", "SOUND_INSTCAP"];
// Unique per invocation, so no run can ever find a buildinfo left by an earlier
// one. A composite project replays cached diagnostics and timings otherwise.
const RUN_ID = `${Date.now().toString(36)}-${process.pid}`;

type Project = {
    id: string;
    cwd: string;
    config?: string;
    packages?: { dir: string; config: string; };
    git: { dir: string; remote: string; commit: string; };
    localConfigs?: string[];
    optIn?: boolean;
    note?: string;
};

type Run = {
    wall: number;
    rssMb: number;
    exitCode: number;
    crash: boolean;
    timeout: boolean;
    diags: string[];
    grepCount: number;
    stderrHead: string;
};

type ProjectResult = {
    project: string;
    config: string;
    binary: string;
    binarySha256: string;
    sound: boolean;
    soundEnv: Record<string, string>;
    measuredAt: string;
    runs: number;
    diagCount: number;
    grepCount: number;
    capacityCount: number;
    capacity: string[];
    crash: boolean;
    timeout: boolean;
    wall: number;
    rssMb: number;
    exitCode: number;
    stderrHead: string;
    unstable: boolean;
    incomplete: boolean;
    diagnostics: string[];
};

function die(msg: string): never {
    console.error(`measure: ${msg}`);
    process.exit(2);
}

function median(xs: number[]): number {
    const s = [...xs].sort((a, b) => a - b);
    return s[Math.floor((s.length - 1) / 2)] ?? 0;
}

function exec(
    cmd: string,
    args: string[],
    cwd: string,
    env: NodeJS.ProcessEnv,
): Promise<{ code: number; stdout: string; stderr: string; }> {
    return new Promise(ok => {
        const p = spawn(cmd, args, { cwd, env });
        const out: Buffer[] = [];
        const err: Buffer[] = [];
        p.stdout.on("data", (c: Buffer) => out.push(c));
        p.stderr.on("data", (c: Buffer) => err.push(c));
        p.on("close", code =>
            ok({
                code: code ?? -1,
                stdout: Buffer.concat(out).toString("utf8"),
                stderr: Buffer.concat(err).toString("utf8"),
            }));
    });
}

// /usr/bin/time -v gives wall and peak RSS; timeout -s KILL bounds the run;
// the buildinfo path is unique per run so a composite project cannot replay.
async function runOnce(
    bin: string,
    cwd: string,
    config: string,
    sound: boolean,
    keyPrefix: string,
    tag: string,
): Promise<Run> {
    const timeFile = join(TMP, "bi", `${RUN_ID}-${tag}.time`);
    const bi = join(TMP, "bi", `${RUN_ID}-${tag}.tsbuildinfo`);
    rmSync(bi, { force: true });
    const args = [
        "-v",
        "-o",
        timeFile,
        "timeout",
        "-s",
        "KILL",
        String(TIMEOUT_S),
        bin,
        "-p",
        config,
        "--noEmit",
        ...(sound ? ["--sound"] : []),
        "--tsBuildInfoFile",
        bi,
    ];
    const env: NodeJS.ProcessEnv = { ...process.env, GOMEMLIMIT: "16GiB" };
    delete env.TMPDIR;
    const r = await exec("/usr/bin/time", args, cwd, env);

    let wall = 0;
    let rssMb = 0;
    if (existsSync(timeFile)) {
        const t = readFileSync(timeFile, "utf8");
        const w = /Elapsed \(wall clock\) time[^\n]*?:\s*(?:(\d+):)?(\d+):([\d.]+)/.exec(t);
        if (w) wall = (Number(w[1] ?? 0) * 3600) + (Number(w[2]) * 60) + Number(w[3]);
        const m = /Maximum resident set size \(kbytes\): (\d+)/.exec(t);
        if (m) rssMb = Math.round(Number(m[1]) / 1024);
    }
    rmSync(bi, { force: true });
    rmSync(timeFile, { force: true });

    const diags: string[] = [];
    for (const line of r.stdout.split("\n")) {
        const m = DIAG.exec(line);
        if (!m) continue;
        const file = m[1]!.startsWith("/") ? relative(cwd, m[1]!) : m[1]!;
        diags.push(`${keyPrefix}${file}(${m[2]},${m[3]}): ${m[4]}`);
    }
    const grepCount = [r.stdout, r.stderr].reduce((n, text) => n + text.split("\n").filter(l => l.includes("error TS")).length, 0);

    return {
        wall,
        rssMb,
        exitCode: r.code,
        // Exit code is 2 for diagnostics and for a crash alike, so only the text decides.
        crash: CRASH.test(r.stdout) || CRASH.test(r.stderr),
        // timeout(1) exits 124, or 128+9 when the kill signal ends the child.
        timeout: r.code === 124 || r.code === 137,
        diags,
        grepCount,
        stderrHead: r.stderr.split("\n").slice(0, 5).join("\n"),
    };
}

async function measureProject(
    p: Project,
    bin: string,
    binSha: string,
    label: string,
    sound: boolean,
    soundEnv: Record<string, string>,
    runs: number,
): Promise<ProjectResult> {
    const units: Array<{ cwd: string; config: string; keyPrefix: string; tag: string; }> = [];
    if (p.packages) {
        const root = join(p.cwd, p.packages.dir);
        for (const pkg of readdirSync(root).sort()) {
            if (!existsSync(join(root, pkg, p.packages.config))) continue;
            units.push({
                cwd: join(root, pkg),
                config: p.packages.config,
                keyPrefix: `${p.packages.dir}/${pkg}/`,
                tag: `${label}-${p.id}-${pkg}`,
            });
        }
        if (units.length === 0) die(`${p.id}: no package has ${p.packages.config}`);
    }
    else {
        if (!p.config) die(`${p.id}: neither config nor packages`);
        units.push({ cwd: p.cwd, config: p.config, keyPrefix: "", tag: `${label}-${p.id}` });
    }

    const walls: number[] = [];
    const rsss: number[] = [];
    let first: string[] = [];
    let unstable = false;
    let incomplete = false;
    let crash = false;
    let timedOut = false;
    let exitCode = 0;
    let grepCount = 0;
    let stderrHead = "";

    for (let i = 1; i <= runs; i++) {
        let wall = 0;
        let rss = 0;
        const diags: string[] = [];
        let grep = 0;
        for (const u of units) {
            const r = await runOnce(bin, u.cwd, u.config, sound, u.keyPrefix, `${u.tag}-r${i}`);
            if (
                r.grepCount !== r.diags.length || ![0, 1, 2].includes(r.exitCode)
                || (r.exitCode === 0) !== (r.diags.length === 0) || !(r.wall > 0 && r.rssMb > 0)
            ) {
                incomplete = true;
            }
            wall += r.wall;
            rss = Math.max(rss, r.rssMb);
            diags.push(...r.diags);
            grep += r.grepCount;
            if (r.crash) crash = true;
            if (r.timeout) timedOut = true;
            if (r.exitCode !== 0) exitCode = r.exitCode;
            if (r.stderrHead.trim() !== "" && stderrHead === "") stderrHead = r.stderrHead;
        }
        walls.push(wall);
        rsss.push(rss);
        diags.sort();
        if (i === 1) {
            first = diags;
            grepCount = grep;
        }
        else if (diags.join("\n") !== first.join("\n")) {
            unstable = true;
        }
    }

    const capacity = first.filter(d => CAPACITY.has(d.slice(d.lastIndexOf(" ") + 1)));
    return {
        project: p.id,
        config: p.packages ? `${p.packages.dir}/*/${p.packages.config} (${units.length} packages)` : p.config!,
        binary: bin,
        binarySha256: binSha,
        sound,
        soundEnv,
        measuredAt: new Date().toISOString(),
        runs,
        diagCount: first.length,
        grepCount,
        capacityCount: capacity.length,
        capacity,
        crash,
        timeout: timedOut,
        wall: Number(median(walls).toFixed(2)),
        rssMb: median(rsss),
        exitCode,
        stderrHead,
        unstable,
        incomplete,
        diagnostics: first,
    };
}

async function main(): Promise<void> {
    const argv = process.argv.slice(2);
    const bin = argv[0];
    if (!bin || bin.startsWith("--")) die("usage: measure.ts <binary> --label <name> [--sound] [--projects a,b] [--runs N] [--parallel N]");
    const binPath = resolve(bin);
    if (!existsSync(binPath)) die(`no such binary: ${binPath}`);

    let label = "";
    let sound = false;
    let only: string[] | null = null;
    let runs = 1;
    let parallel = 1;
    for (let i = 1; i < argv.length; i++) {
        const a = argv[i];
        if (a === "--label") label = argv[++i] ?? die("--label needs a value");
        else if (a === "--sound") sound = true;
        else if (a === "--projects") only = (argv[++i] ?? die("--projects needs a value")).split(",");
        else if (a === "--runs") runs = Number(argv[++i]);
        else if (a === "--parallel") parallel = Number(argv[++i]);
        else die(`unknown argument: ${a}`);
    }
    if (label === "") die("--label is required");
    if (!Number.isSafeInteger(runs) || runs < 1) die("--runs must be a positive integer");
    if (!Number.isSafeInteger(parallel) || parallel < 1) die("--parallel must be a positive integer");

    const corpus = JSON.parse(readFileSync(join(HERE, "corpus.json"), "utf8")) as { projects: Project[]; };
    // optIn projects are slow or known to blow up; they run only when named.
    const chosen = corpus.projects.filter(p => (only === null ? p.optIn !== true : only.includes(p.id)));
    if (only) {
        for (const id of only) if (!chosen.some(p => p.id === id)) die(`unknown project: ${id}`);
    }
    for (const p of chosen) {
        if (!existsSync(p.cwd)) die(`${p.id}: checkout missing at ${p.cwd}; run restore.ts`);
    }

    const outDir = join(HERE, "results", label);
    mkdirSync(outDir, { recursive: true });
    mkdirSync(join(TMP, "bi"), { recursive: true });

    const env: Record<string, string> = {};
    for (const k of SOUND_ENV) if (process.env[k]) env[k] = process.env[k]!;
    const binSha = createHash("sha256").update(readFileSync(binPath)).digest("hex");

    const queue = [...chosen];
    const worker = async (): Promise<void> => {
        for (;;) {
            const p = queue.shift();
            if (!p) return;
            const r = await measureProject(p, binPath, binSha, label, sound, env, runs);
            writeFileSync(join(outDir, `${p.id}.json`), `${JSON.stringify(r, null, 2)}\n`);
            if (parallel > 1) console.log(`done ${r.project}`);
        }
    };
    // ponytail: a fixed pool, no scheduler. Parallel timings are not comparable anyway.
    await Promise.all(Array.from({ length: Math.min(parallel, chosen.length) }, worker));

    // Read every project file back, so re-running one project keeps the rest of
    // the label's summary intact.
    const order = corpus.projects.map(p => p.id);
    const results: ProjectResult[] = readdirSync(outDir)
        .filter(f => f.endsWith(".json") && f !== "summary.json")
        .map(f => JSON.parse(readFileSync(join(outDir, f), "utf8")) as ProjectResult)
        .sort((x, y) => order.indexOf(x.project) - order.indexOf(y.project));

    const summary = {
        label,
        updated: new Date().toISOString(),
        gomemlimit: "16GiB",
        timeoutSeconds: TIMEOUT_S,
        totals: {
            diagnostics: results.reduce((a, r) => a + r.diagCount, 0),
            capacity: results.reduce((a, r) => a + r.capacityCount, 0),
            crashes: results.filter(r => r.crash).length,
            timeouts: results.filter(r => r.timeout).length,
            wall: Number(results.reduce((a, r) => a + r.wall, 0).toFixed(2)),
        },
        projects: results.map(({ diagnostics: _d, capacity: _c, ...rest }) => rest),
    };
    writeFileSync(join(outDir, "summary.json"), `${JSON.stringify(summary, null, 2)}\n`);

    const w = (s: string, n: number): string => s.padEnd(n);
    console.log(`\nlabel=${label} binary=${binPath} sound=${sound} runs=${runs}`);
    console.log(`sha256=${binSha}`);
    if (Object.keys(env).length > 0) console.log(Object.entries(env).map(([k, v]) => `${k}=${v}`).join(" "));
    console.log(`${w("project", 24)}${w("diags", 8)}${w("capacity", 10)}${w("crash", 7)}${w("wall", 9)}rss`);
    for (const r of results) {
        const notes: string[] = [];
        if (r.timeout) notes.push(`TIMEOUT at ${TIMEOUT_S}s, count is not a result`);
        if (r.unstable) notes.push("UNSTABLE ACROSS RUNS");
        if (r.incomplete) notes.push("INCOMPLETE");
        console.log(
            w(r.project, 24) + w(String(r.diagCount), 8) + w(String(r.capacityCount), 10)
                + w(r.crash ? "CRASH" : "no", 7) + w(`${r.wall.toFixed(2)}s`, 9) + `${r.rssMb} MB`
                + (notes.length > 0 ? `   ${notes.join("; ")}` : ""),
        );
    }
    console.log(
        `${w("TOTAL", 24)}${w(String(summary.totals.diagnostics), 8)}${w(String(summary.totals.capacity), 10)}`
            + `${w(String(summary.totals.crashes), 7)}${summary.totals.wall.toFixed(2)}s`,
    );
    if (summary.totals.timeouts > 0) console.log(`${summary.totals.timeouts} project(s) hit the ${TIMEOUT_S}s limit`);
    console.log(`results: ${outDir}`);
}

await main();
