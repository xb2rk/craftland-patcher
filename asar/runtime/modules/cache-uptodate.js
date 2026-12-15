"use strict";
// cache-uptodate: external replacement for the cache-uptodate-fix and
// audio-skip static specs. CheckCacheUpToDate (common~ED module 57706,
// export J) recomputes a content hash of the source and of every
// cached output on each call; a hash mismatch makes it delete the
// cache snapshot and report stale, so stock reimports audio/GIF/
// terrain/FBX assets on every editor open. The static fast path that
// shipped in the combined candidate returns up-to-date early when the
// source is no newer than the .info snapshot file and every snapshot
// output still exists. This module installs the identical fast path
// as a prototype wrapper located by scanning the module exports for
// the CheckCacheUpToDate method name (numeric id 57706 is only a
// manifest-configurable hint, verified at build time by the B1
// signature registry).
//
// Semantics preserved from the static patch, including its limits:
// - Stock assigns t.__infoMd5 (fresh content hash) inside the method
//   before its own check; some importers (GD atlas/FBX) pre-set the
//   field, the ED/EGD audio and terrain callers do not. The static
//   patch therefore ran after that assignment. This wrapper cannot
//   recompute the hash, so on a fast-path hit it adopts the
//   snapshot's stored infoMd5 when the field is absent, and leaves a
//   pre-set value untouched - the same value downstream md5Info
//   comparisons would have seen from the importer.
// - Any doubt (missing fields, stat/read errors, snapshot without a
//   files list) falls through to the original method untouched.
// - The EGD audio caller reaches this same prototype method, which
//   is why the audio-skip caller-side duplicate spec is retired.
//
// Fail-safe: scan failure, missing host, or any internal error leaves
// stock behavior in place. Idempotent via api.has/mark and a branded
// wrapper on the prototype.
const protoScan = require("./_proto-scan");

/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return;
  if (typeof api.has === "function" && api.has("cache-uptodate")) return;
  let opts = {};
  try {
    const ms = (api.manifest && api.manifest.modules) || [];
    for (const m of ms) {
      if (m && m.id === "cache-uptodate") {
        opts = m.options || {};
        break;
      }
    }
  } catch (_) {}
  const moduleId = typeof opts.moduleId === "number" ? opts.moduleId : 57706;
  const whenTimeoutMs = typeof opts.whenTimeoutMs === "number" ? opts.whenTimeoutMs : 8000;
  const log = (msg) => {
    try {
      if (api.log) api.log("cache-uptodate", msg);
    } catch (_) {}
  };

  const dlogEnabled = opts.dlog === true;
  function dlog(rec) {
    if (!dlogEnabled) return;
    try {
      const fs = require("fs");
      const os = require("os");
      const pathMod = require("path");
      fs.appendFileSync(
        pathMod.join(os.tmpdir(), "fc-cache-uptodate.jsonl"),
        JSON.stringify(Object.assign({ ts: Date.now() }, rec)) + "\n",
      );
    } catch (_) {}
  }

  function fastPath(self, e, t, miss) {
    const fail = (reason) => {
      miss.push(reason);
      return false;
    };
    if (!t || typeof t !== "object") return fail("no-meta");
    if (!self || typeof self.GetFullPath !== "function" || typeof self.projectFolder !== "string")
      return fail("no-host");
    if (t.fileId === null || t.fileId === undefined) return fail("no-fileid");
    const fs = api.fs || require("fs");
    if (
      !fs ||
      typeof fs.statSync !== "function" ||
      typeof fs.readFileSync !== "function" ||
      typeof fs.existsSync !== "function"
    )
      return fail("no-fs");
    const r = self.GetFullPath(e);
    const i = self.projectFolder + "Cache\\" + t.fileId;
    const o = i + ".info";
    const si = fs.statSync(r);
    const so = fs.statSync(o);
    if (!si || !so) return fail("stat-missing");
    if (!(si.mtimeMs <= so.mtimeMs)) return fail("source-newer");
    const snap = JSON.parse(fs.readFileSync(o, "utf8"));
    if (!snap || !snap.files) return fail("snap-unparseable");
    if (!snap.files.every((f) => fs.existsSync(i + f.path))) return fail("snap-output-missing");
    if (
      (typeof t.__infoMd5 !== "string" || t.__infoMd5.length === 0) &&
      typeof snap.infoMd5 === "string"
    ) {
      t.__infoMd5 = snap.infoMd5;
    }
    return true;
  }

  function install(exportsObj) {
    const found = protoScan.findMethodOwner(exportsObj, "CheckCacheUpToDate");
    if (!found) {
      log("host prototype not found (module " + moduleId + "), stock behavior");
      return;
    }
    const installed = protoScan.wrapOnce(
      found.owner,
      "CheckCacheUpToDate",
      "__patchmodCacheUptoDate",
      (orig) =>
        function (e, t, a) {
          const miss = [];
          try {
            if (fastPath(this, e, t, miss)) return true;
          } catch (err) {
            miss.push("throw:" + (err && err.message));
          }
          dlog({ miss: miss.join(",") || "unknown", fileId: t && t.fileId });
          return orig.apply(this, arguments);
        },
    );
    if (installed) {
      if (typeof api.mark === "function") api.mark("cache-uptodate");
      log("CheckCacheUpToDate mtime fast path installed");
      dlog({ installed: true });
    }
  }

  try {
    if (typeof api.whenModule === "function") {
      api.whenModule(moduleId, install, whenTimeoutMs);
    } else if (typeof api.requireModule === "function") {
      install(api.requireModule(moduleId));
    } else {
      log("no module binding available, stock behavior");
    }
  } catch (err) {
    log("install failed, stock behavior: " + (err && err.message));
  }
};
