/* v2 asar-loader renderer bootstrap (prototype).
   Injected at editorview entry head by specs/loader.spec.json (anchor R1, design doc section 4.3).
   Seeds a capture chunk so external renderer modules load synchronously during
   webpack chunk processing, before the entry module executes. Fail-safe: any
   error -> stock behavior; never throws into webpack code that follows.
   Sync resolution ladder (async ipcRenderer fallback intentionally unused: modules
   must install before entry execution): globalThis.__patchmodsDir (tests) ->
   process.resourcesPath/LocalData/Utilities/_patchmods -> __dirname up to app.asar + LocalData/Utilities/_patchmods. */
(function () {
  try {
    if (globalThis.__patchLoaderRendererV2) return;
    var _log = function (m) {
      try {
        console.log("[patchmod] " + m);
      } catch (_) {}
    };
    var _orig = { warn: console.warn, log: console.log, error: console.error };
    var _loaded = new Set();
    /** @type {PatchmodApi} */
    var _api = {
      ctx: "renderer",
      loaderVersion: 1,
      stockPackage: null,
      manifest: null,
      globalThis: globalThis,
      wr: undefined,
      fs: null,
      path: null,
      ipcRenderer: null,
      resourcesPath: (typeof process !== "undefined" && process.resourcesPath) || null,
      localDataDir: null,
      modulesDir: null,
      origConsole: _orig,
      log: function (id, msg) {
        _log(id + ": " + msg);
      },
      has: function (id) {
        return _loaded.has(id);
      },
      mark: function (id) {
        _loaded.add(id);
      },
      requireModule: function (id) {
        if (typeof _api.wr !== "function")
          throw new Error("webpack require (__patchWR) unavailable");
        return _api.wr(id);
      },
      whenModule: function (id, fn, timeoutMs) {
        var _timeout = typeof timeoutMs === "number" && timeoutMs > 0 ? timeoutMs : 5000;
        var _try = function () {
          try {
            if (typeof _api.wr === "function" && _api.wr.m && _api.wr.m[id]) {
              fn(_api.wr(id));
              return true;
            }
          } catch (e) {
            _log("whenModule " + id + " failed: " + (e && e.message));
            return true;
          }
          return false;
        };
        if (_try()) return true;
        var _start = Date.now(),
          _iv = null;
        try {
          _iv = setInterval(function () {
            if (_try()) {
              clearInterval(_iv);
              return;
            }
            if (Date.now() - _start >= _timeout) {
              clearInterval(_iv);
              _log("whenModule " + id + " timed out, stock behavior");
            }
          }, 50);
        } catch (e) {
          _log("whenModule " + id + " polling unavailable: " + (e && e.message));
          return false;
        }
        return true;
      },
    };
    globalThis.__patchLoaderRendererV2 = _api;
    var _loadModules = function () {
      try {
        try {
          _api.fs = require("fs");
          _api.path = require("path");
        } catch (e) {
          _log("renderer: fs/path unavailable, no-op (" + (e && e.message) + ")");
          return;
        }
        try {
          var _el = require("electron");
          _api.ipcRenderer = (_el && _el.ipcRenderer) || null;
        } catch (_) {
          _api.ipcRenderer = null;
        }
        var _dir = null,
          _cands = [];
        if (typeof globalThis.__patchmodsDir === "string" && globalThis.__patchmodsDir)
          _cands.push(globalThis.__patchmodsDir);
        if (_api.resourcesPath)
          _cands.push(_api.path.join(_api.resourcesPath, "LocalData", "Utilities", "_patchmods"));
        if (typeof __dirname === "string") {
          var _idx = __dirname.indexOf("app.asar");
          if (_idx > 0)
            _cands.push(
              _api.path.join(__dirname.slice(0, _idx), "LocalData", "Utilities", "_patchmods"),
            );
        }
        for (var _ci = 0; _ci < _cands.length; _ci++) {
          try {
            if (_api.fs.existsSync(_api.path.join(_cands[_ci], "manifest.json"))) {
              _dir = _cands[_ci];
              break;
            }
          } catch (_) {}
        }
        if (!_dir) {
          _log("renderer: no _patchmods manifest found, stock behavior");
          return;
        }
        _api.modulesDir = _dir;
        _api.localDataDir = _api.path.join(_dir, "..", "..");
        if (_api.fs.existsSync(_api.path.join(_dir, "DISABLE"))) {
          _log("renderer: DISABLE present, stock behavior");
          return;
        }
        var _t0 = Date.now(),
          _manifest;
        try {
          _manifest = JSON.parse(
            _api.fs.readFileSync(_api.path.join(_dir, "manifest.json"), "utf8"),
          );
        } catch (e) {
          _log("renderer: manifest unparseable, stock behavior (" + (e && e.message) + ")");
          return;
        }
        if (Date.now() - _t0 > 200) {
          _log("renderer: manifest read exceeded 200ms budget, stock behavior");
          return;
        }
        _api.manifest = _manifest;
        _api.stockPackage = _manifest.stockPackage || null;
        var _mods = (_manifest.modules || []).filter(function (m) {
          return m && m.file && m.contexts && m.contexts.indexOf("renderer") >= 0;
        });
        for (var _mi = 0; _mi < _mods.length; _mi++) {
          var _m = _mods[_mi],
            _id = _m.id || _m.file,
            _file = _api.path.resolve(_dir, _m.file);
          if (_loaded.has(_id)) continue;
          try {
            var _fn = require(_file);
            if (typeof _fn !== "function") throw new Error("module does not export a function");
            _fn(_api);
            _loaded.add(_id);
          } catch (e) {
            _loaded.delete(_id);
            _log("renderer: module " + _id + " failed: " + (e && e.message));
          }
        }
        _log("renderer: ready (" + _mods.length + " module(s) considered, wr=" + !!_api.wr + ")");
        // Re-report on the next tick: by then the FE logger Init has
        // replaced console.* with its queueing versions. Route through
        // console.userLog when present (queue type "info"), because
        // console.log queue entries (type "log") never reach the FE
        // log file - the transport drops them (verified on 2026-12-15:
        // zero [patchmod] lines in a full day of FE logs while the
        // loader demonstrably ran). The immediate line above, emitted
        // from the capture callback before entry execution, only ever
        // reaches the pre-Init console.
        setTimeout(function () {
          var _ready =
            "renderer: ready (" + _mods.length + " module(s) considered, wr=" + !!_api.wr + ")";
          if (typeof console.userLog === "function") console.userLog("[patchmod] " + _ready);
          else _log(_ready);
        }, 0);
      } catch (e) {
        _log("renderer loader error (stock behavior): " + (e && e.message));
      }
    };
    (globalThis.webpackChunkFE = globalThis.webpackChunkFE || []).push([
      [987654],
      {},
      function (a) {
        globalThis.__patchWR = a;
        _api.wr = a;
        try {
          _loadModules();
        } catch (e) {
          _log("renderer capture callback failed (stock behavior): " + (e && e.message));
        }
      },
    ]);
  } catch (e) {
    try {
      console.log("[patchmod] renderer loader error (stock behavior): " + (e && e.message));
    } catch (_) {}
  }
})();
