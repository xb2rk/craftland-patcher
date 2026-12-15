// read-probe: TEMPORARY measurement module (dormant unless enabled).
//
// The 2026-12-12 build trace showed the longest renderer main-thread
// blocks dominated by synchronous readFileUtf8 (11-17s per block),
// but the trace export carries no caller stacks and no file paths, so
// it is unknown whether the editor re-reads a few files in a loop or
// reads thousands of distinct files once. This probe answers that:
//
//   - ACTIVE only when a sentinel file `read-probe.enabled` exists
//     either in the _patchmods root or its modules/ subdir (the
//     production loader sets api.modulesDir to the _patchmods root,
//     while this file lives in modules/; accept both). Otherwise it
//     installs nothing and returns immediately.
//   - When active: counts fs.readFileSync / fs.existsSync calls by
//     directory prefix and total bytes read, and every 10s appends
//     one JSON line to <os.tmpdir()>/fc-read-probe.jsonl. It NEVER
//     alters behavior: wrappers are pure pass-through counters.
//   - Also reports freeze-guard stats when that module installed
//     first (fs.existsSync.__patchmodFreezeGuard), so the cache hit
//     rate is measured in the same run.
//
// Remove the sentinel (or the module entry) when done measuring.
"use strict";
/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return;
  if (typeof api.has === "function" && api.has("read-probe")) return;
  const fs = api.fs || require("fs");
  const path = api.path || require("path");
  const os = require("os");
  if (!fs || typeof fs.existsSync !== "function") return;
  // Dormant unless explicitly enabled by the operator.
  try {
    const dir = (api.modulesDir || "") + "";
    if (!dir) return;
    const enabled =
      fs.existsSync(path.join(dir, "read-probe.enabled")) ||
      fs.existsSync(path.join(dir, "modules", "read-probe.enabled"));
    if (!enabled) return;
  } catch (e) {
    return;
  }
  if (fs.readFileSync && fs.readFileSync.__patchmodReadProbe) {
    if (typeof api.mark === "function") api.mark("read-probe");
    return;
  }
  const outPath = path.join(os.tmpdir(), "fc-read-probe.jsonl");
  const FLUSH_MS = 10000;
  const counts = new Map(); // prefix -> {calls, bytes}
  let totalReads = 0;
  let totalExists = 0;
  function prefixOf(p) {
    if (typeof p !== "string") return "<non-string>";
    const norm = p.replace(/\\/g, "/");
    const parts = norm.split("/");
    // Keep: drive/root + first two segments (enough to separate
    // Temp/UGCLanguage/compiled vs Assets/Scripts vs Libraries...).
    return parts.slice(0, 4).join("/");
  }
  function bump(p, bytes) {
    const key = prefixOf(p);
    let rec = counts.get(key);
    if (!rec) {
      rec = { calls: 0, bytes: 0 };
      counts.set(key, rec);
    }
    rec.calls++;
    rec.bytes += bytes;
  }
  function flush() {
    try {
      const top = Array.from(counts.entries())
        .map(([prefix, r]) => ({ prefix: prefix, calls: r.calls, bytes: r.bytes }))
        .sort((a, b) => b.calls - a.calls)
        .slice(0, 12);
      const fg = fs.existsSync && fs.existsSync.__patchmodFreezeGuard;
      const line =
        JSON.stringify({
          ts: new Date().toISOString(),
          totalReads: totalReads,
          totalExistsCounted: totalExists,
          freezeGuard: fg ? { underlying: fg.underlying, cacheHits: fg.cacheHits } : null,
          top: top,
        }) + "\n";
      fs.appendFileSync(outPath, line);
      if (typeof api.log === "function") api.log("read-probe", "flushed to " + outPath);
    } catch (e) {
      /* probe must never disturb the editor */
    }
  }
  if (typeof fs.readFileSync === "function") {
    const origRead = fs.readFileSync;
    const wrappedRead = function (p) {
      const r = origRead.apply(this, arguments);
      try {
        totalReads++;
        bump(p, r && typeof r.length === "number" ? r.length : 0);
      } catch (e) {}
      return r;
    };
    wrappedRead.__patchmodReadProbe = {
      flush: flush,
      counts: counts,
      totalReads: () => totalReads,
    };
    wrappedRead.__patchmodOrig = origRead;
    try {
      fs.readFileSync = wrappedRead;
    } catch (e) {
      return;
    }
  }
  if (typeof fs.existsSync === "function") {
    const origExists = fs.existsSync;
    const wrappedExists = function (p) {
      const r = origExists.apply(this, arguments);
      try {
        totalExists++;
      } catch (e) {}
      return r;
    };
    wrappedExists.__patchmodReadProbe = true;
    // Preserve freeze-guard stats visibility for the flush report.
    if (origExists.__patchmodFreezeGuard)
      wrappedExists.__patchmodFreezeGuard = origExists.__patchmodFreezeGuard;
    try {
      fs.existsSync = wrappedExists;
    } catch (e) {
      return;
    }
  }
  // Immediate install marker: distinguishes "module never loaded"
  // (no file) from "loaded but flush failing" (marker only). Written
  // synchronously at install, before the first interval flush.
  try {
    fs.appendFileSync(
      outPath,
      JSON.stringify({ ts: new Date().toISOString(), installed: true }) + "\n",
    );
  } catch (e) {
    /* probe must never disturb the editor */
  }
  const timer = setInterval(flush, FLUSH_MS);
  if (timer && typeof timer.unref === "function") timer.unref();
  if (typeof api.mark === "function") api.mark("read-probe");
  if (typeof api.log === "function")
    api.log("read-probe", "active (sentinel present), writing " + outPath);
};
