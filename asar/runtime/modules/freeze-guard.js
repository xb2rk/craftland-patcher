// freeze-guard: throttle synchronous existsSync polling on the
// renderer main thread.
//
// DevTools trace of a real editor build (2026-12-12) showed two
// synchronous bursts freezing the UI: a 5.3s TimerFire block during
// the compile wait dominated by existsSync/readFileSync (editor code
// polling the filesystem in a hot loop), and a 3.9s block before
// RuntimeDataUrl. This module collapses the polling pattern only:
//
//   - NEGATIVE existsSync results are cached per path for 75ms.
//     A hot "wait until this file appears" loop collapses from
//     thousands of syscalls to ~1 per TTL window; detection latency
//     grows by at most the TTL, invisible next to the poll cycle.
//   - POSITIVE results are never cached (always a live syscall), so
//     deletions are observed immediately and no caller can act on a
//     stale "exists".
//   - Project imports probe destination names before copy, then stat
//     the file and read its sidecar immediately. Keep those reads live.
//   - Non-string paths (Buffer/URL) pass through untouched, cache
//     size is capped FIFO, and any internal error falls back to the
//     original function. This module must never break editor code.
//
// readFileSync is deliberately NOT wrapped: content caching would
// serve stale bytes. existsSync polling was the measured hot path.
"use strict";
/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return; // context guard: renderer-only
  if (typeof api.has === "function" && api.has("freeze-guard")) return; // idempotent
  const fs = api.fs || require("fs");
  if (!fs || typeof fs.existsSync !== "function") return; // nothing to wrap
  const orig = fs.existsSync;
  if (orig.__patchmodFreezeGuard) {
    if (typeof api.mark === "function") api.mark("freeze-guard");
    return;
  }
  const CACHE_MS = 75;
  const MAX_ENTRIES = 1024;
  const negative = new Map(); // path -> expiry epoch ms (insertion order = FIFO)
  const stats = { underlying: 0, cacheHits: 0 };
  const wrapped = function (p) {
    try {
      if (typeof p !== "string") {
        stats.underlying++;
        return orig.call(this, p);
      }
      // SaveOrDelete probes a missing package before writing it. Ye must
      // see that new file immediately when constructing the client list.
      if (
        p.indexOf("_patchmods") !== -1 ||
        /(?:^|[\\/])(?:assets|cache|temp[\\/](?:build|release|prebuild|debug|packagehistory))(?:[\\/]|$)|\.meta$/i.test(
          p,
        )
      ) {
        stats.underlying++;
        return orig.call(this, p);
      }
      const now = Date.now();
      const expiry = negative.get(p);
      if (expiry !== undefined) {
        if (expiry > now) {
          stats.cacheHits++;
          return false;
        }
        negative.delete(p);
      }
      stats.underlying++;
      const exists = orig.call(this, p);
      if (!exists) {
        if (negative.size >= MAX_ENTRIES) {
          negative.delete(negative.keys().next().value);
        }
        negative.set(p, Date.now() + CACHE_MS);
      }
      return exists;
    } catch (e) {
      return orig.call(this, p);
    }
  };
  wrapped.__patchmodFreezeGuard = stats;
  wrapped.__patchmodOrig = orig;
  try {
    fs.existsSync = wrapped;
  } catch (e) {
    return; // frozen fs object or similar: stock behavior
  }
  if (typeof api.mark === "function") api.mark("freeze-guard");
  if (typeof api.log === "function")
    api.log("freeze-guard", "existsSync negative-cache installed (75ms TTL)");
};
