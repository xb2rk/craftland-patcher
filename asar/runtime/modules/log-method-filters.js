"use strict";
// log-method-filters: external replacement for the HandleLogMsg
// replacements of the log-noise static spec (common~E chunk:6867 and
// gameview copies of webpack module 93161, export sy). The stock
// bridge handler dispatches every Unity log message to
// console.userLog/userLogWarning/userLogError; the static patch
// inserted an early return dropping missing-script messages:
//   locKey (string) containing 'missing' case-insensitively or the
//   literal 'referenced script', or locParams containing 'is missing'.
// This module wraps the prototype method with the identical
// predicate, located by scanning the module exports for the
// HandleLogMsg method name (numeric id 93161 is a manifest hint
// verified at build time by the B1 signature registry). Wrapping
// the method itself (not console.*) keeps the same layer as the
// static patch: dropped messages never reach FE log reporting.
//
// The editorview logType-4 variant (module 26194) is a different
// class and stays an accepted-miss (signature
// handlelogmsg-editor-26194) until spike S5 decides reachability.
// The remaining log-noise replacements (console.warn call sites and
// EGD Unity-print filters) intentionally stay static: FE log init
// captures console.* and also reports to its log file independently
// of the console passthrough (see warn-off module header), so a
// console-level filter cannot reproduce source-level suppression
// for those call sites.
//
// Fail-safe: scan failure or missing host leaves stock behavior.
// Idempotent via api.has/mark and a branded wrapper.
const protoScan = require("./_proto-scan");

/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return;
  if (typeof api.has === "function" && api.has("log-method-filters")) return;
  let opts = {};
  try {
    const ms = (api.manifest && api.manifest.modules) || [];
    for (const m of ms) {
      if (m && m.id === "log-method-filters") {
        opts = m.options || {};
        break;
      }
    }
  } catch (_) {}
  const moduleId = typeof opts.moduleId === "number" ? opts.moduleId : 93161;
  const whenTimeoutMs = typeof opts.whenTimeoutMs === "number" ? opts.whenTimeoutMs : 8000;
  const log = (msg) => {
    try {
      if (api.log) api.log("log-method-filters", msg);
    } catch (_) {}
  };

  function install(exportsObj) {
    const found = protoScan.findMethodOwner(exportsObj, "HandleLogMsg");
    if (!found) {
      log("host prototype not found (module " + moduleId + "), stock behavior");
      return;
    }
    const installed = protoScan.wrapOnce(
      found.owner,
      "HandleLogMsg",
      "__patchmodLogMethodFilters",
      (orig) =>
        function (e) {
          try {
            if (
              e &&
              typeof e.locKey === "string" &&
              (e.locKey.toLowerCase().includes("missing") || e.locKey.includes("referenced script"))
            )
              return undefined;
            if (e && e.locParams && String(e.locParams).includes("is missing")) return undefined;
          } catch (_) {}
          return orig.apply(this, arguments);
        },
    );
    if (installed) {
      if (typeof api.mark === "function") api.mark("log-method-filters");
      log("HandleLogMsg missing-script filter installed");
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
