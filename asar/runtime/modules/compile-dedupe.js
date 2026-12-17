// compile-dedupe (v2 loader prototype): coalesce + memoize editor compile calls.
//
// Problem (live evidence): one UI save + Run triggers compiler spawns A
// (save-triggered), B (build-game), C (start-clients). A fires while the
// editor is still regenerating editorGen (symbol bad/missing), so the
// wrapper fields it as a full compile; B repeats the work. This module
// wraps the host class prototype:
//   - awaits any in-flight GenerateEditorLib before spawning, and
//   - coalesces concurrent identical calls + memoizes the last successful
//     call for the same input key within the session.
// Fail-safe: no host found / no key / any error -> original behavior.
//
// Binding (static spike, docs/dedupe-binding-spike.md): in current stock
// webpack module 26194 (editorview entry module) exports NOTHING (no
// a.d(t,{...})), so scanning its exports cannot find the host class. The
// host (class AV inside 26194, methods CallCompiler/GenerateEditorLib) is
// instantiated in 26194 during fz.Init and registered in the DI container
// (module 32492, exports.V) under the token from module 95228 (j_, the
// 71727 factory name "reserved.mod.ugclanguage"). Primary path therefore
// resolves that DI singleton instance (immediately if already registered,
// else via OnRegistered), patches its prototype, and keeps the old
// exports scan only as a fallback for other stock/harness shapes.
//
// Success detection: stock CallCompiler resolves Ha.rW (= null, module
// 89822) on exit-code 0 and Ha.zj / Ha.eo Error objects on failure, so
// null counts as success unless options.successValues pins exact values.
"use strict";
function findHostClass(exportsObj) {
  if (!exportsObj || (typeof exportsObj !== "object" && typeof exportsObj !== "function"))
    return null;
  var candidates = [];
  try {
    candidates.push(exportsObj.default);
  } catch (_) {}
  try {
    for (var k of Object.keys(exportsObj)) candidates.push(exportsObj[k]);
  } catch (_) {}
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
  // Stock sentinel (REA: Ha.rW === null, module 89822): success
  // resolves null; every failure path resolves an Error instance
  // (Ha.zj spawn failure, Ha.eo nonzero exit). Undefined or any
  // other shape is NOT success — memoizing it would pin a bogus
  // result for the session.
  return res === null;
}
function defaultKey(self, api) {
  try {
    var fs = api && api.fs;
    var path = api && api.path;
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
  } catch (_) {
    return null;
  }
}
/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return;
  if (typeof api.has === "function" && api.has("compile-dedupe")) return;
  var opts = {};
  try {
    var ms = (api.manifest && api.manifest.modules) || [];
    for (var m of ms) {
      if (m && m.id === "compile-dedupe") {
        opts = m.options || {};
        break;
      }
    }
  } catch (_) {}
  var hostModuleId = typeof opts.hostModuleId === "number" ? opts.hostModuleId : 26194;
  var diModuleId = typeof opts.diModuleId === "number" ? opts.diModuleId : 32492;
  var tokenModuleId = typeof opts.tokenModuleId === "number" ? opts.tokenModuleId : 95228;
  var tokenFactoryModuleId =
    typeof opts.tokenFactoryModuleId === "number" ? opts.tokenFactoryModuleId : 71727;
  var tokenName = typeof opts.tokenName === "string" ? opts.tokenName : "reserved.mod.ugclanguage";
  var whenTimeoutMs = typeof opts.whenTimeoutMs === "number" ? opts.whenTimeoutMs : 8000;
  var successValues = Array.isArray(opts.successValues) ? opts.successValues : null;
  // Diagnostic log: mirrors api.log to a temp file so install/timing
  // evidence survives DevTools attach timing (console lines emitted
  // before DevTools opens are lost). Fail-safe, measurement only.
  var dlogPath = null;
  var dlogFileLines = 0;
  function dlog(msg) {
    try {
      if (api.log) api.log("compile-dedupe", msg);
    } catch (_) {}
    try {
      if (dlogFileLines >= 1000) return; // hard cap: diagnostics must stay bounded
      var fs2 = api.fs || require("fs");
      var path2 = api.path || require("path");
      var os2 = require("os");
      if (!dlogPath) dlogPath = path2.join(os2.tmpdir(), "fc-compile-dedupe.log");
      fs2.appendFileSync(dlogPath, new Date().toISOString() + " " + msg + "\n");
      dlogFileLines++;
    } catch (_) {}
  }
  // One-shot latches: install-path events can repeat (retries, repeated
  // OnRegistered firings, multiple windows); log each event kind once.
  var armLogged = false,
    firedLogged = false,
    installLogged = false,
    initLogged = false;
  var lastTimingMsg = "",
    lastTimingLogAt = 0;
  function logTiming(ms, failed) {
    var msg = "GenerateEditorLib took " + ms + "ms" + (failed ? " FAILED" : " ok");
    var nowMs = Date.now();
    if (msg === lastTimingMsg && nowMs - lastTimingLogAt < 5000) return;
    lastTimingMsg = msg;
    lastTimingLogAt = nowMs;
    dlog(msg);
  }
  var installed = false;
  var diArmed = false;
  // Webpack require() creates a cache entry before looking the factory up
  // and throws if it is absent (poisoning later requires), so in the real
  // loader only require() a module whose factory is already in wr.m. The
  // harness stub has no wr, where plain requireModule is the only signal.
  function hasFactory(id) {
    try {
      if (api.wr && api.wr.m) return !!api.wr.m[id];
    } catch (_) {}
    return true;
  }
  function safeRequire(id) {
    if (!hasFactory(id)) return null;
    return api.requireModule(id);
  }
  function installOnProto(proto, via) {
    try {
      if (!proto || typeof proto.CallCompiler !== "function") return false;
      if (proto.CallCompiler.__patchmodDedupe) {
        installed = true;
        return true;
      }
      var origCall = proto.CallCompiler;
      var origGen = typeof proto.GenerateEditorLib === "function" ? proto.GenerateEditorLib : null;
      var inflight = null;
      var lastGood = null;
      var regenP = null;
      if (origGen) {
        proto.GenerateEditorLib = function () {
          var t0 = Date.now();
          var p = origGen.apply(this, arguments);
          if (p && typeof p.then === "function") {
            regenP = p;
            var clear = function () {
              if (regenP === p) regenP = null;
            };
            p.then(clear, clear);
            // Timing probe (measurement only): quantifies the JS-side
            // editorGen regeneration cost (14-section header/symbol
            // generation in editorLibGenerator) per compile/UI save.
            p.then(
              function () {
                logTiming(Date.now() - t0);
              },
              function () {
                logTiming(Date.now() - t0, true);
              },
            );
          }
          return p;
        };
      }
      proto.CallCompiler = async function () {
        var self = this;
        var args = arguments;
        if (regenP) {
          try {
            await regenP;
          } catch (_) {}
        }
        var childOptions = args[2];
        var kind = childOptions?.env?.FCC_BUILD_KIND;
        var project = childOptions?.cwd?.split(/[\\/]/).filter(Boolean).pop()?.toLowerCase();
        var strictPreview = kind === "preview" && childOptions?.env?.FCC_PHASE310_ONLY === "1" &&
          (project === "plantsvszombiesfcc" || project === "digapet");
        if (
          kind === "publish" ||
          kind === "build" ||
          strictPreview ||
          (Array.isArray(args[1]) && args[1].includes("-c"))
        ) {
          lastGood = null;
          return origCall.apply(self, args);
        }
        var key = null;
        try {
          key = typeof opts.keyFn === "function" ? opts.keyFn(self, api) : defaultKey(self, api);
        } catch (_) {
          key = null;
        }
        if (key !== null) {
          if (inflight && inflight.key === key) return inflight.promise;
          if (lastGood && lastGood.key === key) return lastGood.result;
        }
        var raw = origCall.apply(self, args);
        // Heartbeat: a cold compile leaves the editor silent for
        // 60s+ (no log lines exist for the wait phase). Emit a
        // console heartbeat every heartbeatMs (default 10s, 0=off)
        // so progress is visible in the editor console/FE log.
        var heartbeatMs =
          typeof opts.heartbeatMs === "number" && opts.heartbeatMs > 0 ? opts.heartbeatMs : 10000;
        var hbTimer = null;
        var hbStart = Date.now();
        if (heartbeatMs > 0 && typeof setInterval === "function") {
          hbTimer = setInterval(function () {
            try {
              console.log(
                "[patchmod] compile-dedupe: compiling... " +
                  Math.round((Date.now() - hbStart) / 1000) +
                  "s",
              );
            } catch (_) {}
          }, heartbeatMs);
          if (hbTimer && typeof hbTimer.unref === "function") hbTimer.unref();
        }
        var tracked = (async function () {
          try {
            var res = await raw;
            if (isSuccessResult(res, successValues) && key !== null)
              lastGood = { key: key, result: res };
            return res;
          } finally {
            if (hbTimer) clearInterval(hbTimer);
          }
        })();
        if (key !== null) inflight = { key: key, promise: tracked };
        try {
          return await tracked;
        } finally {
          if (inflight && inflight.promise === tracked) inflight = null;
        }
      };
      proto.CallCompiler.__patchmodDedupe = true;
      installed = true;
      if (typeof api.mark === "function") api.mark("compile-dedupe");
      if (!installLogged) {
        installLogged = true;
        dlog("installed via=" + via + " hostModule=" + hostModuleId);
      }
      return true;
    } catch (_) {
      return false;
    }
  }
  function installFromInstance(inst) {
    try {
      if (!inst || (typeof inst !== "object" && typeof inst !== "function")) return false;
      return installOnProto(Object.getPrototypeOf(inst), "di-instance");
    } catch (_) {
      return false;
    }
  }
  function installFromExports(exp) {
    var HostClass = findHostClass(exp);
    if (!HostClass) return false;
    return installOnProto(HostClass.prototype, "exports-scan");
  }
  // Primary binding: DI container (32492.V) + ugclanguage token (95228.j_).
  // Returns true when installed now or armed on OnRegistered for the
  // registration that happens during module 26194 execution (fz.Init).
  function tryDI() {
    if (installed || diArmed) return true;
    var container = null;
    var token = null;
    try {
      var diExp = safeRequire(diModuleId);
      container = diExp && diExp.V;
    } catch (_) {
      return false;
    }
    if (!container || typeof container.Get !== "function") return false;
    try {
      var tokExp = safeRequire(tokenModuleId);
      token = tokExp && tokExp.j_;
    } catch (_) {}
    if (token === undefined || token === null) {
      try {
        var fExp = safeRequire(tokenFactoryModuleId);
        if (fExp && typeof fExp.f === "function") token = fExp.f(tokenName);
      } catch (_) {}
    }
    if (token === undefined || token === null) return false;
    try {
      if (installFromInstance(container.Get(token))) return true;
    } catch (_) {}
    try {
      var reg = container.OnRegistered;
      if (reg && typeof reg.Listen === "function") {
        diArmed = true;
        if (!armLogged) {
          armLogged = true;
          dlog("DI armed (OnRegistered), waiting for ugclanguage registration");
        }
        reg.Listen(function (tok) {
          try {
            if (tok !== undefined && tok !== null && tok !== token) {
              try {
                if (String(tok) !== String(token)) return;
              } catch (_) {
                return;
              }
            }
            if (!firedLogged) {
              firedLogged = true;
              dlog("DI OnRegistered fired for ugclanguage token");
            }
            if (!installFromInstance(container.Get(token)) && !installed) {
              if (api.log) dlog("DI install attempt failed; will retry");
              startInstallRetry();
            }
          } catch (_) {
            try {
              startInstallRetry();
            } catch (_) {}
          }
        });
        return true;
      }
    } catch (_) {
      diArmed = false;
    }
    return false;
  }
  function scheduleExports() {
    if (typeof api.whenModule !== "function") return;
    try {
      api.whenModule(
        hostModuleId,
        function (exp) {
          if (installed || diArmed) return;
          if (tryDI()) return;
          installFromExports(exp);
        },
        whenTimeoutMs,
      );
    } catch (_) {}
  }
  // Bounded install retry: webpack chunk merging is asynchronous, so a
  // one-shot install attempt at module load can lose the race (DI/token
  // factories not merged yet, registration not fired) and previously
  // gave up silently with no log. Retry DI + exports scan every 500ms
  // for up to 60s; each attempt is cheap (safeRequire only touches
  // already-merged factories). Stops as soon as installed.
  var retryTimer = null;
  function startInstallRetry() {
    if (installed || retryTimer) return;
    var tries = 0;
    try {
      retryTimer = setInterval(function () {
        tries++;
        try {
          if (installed) {
            clearInterval(retryTimer);
            retryTimer = null;
            return;
          }
          tryDI();
          if (!installed) {
            try {
              installFromExports(safeRequire(hostModuleId));
            } catch (_) {}
          }
          if (installed) {
            clearInterval(retryTimer);
            retryTimer = null;
            return;
          }
          if (tries >= 120) {
            clearInterval(retryTimer);
            retryTimer = null;
            if (api.log) dlog("install retry exhausted (60s), staying unpatched");
          }
        } catch (_) {}
      }, 500);
      if (retryTimer && typeof retryTimer.unref === "function") retryTimer.unref();
    } catch (_) {}
  }
  var done = false;
  try {
    done = tryDI();
  } catch (_) {}
  if (!installed) {
    if (!initLogged) {
      initLogged = true;
      dlog("initial install attempt did not patch host (done=" + done + "); retrying");
    }
    try {
      installFromExports(safeRequire(hostModuleId));
    } catch (_) {}
    if (!installed) {
      scheduleExports();
      startInstallRetry();
    }
  }
};
