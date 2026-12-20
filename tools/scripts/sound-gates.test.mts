import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
    copyFileSync,
    mkdirSync,
    mkdtempSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

test("sound comparison counts every occurrence and requires complete runs", t => {
    const cwd = mkdtempSync(join(tmpdir(), "sound-gate-"));
    t.after(() => rmSync(cwd, { recursive: true, force: true }));
    copyFileSync(new URL("../../.workplace/dogfood/compare.ts", import.meta.url), join(cwd, "compare.ts"));
    writeFileSync(join(cwd, "corpus.json"), JSON.stringify({ projects: [{ id: "sample" }] }));
    const capacity = "a.ts(1,1): TS2589";
    const error = "b.ts(2,1): TS2322";
    const other = "c.ts(3,1): TS2345";
    function write(label: string, diagnostics: string[], overrides = {}) {
        const dir = join(cwd, "results", label);
        mkdirSync(dir, { recursive: true });
        const limits = diagnostics.filter(d => d === capacity);
        writeFileSync(
            join(dir, "sample.json"),
            JSON.stringify({
                project: "sample",
                config: "tsconfig.json",
                binarySha256: "a".repeat(64),
                sound: true,
                soundEnv: {},
                runs: 3,
                crash: false,
                timeout: false,
                unstable: false,
                wall: 1,
                rssMb: 10,
                exitCode: 2,
                diagnostics,
                diagCount: diagnostics.length,
                grepCount: diagnostics.length,
                capacity: limits,
                capacityCount: limits.length,
                ...overrides,
            }),
        );
    }
    write("base", [capacity, error, other]);
    function compare(code: number, expected: RegExp, flags = ["--no-increase"]) {
        const result = spawnSync(process.execPath, ["--experimental-strip-types", "compare.ts", "base", "current", ...flags], { cwd, encoding: "utf8" });
        assert.match(result.stdout, expected, result.stderr || result.stdout);
        assert.equal(result.status, code);
    }
    write("current", [capacity, error]);
    compare(0, /OK/);
    write("current", [capacity, error, error]);
    compare(1, /1\s+1\s+REVIEW/);
    write("current", [capacity, capacity, error]);
    compare(1, /\+1 capacity/);
    write("current", [capacity, error], { runs: 0 });
    compare(1, /INCOMPLETE current/);
    write("current", [capacity, error], { incomplete: true });
    compare(1, /INCOMPLETE current/);
    write("current", [capacity, error], { exitCode: 0 });
    compare(1, /INCOMPLETE current/);
    write("current", [capacity, error], { wall: 3, rssMb: 300 });
    compare(1, /TIME >2x RSS >2x/);
    write("base", [capacity, error, other], { wall: 0.05, rssMb: 10 });
    write("current", [capacity, error], { wall: 0.9, rssMb: 200 });
    compare(0, /OK/);
    writeFileSync(join(cwd, "corpus.json"), JSON.stringify({ projects: [{ id: "sample", releaseExcluded: "base times out" }] }));
    compare(0, /sample\s+3\s+2\s+1\s+0/, []);
    write("base", [capacity, error, other], { timeout: true });
    write("current", [capacity, error, error]);
    compare(1, /FAIL/);
    writeFileSync(join(cwd, "corpus.json"), JSON.stringify({ projects: [{ id: "sample", releaseExcluded: "base times out" }, { id: "kept" }] }));
    for (const label of ["base", "current"]) {
        writeFileSync(
            join(cwd, "results", label, "kept.json"),
            JSON.stringify({
                project: "kept",
                config: "tsconfig.json",
                binarySha256: "a".repeat(64),
                sound: true,
                soundEnv: {},
                runs: 3,
                crash: false,
                timeout: false,
                unstable: false,
                wall: 1,
                rssMb: 10,
                exitCode: 0,
                diagnostics: [],
                diagCount: 0,
                grepCount: 0,
                capacity: [],
                capacityCount: 0,
            }),
        );
    }
    compare(0, /sample\s+EXCLUDED: base times out[\s\S]*OK/);
    write("base", [error]);
    write("current", [error], { crash: true });
    compare(1, /sample.*INCOMPLETE current/, []);
    compare(0, /sample\s+EXCLUDED: base times out[\s\S]*OK/);
    write("current", [error]);
    compare(0, /sample\s+1\s+1\s+0\s+0/, []);
});

test("measurement retains a missing diagnostic in a later run", t => {
    const cwd = mkdtempSync(join(tmpdir(), "sound-measure-"));
    t.after(() => rmSync(cwd, { recursive: true, force: true }));
    copyFileSync(new URL("../../.workplace/dogfood/measure.ts", import.meta.url), join(cwd, "measure.ts"));
    writeFileSync(join(cwd, "corpus.json"), JSON.stringify({ projects: [{ id: "sample", cwd, config: "tsconfig.json" }] }));
    writeFileSync(
        join(cwd, "compiler"),
        `#!${process.execPath}
console.log("a.ts(1,1): error TS2345: sample");
if (process.argv.at(-1).endsWith("-r2.tsbuildinfo")) console.log("error TS1234: no location");
process.exitCode = 2;
`,
        { mode: 0o700 },
    );
    for (const runs of ["1", "3"]) {
        const result = spawnSync(process.execPath, ["--experimental-strip-types", "measure.ts", "./compiler", "--label", "example", "--runs", runs], { cwd, env: { ...process.env, DOGFOOD_TMP: cwd }, encoding: "utf8" });
        assert.equal(result.status, 0, result.stderr);
        assert.equal(result.stdout.includes("INCOMPLETE"), runs === "3", result.stdout);
    }
});
