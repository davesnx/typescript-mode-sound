// Re-create a corpus checkout at its pinned commit.
//
//   node --experimental-strip-types restore.ts <target-dir> [--projects a,b,c] [--force]
//
// Clones each project whose cwd is missing into <target-dir>/<repo>, checks out
// the pinned commit, and copies back the configs under configs/<id>/, which the
// upstream repository does not carry. It never touches an existing checkout
// unless --force is given, and never installs node_modules: each project still
// needs its own install before it can be checked.

import { spawnSync } from "node:child_process";
import {
    copyFileSync,
    existsSync,
    mkdirSync,
    readFileSync,
} from "node:fs";
import {
    dirname,
    join,
    resolve,
} from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));

type Project = {
    id: string;
    cwd: string;
    config?: string;
    git: { dir: string; remote: string; commit: string; };
    localConfigs?: string[];
    note?: string;
};

const argv = process.argv.slice(2);
const target = argv[0];
if (!target || target.startsWith("--")) {
    console.error("usage: restore.ts <target-dir> [--projects a,b,c] [--force]");
    process.exit(2);
}
const force = argv.includes("--force");
const pi = argv.indexOf("--projects");
const only = pi >= 0 ? (argv[pi + 1] ?? "").split(",") : null;

const corpus = JSON.parse(readFileSync(join(HERE, "corpus.json"), "utf8")) as { projects: Project[]; };
const seen = new Set<string>();

function run(cmd: string, args: string[], cwd: string): void {
    const r = spawnSync(cmd, args, { cwd, stdio: "inherit" });
    if (r.status !== 0) {
        console.error(`restore: ${cmd} ${args.join(" ")} failed with ${r.status}`);
        process.exit(1);
    }
}

for (const p of corpus.projects) {
    if (only && !only.includes(p.id)) continue;
    const repoDir = resolve(p.cwd, p.git.dir);
    if (seen.has(repoDir)) continue;
    seen.add(repoDir);

    const name = (p.git.remote.split("/").pop() ?? p.id).replace(/\.git$/, "");
    const dest = join(resolve(target), name);

    if (existsSync(join(dest, ".git")) && !force) {
        console.log(`${p.id}: ${dest} already exists, left alone`);
    }
    else if (!existsSync(join(dest, ".git"))) {
        mkdirSync(dest, { recursive: true });
        console.log(`${p.id}: cloning ${p.git.remote} at ${p.git.commit}`);
        run("git", ["init", "-q"], dest);
        run("git", ["remote", "add", "origin", p.git.remote], dest);
        run("git", ["fetch", "--filter=blob:none", "--depth", "1", "origin", p.git.commit], dest);
        run("git", ["checkout", "-q", "FETCH_HEAD"], dest);
    }

    for (const rel of p.localConfigs ?? []) {
        const src = join(HERE, "configs", p.id, rel.split("/").pop()!);
        if (!existsSync(src)) {
            console.error(`restore: ${p.id}: missing saved config ${src}`);
            continue;
        }
        const dst = join(dest, rel);
        mkdirSync(dirname(dst), { recursive: true });
        copyFileSync(src, dst);
        console.log(`${p.id}: wrote ${rel}`);
    }
    console.log(`${p.id}: install dependencies in ${dest}, then point corpus.json cwd at it`);
}
