"use strict";
// Behavioral test for compile-dedupe module with stub host class.
const failures = [];
function check(name, cond) {
  console.log(name + "=" + cond);
  if (!cond) failures.push(name);
}
class Host {
  constructor() {
    this.calls = 0;
    this.genCalls = 0;
    this.delayMs = 30;
    this.failNext = false;
  }
  async GenerateEditorLib() {
    this.genCalls++;
    await new Promise((r) => setTimeout(r, this.genDelayMs || 0));
    return "regen-ok";
  }
  async CallCompiler() {
    this.calls++;
    await new Promise((r) => setTimeout(r, this.delayMs));
    if (this.failNext) {
      this.failNext = false;
      return new Error("spawn failed");
    }
    // Stock sentinel shape: success resolves null (Ha.rW).
    return null;
  }
}
let currentKey = "k1";
const marked = new Set();
const api = {
  ctx: "renderer",
  has: (id) => marked.has(id),
  mark: (id) => marked.add(id),
  log: () => {},
  manifest: {
    modules: [{ id: "compile-dedupe", options: { hostModuleId: 26194, keyFn: () => currentKey } }],
  },
  requireModule: (id) => {
    if (id !== 26194) throw new Error("bad id");
    return { Host };
  },
  whenModule: () => false,
};
const mod = require("../../runtime/modules/compile-dedupe.js");
mod(api);
const h = new Host();
(async () => {
  // S1 concurrent same-key coalesce
  h.calls = 0;
  const rs = await Promise.all([h.CallCompiler(), h.CallCompiler(), h.CallCompiler()]);
  check("S1 coalesce calls=1", h.calls === 1 && rs.every((r) => r === null));
  // S2 sequential same-key memo hit
  const r2 = await h.CallCompiler();
  check("S2 memo calls=1", h.calls === 1 && r2 === null);
  // S3 key change respawns
  currentKey = "k2";
  await h.CallCompiler();
  check("S3 changed calls=2", h.calls === 2);
  // S4 regen in-flight awaited before spawn
  h.genDelayMs = 120;
  h.calls = 0;
  currentKey = "k3";
  const genP = h.GenerateEditorLib();
  const callP = h.CallCompiler();
  check("S4 not-spawned-yet", h.calls === 0);
  await genP;
  await callP;
  check("S4 spawned-after-regen calls=1", h.calls === 1);
  // S5 failure not memoized
  h.failNext = true;
  currentKey = "k4";
  h.calls = 0;
  const rf = await h.CallCompiler();
  const rr = await h.CallCompiler();
  check("S5 failure-retries calls=2", h.calls === 2 && rr === null && rf instanceof Error);
  // S6 no double-wrap on re-install
  mod(api);
  currentKey = "k5";
  h.calls = 0;
  await h.CallCompiler();
  check("S6 single-wrap calls=1", h.calls === 1);
  // S7 DI-shaped host, instance pre-registered; 26194 exports {} (real
  // stock shape: module 26194 has no a.d exports). Patch must come from
  // the DI instance prototype (32492.V.Get(95228.j_)), not exports scan.
  function makeDiApi(HostClass, mode) {
    const token = function () {};
    token.toString = () => "reserved.mod.ugclanguage";
    const listeners = [];
    const mods = new Map();
    const container = {
      Get: (tok) => mods.get(tok),
      Register: (tok, inst) => {
        if (!mods.has(tok)) {
          mods.set(tok, inst);
          listeners.slice().forEach((fn) => fn(tok));
        }
      },
      OnRegistered: {
        Listen: (fn) => {
          listeners.push(fn);
        },
      },
    };
    const marked2 = new Set();
    const inst = new HostClass();
    const api2 = {
      ctx: "renderer",
      has: (id) => marked2.has(id),
      mark: (id) => marked2.add(id),
      log: () => {},
      manifest: {
        modules: [
          { id: "compile-dedupe", options: { hostModuleId: 26194, keyFn: () => "di-key" } },
        ],
      },
      requireModule: (id) => {
        if (id === 32492) return { V: container };
        if (id === 95228) return { j_: token };
        if (id === 71727)
          return { f: (name) => (name === "reserved.mod.ugclanguage" ? token : function () {}) };
        if (id === 26194) return {};
        throw new Error("bad id " + id);
      },
      whenModule: () => false,
    };
    if (mode === "pre") container.Register(token, inst);
    return { api: api2, container, token, inst };
  }
  class HostDI1 {
    constructor() {
      this.calls = 0;
    }
    async CallCompiler() {
      this.calls++;
      await new Promise((r) => setTimeout(r, 10));
      return null; // stock success sentinel (Ha.rW)
    }
  }
  class HostDI2 {
    constructor() {
      this.calls = 0;
    }
    async CallCompiler() {
      this.calls++;
      await new Promise((r) => setTimeout(r, 10));
      return null;
    }
  }
  async function diCoalesceCheck(name, h) {
    const rs = await Promise.all([h.CallCompiler(), h.CallCompiler()]);
    const r2 = await h.CallCompiler();
    check(name, h.calls === 1 && rs.every((r) => r === null) && r2 === null);
  }
  {
    const d = makeDiApi(HostDI1, "pre");
    mod(d.api);
    await diCoalesceCheck("S7 DI-pre-registered calls=1", d.inst);
  }
  // S8 registration AFTER module load (capture-time shape: instance is
  // registered during 26194 execution, after the loader callback ran):
  // nothing patched until container.Register fires OnRegistered.
  {
    const d = makeDiApi(HostDI2, "post");
    mod(d.api);
    check("S8 DI-not-yet-registered no-patch", !HostDI2.prototype.CallCompiler.__patchmodDedupe);
    d.container.Register(d.token, d.inst);
    check(
      "S8 DI-registered-via-OnRegistered patch",
      !!HostDI2.prototype.CallCompiler.__patchmodDedupe,
    );
    await diCoalesceCheck("S8 DI-deferred calls=1", d.inst);
  }
  // S9 stock success sentinel is null (Ha.rW=null; failures are Error
  // objects): a null result must memoize like any other success.
  class HostNull {
    constructor() {
      this.calls = 0;
    }
    async CallCompiler() {
      this.calls++;
      return null;
    }
  }
  {
    const marked3 = new Set();
    const api3 = {
      ctx: "renderer",
      has: (id) => marked3.has(id),
      mark: (id) => marked3.add(id),
      log: () => {},
      manifest: {
        modules: [
          { id: "compile-dedupe", options: { hostModuleId: 26194, keyFn: () => "null-key" } },
        ],
      },
      requireModule: (id) => {
        if (id !== 26194) throw new Error("bad id");
        return { Host: HostNull };
      },
      whenModule: () => false,
    };
    mod(api3);
    const hn = new HostNull();
    const a1 = await hn.CallCompiler();
    const a2 = await hn.CallCompiler();
    check("S9 null-success memo calls=1", hn.calls === 1 && a1 === null && a2 === null);
  }
  // S10 non-sentinel non-Error results (undefined, arbitrary values)
  // must NOT memoize: only the stock null sentinel counts as success
  // unless options.successValues pins exact values.
  class HostWeird {
    constructor() {
      this.calls = 0;
      this.mode = "undefined";
    }
    async CallCompiler() {
      this.calls++;
      if (this.mode === "undefined") return undefined;
      return "OK";
    }
  }
  {
    const marked4 = new Set();
    const api4 = {
      ctx: "renderer",
      has: (id) => marked4.has(id),
      mark: (id) => marked4.add(id),
      log: () => {},
      manifest: {
        modules: [
          { id: "compile-dedupe", options: { hostModuleId: 26194, keyFn: () => "weird-key" } },
        ],
      },
      requireModule: (id) => {
        if (id !== 26194) throw new Error("bad id");
        return { Host: HostWeird };
      },
      whenModule: () => false,
    };
    mod(api4);
    const hw = new HostWeird();
    await hw.CallCompiler();
    await hw.CallCompiler();
    check("S10 undefined-not-memoized calls=2", hw.calls === 2);
    hw.mode = "string";
    await hw.CallCompiler();
    await hw.CallCompiler();
    check("S10 arbitrary-value-not-memoized calls=4", hw.calls === 4);
  }
  // A strict preview always spawns, including for an unchanged editor key.
  for (const project of ["PlantsVsZombiesFCC", "DigAPet", "Other"]) {
    const strict = new Host();
    currentKey = "strict-" + project;
    const cwd = "D:\\Craftland Projects\\" + project;
    const env = { FCC_BUILD_KIND: "preview", FCC_PHASE310_ONLY: "1" };
    await strict.CallCompiler("fccompile_external.exe", ["-g"], { cwd, env });
    await strict.CallCompiler("fccompile_external.exe", ["-g"], { cwd, env });
    check("strict preview scope for " + project, strict.calls === (project === "Other" ? 1 : 2));
    env.FCC_BUILD_KIND = "publish";
    const before = strict.calls;
    await strict.CallCompiler("fccompile_external.exe", ["-g", "-c"], { cwd, env });
    await strict.CallCompiler("fccompile_external.exe", ["-g", "-c"], { cwd, env });
    check("Publish bypasses dedupe for " + project, strict.calls === before + 2);
  }
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  console.log("HARNESS-DEDUPE DONE");
})().catch((e) => {
  console.error("HARNESS FAIL", e);
  process.exit(1);
});
