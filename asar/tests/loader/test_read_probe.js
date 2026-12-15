"use strict";
// Behavioral test for the read-probe measurement module: dormant
// without the sentinel file, pure pass-through counting when active.
const fs = require("fs");
const os = require("os");
const path = require("path");

const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "read-probe-test-"));
process.env.TEMP = tmp;
process.env.TMP = tmp;
// Mirror production loader semantics: api.modulesDir is the _patchmods
// ROOT; module files (and the deployed sentinel) live in its modules/
// subdir. (Regression: fixture previously set modulesDir=<root>/modules,
// which masked the sentinel-path mismatch that kept the probe dormant
// on the live install.)
const modulesDir = tmp;
fs.mkdirSync(path.join(tmp, "modules"), { recursive: true });
const dataFile = path.join(tmp, "Assets", "Scripts", "G1.fcg");
fs.mkdirSync(path.dirname(dataFile), { recursive: true });
fs.writeFileSync(dataFile, "graph G1 {}\n");

const marked = new Set();
function makeApi(ctx, dir) {
  return {
    ctx: ctx || "renderer",
    has: (id) => marked.has(id),
    mark: (id) => marked.add(id),
    log: () => {},
    fs: fs,
    path: path,
    modulesDir: dir,
  };
}
const mod = require("../../runtime/modules/read-probe.js");
const origRead = fs.readFileSync;

// P0: dormant without sentinel.
mod(makeApi("renderer", modulesDir));
check("P0 dormant without sentinel", fs.readFileSync === origRead);

// P1: active with sentinel in modules/ subdir (live layout); counting
// works and flush writes JSONL.
fs.writeFileSync(path.join(modulesDir, "modules", "read-probe.enabled"), "");
mod(makeApi("renderer", modulesDir));
const wrapped = fs.readFileSync;
check("P1 installed with sentinel", wrapped !== origRead && !!wrapped.__patchmodReadProbe);
// Install marker must exist immediately (before any flush).
const markerFile = path.join(tmp, "fc-read-probe.jsonl");
check(
  "P1 install marker written",
  fs.existsSync(markerFile) && fs.readFileSync(markerFile, "utf8").includes('"installed":true'),
);
const c1 = fs.readFileSync(dataFile, "utf8");
const c2 = fs.readFileSync(dataFile, "utf8");
check("P1 passthrough content", c1 === "graph G1 {}\n" && c2 === c1);
wrapped.__patchmodReadProbe.flush();
const outFile = path.join(tmp, "fc-read-probe.jsonl");
check("P1 flush file exists", fs.existsSync(outFile));
if (fs.existsSync(outFile)) {
  const rec = JSON.parse(fs.readFileSync(outFile, "utf8").trim().split("\n").pop());
  check("P1 flush counts reads", rec.totalReads >= 2);
  check(
    "P1 flush has top prefixes",
    Array.isArray(rec.top) && rec.top.length >= 1 && typeof rec.top[0].calls === "number",
  );
  console.log("P1 detail top=" + JSON.stringify(rec.top[0]));
}

// P2: non-renderer context installs nothing.
const before = fs.readFileSync;
mod(makeApi("main", modulesDir));
check("P2 main ctx untouched", fs.readFileSync === before);

console.log(
  failures.length ? "READ-PROBE FAILURES: " + failures.join(",") : "HARNESS-READ-PROBE DONE",
);
process.exit(failures.length ? 1 : 0);
