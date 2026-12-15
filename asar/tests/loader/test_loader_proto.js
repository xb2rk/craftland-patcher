// Behavioral tests for the v2 asar-loader prototype (tools/test_loader_proto.js).
// Run: node tools/test_loader_proto.js   (exit 0 = all pass)
// Covers: (1) warn-off module unit behavior + idempotent brand check,
// (2) renderer snippet in a single realm (as in Electron nodeIntegration):
//     seeded capture chunk -> callback loads external module BEFORE the
//     simulated entry executes, DISABLE kill switch, re-eval idempotency,
// (3) main snippet: identity wrapProtocol with the real (renderer-only)
//     manifest, then a synthetic fixture proving a throwing module does not
//     block later modules, successful modules are marked, failed ones are not,
//     and wrapProtocol composes first-registered-outermost.
// Fixtures are created under out/_test-* and removed afterwards. Nothing is
// written to the Craftland Studio install dir.
"use strict";
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const ROOT = path.resolve(__dirname, "..", "..", "runtime");
const OUT = process.env.CRAFT_VERIFY_DIR || path.join(ROOT, "..", "..", "out", "loader");
const REAL_WARN_OFF = path.join(ROOT, "modules", "warn-off.js");
const REAL_MANIFEST = path.join(ROOT, "manifest.json");
const MAIN_SNIPPET = fs.readFileSync(path.join(ROOT, "snippets", "main-loader.js"), "utf8");
const RENDERER_SNIPPET = fs.readFileSync(path.join(ROOT, "snippets", "renderer-loader.js"), "utf8");

let passed = 0;
function ok(name, cond) {
  assert.ok(cond, name);
  passed++;
  process.stdout.write("PASS " + name + "\n");
}
function makeFixture(manifestObj, files) {
  const dir = fs.mkdtempSync(path.join(OUT, "_test-"));
  fs.mkdirSync(path.join(dir, "modules"), { recursive: true });
  if (manifestObj)
    fs.writeFileSync(path.join(dir, "manifest.json"), JSON.stringify(manifestObj, null, 2));
  for (const rel of Object.keys(files || {})) {
    const dest = path.join(dir, rel);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(dest, files[rel]);
  }
  return dir;
}
function copyRealPatchmods(dir) {
  fs.mkdirSync(path.join(dir, "modules"), { recursive: true });
  fs.copyFileSync(REAL_MANIFEST, path.join(dir, "manifest.json"));
  fs.copyFileSync(REAL_WARN_OFF, path.join(dir, "modules", "warn-off.js"));
}
function installRecorderConsole() {
  const saved = { warn: console.warn, log: console.log, error: console.error };
  const calls = { warn: [], log: [], error: [] };
  console.warn = function () {
    calls.warn.push(Array.from(arguments));
    return "orig-warn-ret";
  };
  console.log = function () {
    calls.log.push(Array.from(arguments).join(" "));
  };
  console.error = function () {
    calls.error.push(Array.from(arguments).join(" "));
  };
  const origWarn = console.warn;
  return {
    saved,
    calls,
    origWarn,
    restore: function () {
      console.warn = saved.warn;
      console.log = saved.log;
      console.error = saved.error;
    },
  };
}
function cleanGlobals() {
  delete globalThis.__patchLoaderMainV2;
  delete globalThis.__patchLoaderRendererV2;
  delete globalThis.__patchWR;
  delete globalThis.webpackChunkFE;
  delete globalThis.__patchmodsDir;
  delete global.require;
  delete global.__dirname;
}
function evalSnippet(code, dir, filename) {
  global.require = require;
  global.__dirname = dir;
  globalThis.__patchmodsDir = dir;
  vm.runInThisContext(code, { filename: filename });
}

const tmpDirs = [];
try {
  fs.mkdirSync(OUT, { recursive: true });

  // ---- (1) warn-off unit -------------------------------------------------
  {
    const warnOff = require(REAL_WARN_OFF);
    const rec = installRecorderConsole();
    try {
      const loaded = new Set();
      const api = {
        ctx: "renderer",
        has: function (id) {
          return loaded.has(id);
        },
        mark: function (id) {
          loaded.add(id);
        },
        origConsole: { warn: rec.origWarn },
      };
      warnOff(api);
      ok(
        "warn-off installs wrapper",
        console.warn !== rec.origWarn && console.warn.__patchmodWarnOff === true,
      );
      ok("warn-off marks itself", api.has("warn-off"));
      const retDrop = console.warn("Send UpdateResourceByData to Unity", "n", "u", "t", "d");
      ok(
        "warn-off drops exact warn (returns undefined)",
        retDrop === undefined && rec.calls.warn.length === 0,
      );
      const retPass = console.warn("something else", 42);
      ok(
        "warn-off passes other warns through with return value",
        retPass === "orig-warn-ret" && rec.calls.warn.length === 1 && rec.calls.warn[0][1] === 42,
      );
      console.warn("Send UpdateResourceByData to Unity!");
      ok("warn-off does not over-drop near-miss strings", rec.calls.warn.length === 2);
      // FE-rewrapped form (live-verified 2026-12-12): FE Init captures this
      // wrapper as its passthrough and parseLog re-invokes it as
      // ("WARNING:", ...originalArgs). The prefixed exact form must drop;
      // the prefixed near-miss must still pass through.
      console.warn("WARNING:", "Send UpdateResourceByData to Unity", "x");
      ok("warn-off drops FE-prefixed WARNING: form", rec.calls.warn.length === 2);
      console.warn("WARNING:", "Send UpdateResourceByData to Unity!", "x");
      ok("warn-off passes FE-prefixed near-miss", rec.calls.warn.length === 3);
      const wrappedOnce = console.warn;
      warnOff(api); // second call: has() guard + brand check
      ok("warn-off second install is a no-op (same wrapper)", console.warn === wrappedOnce);
      const mainApi = {
        ctx: "main",
        has: function () {
          return false;
        },
        mark: function () {
          throw new Error("must not mark");
        },
        origConsole: { warn: rec.origWarn },
      };
      warnOff(mainApi);
      ok("warn-off ignores non-renderer ctx without marking", console.warn === wrappedOnce);
    } finally {
      rec.restore();
    }
  }

  // ---- (2a) renderer snippet: capture chunk loads warn-off ---------------
  {
    const dir = makeFixture(null, {});
    tmpDirs.push(dir);
    copyRealPatchmods(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      ok(
        "renderer snippet seeds exactly one capture chunk",
        Array.isArray(globalThis.webpackChunkFE) && globalThis.webpackChunkFE.length === 1,
      );
      const chunk = globalThis.webpackChunkFE[0];
      ok(
        "renderer capture chunk id is 987654 with a callback",
        chunk[0][0] === 987654 && typeof chunk[2] === "function",
      );
      ok(
        "renderer console untouched before capture callback (entry not yet executed)",
        console.warn === rec.origWarn,
      );
      const fakeWr = function (id) {
        return { id: id };
      };
      fakeWr.m = {};
      fakeWr.c = {};
      chunk[2](fakeWr); // simulate webpack runtime processing the queue
      ok(
        "capture callback publishes __patchWR and api.wr",
        globalThis.__patchWR === fakeWr && globalThis.__patchLoaderRendererV2.wr === fakeWr,
      );
      ok(
        "renderer warn-off active after capture (dropped)",
        (console.warn("Send UpdateResourceByData to Unity", "x"), rec.calls.warn.length === 0),
      );
      console.warn("keep me");
      ok("renderer warn-off passes other warns", rec.calls.warn.length === 1);
      const api = globalThis.__patchLoaderRendererV2;
      ok(
        "renderer api identity (ctx/stockPackage/modulesDir/has)",
        api.ctx === "renderer" &&
          api.stockPackage === "1.19.4689915" &&
          api.modulesDir === dir &&
          api.has("warn-off"),
      );
      ok(
        "renderer ready log line emitted",
        rec.calls.log.some(function (l) {
          return l.indexOf("[patchmod] renderer: ready") === 0;
        }),
      );
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js"); // marker guard
      ok(
        "renderer snippet re-eval is idempotent (no second chunk)",
        globalThis.webpackChunkFE.length === 1,
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (2b) renderer snippet: DISABLE kill switch ------------------------
  {
    const dir = makeFixture(null, {});
    tmpDirs.push(dir);
    copyRealPatchmods(dir);
    fs.writeFileSync(path.join(dir, "DISABLE"), "");
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      const fakeWr = function () {
        return {};
      };
      fakeWr.m = {};
      fakeWr.c = {};
      globalThis.webpackChunkFE[0][2](fakeWr);
      ok("DISABLE: console.warn left stock", console.warn === rec.origWarn);
      console.warn("Send UpdateResourceByData to Unity", "x");
      ok("DISABLE: warn passes through (stock behavior)", rec.calls.warn.length === 1);
      ok(
        "DISABLE: log line mentions kill switch",
        rec.calls.log.some(function (l) {
          return l.indexOf("DISABLE") >= 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (2c) renderer snippet: corrupt manifest -> stock, no throw --------
  {
    const dir = makeFixture(null, {});
    tmpDirs.push(dir);
    fs.writeFileSync(path.join(dir, "manifest.json"), "{not json");
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      const fakeWr = function () {
        return {};
      };
      fakeWr.m = {};
      fakeWr.c = {};
      globalThis.webpackChunkFE[0][2](fakeWr); // must not throw into entry code
      ok("corrupt manifest: console.warn left stock", console.warn === rec.origWarn);
      ok(
        "corrupt manifest: log line reports unparseable manifest",
        rec.calls.log.some(function (l) {
          return l.indexOf("manifest unparseable") >= 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (2d) renderer snippet: missing module file -> per-module fail-safe -
  {
    const dir = makeFixture(
      {
        version: 1,
        stockPackage: "1.19.4689915",
        modules: [{ id: "warn-off", file: "modules/warn-off.js", contexts: ["renderer"] }],
      },
      {},
    );
    tmpDirs.push(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      const fakeWr = function () {
        return {};
      };
      fakeWr.m = {};
      fakeWr.c = {};
      globalThis.webpackChunkFE[0][2](fakeWr); // must not throw
      ok("missing module file: console.warn left stock", console.warn === rec.origWarn);
      ok(
        "missing module file: failure logged with module id",
        rec.calls.log.some(function (l) {
          return l.indexOf("[patchmod] renderer: module warn-off failed") === 0;
        }),
      );
      ok(
        "missing module file: module not marked loaded",
        globalThis.__patchLoaderRendererV2.has("warn-off") === false,
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (2e) renderer snippet: no manifest anywhere -> stock --------------
  {
    const dir = makeFixture(null, {});
    tmpDirs.push(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      const fakeWr = function () {
        return {};
      };
      fakeWr.m = {};
      fakeWr.c = {};
      globalThis.webpackChunkFE[0][2](fakeWr); // must not throw
      ok("no manifest: console.warn left stock", console.warn === rec.origWarn);
      ok(
        "no manifest: log line reports stock behavior",
        rec.calls.log.some(function (l) {
          return l.indexOf("no _patchmods manifest found") >= 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (2f) renderer snippet: stockPackage mismatch is recorded, not gated
  // Pinned current contract: snippets record manifest.stockPackage verbatim
  // and still load modules; version gating happens at build/sync time
  // (verify_anchors.py + sync_patchmods.py), not at runtime.
  {
    const dir = makeFixture(
      {
        version: 1,
        stockPackage: "9.9.9-mismatch",
        modules: [{ id: "warn-off", file: "modules/warn-off.js", contexts: ["renderer"] }],
      },
      {},
    );
    tmpDirs.push(dir);
    fs.mkdirSync(path.join(dir, "modules"), { recursive: true });
    fs.copyFileSync(REAL_WARN_OFF, path.join(dir, "modules", "warn-off.js"));
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(RENDERER_SNIPPET, dir, "renderer-loader.js");
      const fakeWr = function () {
        return {};
      };
      fakeWr.m = {};
      fakeWr.c = {};
      globalThis.webpackChunkFE[0][2](fakeWr);
      ok(
        "stockPackage mismatch: recorded verbatim on api",
        globalThis.__patchLoaderRendererV2.stockPackage === "9.9.9-mismatch",
      );
      ok(
        "stockPackage mismatch: module still loads (runtime does not gate)",
        globalThis.__patchLoaderRendererV2.has("warn-off") === true,
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (3a) main snippet: real manifest (renderer-only module) -----------
  {
    const dir = makeFixture(null, {});
    tmpDirs.push(dir);
    copyRealPatchmods(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(MAIN_SNIPPET, dir, "main-loader.js");
      const api = globalThis.__patchLoaderMainV2;
      const handler = function (r) {
        return r;
      };
      ok(
        "main api registered with identity wrapProtocol (no main modules)",
        !!api && api.ctx === "main" && api.wrapProtocol(handler) === handler,
      );
      ok("main api has() false for renderer-only warn-off", api.has("warn-off") === false);
      ok(
        "main ready log line emitted",
        rec.calls.log.some(function (l) {
          return l.indexOf("[patchmod] main: ready") === 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (3b) main snippet: throwing module isolation + wrap order ---------
  {
    const goodSrc =
      "module.exports=function(api){api.onProtocolWrap(function(h){return function(r){return h(r)+'w1>';};});api.onProtocolWrap(function(h){return function(r){return h(r)+'w2>';};});};\n";
    const badSrc = "module.exports=function(){throw new Error('boom-main');};\n";
    const dir = makeFixture(
      {
        version: 1,
        stockPackage: "1.19.4689915",
        modules: [
          { id: "bad-main", file: "modules/bad-main.js", contexts: ["main"] },
          { id: "good-main", file: "modules/good-main.js", contexts: ["main"] },
        ],
      },
      { "modules/bad-main.js": badSrc, "modules/good-main.js": goodSrc },
    );
    tmpDirs.push(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(MAIN_SNIPPET, dir, "main-loader.js");
      const api = globalThis.__patchLoaderMainV2;
      ok("main: throwing module is NOT marked (retryable)", api.has("bad-main") === false);
      ok(
        "main: later module still ran and is marked despite earlier failure",
        api.has("good-main") === true,
      );
      const composed = api.wrapProtocol(function (r) {
        return r;
      })("x");
      ok(
        "main: wrapProtocol composes first-registered outermost (x + w2> + w1>)",
        composed === "xw2>w1>",
      );
      ok(
        "main: module failure logged once with id",
        rec.calls.log.some(function (l) {
          return l.indexOf("[patchmod] main: module bad-main failed") === 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  // ---- (3c) main snippet: DISABLE kill switch --------------------------
  {
    const goodSrc2 = "module.exports=function(api){api.onProtocolWrap(function(h){return h;});};\n";
    const dir = makeFixture(
      {
        version: 1,
        stockPackage: "1.19.4689915",
        modules: [{ id: "good-main", file: "modules/good-main.js", contexts: ["main"] }],
      },
      { "modules/good-main.js": goodSrc2, DISABLE: "" },
    );
    tmpDirs.push(dir);
    const rec = installRecorderConsole();
    try {
      cleanGlobals();
      evalSnippet(MAIN_SNIPPET, dir, "main-loader.js");
      const api = globalThis.__patchLoaderMainV2;
      const handler = function (r) {
        return r;
      };
      ok("main DISABLE: module not loaded (not marked)", api.has("good-main") === false);
      ok(
        "main DISABLE: wrapProtocol stays identity (stock behavior)",
        api.wrapProtocol(handler) === handler,
      );
      ok(
        "main DISABLE: log line mentions kill switch",
        rec.calls.log.some(function (l) {
          return l.indexOf("DISABLE") >= 0;
        }),
      );
    } finally {
      rec.restore();
      cleanGlobals();
    }
  }

  console.log("");
  console.log("ALL " + passed + " TESTS PASS");
} finally {
  cleanGlobals();
  for (const d of tmpDirs) {
    try {
      fs.rmSync(d, { recursive: true, force: true });
    } catch (_) {}
  }
}
