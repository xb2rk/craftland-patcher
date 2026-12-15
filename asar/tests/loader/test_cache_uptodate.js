"use strict";
const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}
function finish() {
  if (failures.length) {
    console.log("FAILURES: " + failures.join(","));
    process.exit(1);
  }
  console.log("DONE");
}

// Behavioral test for cache-uptodate module (loader replacement for
// cache-uptodate-fix + audio-skip static specs).
const mod = require("../../runtime/modules/cache-uptodate.js");
const BS = String.fromCharCode(92);
let srcMtime = 1000;
let infoMtime = 2000;
let outExists = true;
let statThrows = false;
const infoPath = "/proj/Cache" + BS + "F1.info";
const fakeFs = {
  statSync: (p) => {
    if (statThrows) throw new Error("statfail");
    if (p === "/proj/Assets/a.ogg") return { mtimeMs: srcMtime };
    if (p === infoPath) return { mtimeMs: infoMtime };
    throw new Error("ENOENT " + p);
  },
  readFileSync: (p) => {
    if (p === infoPath) return JSON.stringify({ infoMd5: "s", files: [{ path: BS + "out1" }] });
    throw new Error("ENOENT " + p);
  },
  existsSync: (p) => (p.endsWith("out1") ? outExists : false),
};
let origCalls = 0;
class Ce {
  constructor() {
    this.projectFolder = "/proj/";
  }
  GetFullPath(e) {
    return "/proj/Assets/" + e;
  }
  CheckCacheUpToDate(e, t, a) {
    origCalls++;
    t.__infoMd5 = "H-" + e;
    return false;
  }
}
const marked = new Set();
const api = {
  ctx: "renderer",
  manifest: {
    modules: [{ id: "cache-uptodate", file: "modules/cache-uptodate.js", contexts: ["renderer"] }],
  },
  fs: fakeFs,
  has: (id) => marked.has(id),
  mark: (id) => marked.add(id),
  log: () => {},
  whenModule: (id, fn) => {
    fn({ J: Ce });
    return true;
  },
};
mod(api);
const inst = new Ce();
check("C0 marked after install", marked.has("cache-uptodate"));
const wrappedRef = Ce.prototype.CheckCacheUpToDate;
origCalls = 0;
const t1 = { fileId: "F1", __infoMd5: "H-a.ogg" };
check("C1 fastpath hit returns true", inst.CheckCacheUpToDate("a.ogg", t1) === true);
check("C1 original not called", origCalls === 0);
check("C1 preset __infoMd5 preserved", t1.__infoMd5 === "H-a.ogg");
srcMtime = 3000;
check(
  "C2 source newer falls through",
  inst.CheckCacheUpToDate("a.ogg", { fileId: "F1", __infoMd5: "x" }) === false && origCalls === 1,
);
srcMtime = 1000;
outExists = false;
check(
  "C3 output missing falls through",
  inst.CheckCacheUpToDate("a.ogg", { fileId: "F1", __infoMd5: "x" }) === false && origCalls === 2,
);
outExists = true;
const t4 = { fileId: "F1" };
check(
  "C4 missing __infoMd5 still hits",
  inst.CheckCacheUpToDate("a.ogg", t4) === true && origCalls === 2,
);
check("C4 snapshot infoMd5 adopted", t4.__infoMd5 === "s");
statThrows = true;
check(
  "C5 stat throw falls through",
  inst.CheckCacheUpToDate("a.ogg", { fileId: "F1", __infoMd5: "x" }) === false && origCalls === 3,
);
statThrows = false;
const api2 = {
  ctx: "renderer",
  manifest: api.manifest,
  fs: fakeFs,
  has: () => false,
  mark: () => {},
  log: () => {},
  whenModule: (id, fn) => {
    fn({});
    return true;
  },
};
mod(api2);
check("C6 scan failure leaves wrapper untouched", Ce.prototype.CheckCacheUpToDate === wrappedRef);
const api3 = {
  ctx: "renderer",
  manifest: api.manifest,
  fs: fakeFs,
  has: () => false,
  mark: () => {},
  log: () => {},
  whenModule: api.whenModule,
};
mod(api3);
check("C7 second install is branded no-op", Ce.prototype.CheckCacheUpToDate === wrappedRef);
finish();
