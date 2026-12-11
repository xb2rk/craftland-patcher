// compile-dedupe (v2 loader prototype): coalesce + memoize editor compile calls.
//
// Problem (live evidence): one UI save + Run triggers compiler spawns A
// (save-triggered), B (build-game), C (start-clients). A fires while the
// editor is still regenerating editorGen (symbol bad/missing), so the
// wrapper fields it as a full compile; B repeats the work. This module
// wraps the host class prototype (module 26194 in current stock):
//   - awaits any in-flight GenerateEditorLib before spawning, and
//   - coalesces concurrent identical calls + memoizes the last successful
//     call for the same input key within the session.
// Fail-safe: no host found / no key / any error -> original behavior.
// Success detection is intentionally conservative: a resolved value that is
// not an Error counts as success (stock returns Ha.rW sentinel on success
// and Ha.zj on spawn failure; if the host module exposes the Ha enum via
// options.successValues, exact matching is used instead).
"use strict";
function findHostClass(exportsObj) {
  if (!exportsObj || (typeof exportsObj !== "object" && typeof exportsObj !== "function")) return null;
  var candidates = [];
  try { candidates.push(exportsObj.default); } catch (_) {}
  try { for (var k of Object.keys(exportsObj)) candidates.push(exportsObj[k]); } catch (_) {}
  for (var c of candidates) {
    if (typeof c !== "function") continue;
    var proto = c.prototype;
    if (proto && typeof proto.CallCompiler === "function") return c;
  }
  return null;
}
function isSuccessResult(res, successValues) {
  if (res instanceof Error) return false;
  if (Array.isArray(successValues) && successValues.length) return successValues.indexOf(res) >= 0;
  return res !== undefined && res !== null;
}
function defaultKey(self, api) {
  try {
    var fs = api && api.fs; var path = api && api.path;
    if (!fs || !path || !self || !self.editorGenPath) return null;
    var entries = fs.readdirSync(self.editorGenPath);
    var parts = [];
    for (var e of entries) {
      var low = String(e).toLowerCase();
      if (low.endsWith(".fcc") || low === "editor" + "gensymbol.json") {
        var st = fs.statSync(path.join(self.editorGenPath, e));
        parts.push(e + ":" + st.size + ":" + Math.round(st.mtimeMs));
      }
    }
    parts.sort();
    return parts.join(";");
  } catch (_) { return null; }
}
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return;
  if (typeof api.has === "function" && api.has("compile-dedupe")) return;
  var opts = {};
  try {
    var ms = (api.manifest && api.manifest.modules) || [];
    for (var m of ms) { if (m && m.id === "compile-dedupe") { opts = m.options || {}; break; } }
  } catch (_) {}
  var hostModuleId = typeof opts.hostModuleId === "number" ? opts.hostModuleId : 26194;
  var successValues = Array.isArray(opts.successValues) ? opts.successValues : null;
  var install = function (exportsObj) {
    try {
      var HostClass = findHostClass(exportsObj);
      if (!HostClass) return false;
      var proto = HostClass.prototype;
      if (!proto || typeof proto.CallCompiler !== "function") return false;
      if (proto.CallCompiler.__patchmodDedupe) return true;
      var origCall = proto.CallCompiler;
      var origGen = typeof proto.GenerateEditorLib === "function" ? proto.GenerateEditorLib : null;
      var inflight = null;
      var lastGood = null;
      var regenP = null;
      if (origGen) {
        proto.GenerateEditorLib = function () {
          var p = origGen.apply(this, arguments);
          if (p && typeof p.then === "function") {
            regenP = p;
            var clear = function () { if (regenP === p) regenP = null; };
            p.then(clear, clear);
          }
          return p;
        };
      }
      proto.CallCompiler = async function () {
        var self = this;
        var args = arguments;
        if (regenP) { try { await regenP; } catch (_) {} }
        var key = null;
        try { key = typeof opts.keyFn === "function" ? opts.keyFn(self, api) : defaultKey(self, api); } catch (_) { key = null; }
        if (key !== null) {
          if (inflight && inflight.key === key) return inflight.promise;
          if (lastGood && lastGood.key === key) return lastGood.result;
        }
        var raw = origCall.apply(self, args);
        var tracked = (async function () {
          var res = await raw;
          if (isSuccessResult(res, successValues) && key !== null) lastGood = { key: key, result: res };
          return res;
        })();
        if (key !== null) inflight = { key: key, promise: tracked };
        try { return await tracked; }
        finally { if (inflight && inflight.promise === tracked) inflight = null; }
      };
      proto.CallCompiler.__patchmodDedupe = true;
      if (typeof api.mark === "function") api.mark("compile-dedupe");
      if (api.log) api.log("compile-dedupe", "installed hostModule=" + hostModuleId);
      return true;
    } catch (_) { return false; }
  };
  var done = false;
  try {
    if (typeof api.requireModule === "function") {
      try { done = install(api.requireModule(hostModuleId)); } catch (_) {}
    }
  } catch (_) {}
  if (!done && typeof api.whenModule === "function") {
    api.whenModule(hostModuleId, function (exp) { install(exp); }, 8000);
  }
};
