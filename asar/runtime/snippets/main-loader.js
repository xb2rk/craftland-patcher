/* v2 asar-loader main-process bootstrap (prototype).
   Injected at background.js head by specs/loader.spec.json (anchor M1, design doc section 4.2).
   Fail-safe contract: any error -> identity/stock behavior; never throws into webpack code that follows.
   Deployed modules dir: <process.resourcesPath>/LocalData/Utilities/_patchmods/ (manifest.json + modules/*.js, optional DISABLE kill switch).
   Test override: globalThis.__patchmodsDir (prototype/unit tests only; see README.md). */
(function () {
  try {
    if (globalThis.__patchLoaderMainV2) return;
    var _log = function (m) {
      try {
        console.log("[patchmod] " + m);
      } catch (_) {}
    };
    var _wraps = [];
    var _loaded = new Set();
    /** @type {PatchmodApi} */
    var _api = {
      ctx: "main",
      loaderVersion: 1,
      stockPackage: null,
      manifest: null,
      resourcesPath: (typeof process !== "undefined" && process.resourcesPath) || null,
      localDataDir: null,
      modulesDir: null,
      fs: null,
      path: null,
      electron: null,
      log: function (id, msg) {
        _log(id + ": " + msg);
      },
      has: function (id) {
        return _loaded.has(id);
      },
      mark: function (id) {
        _loaded.add(id);
      },
      onProtocolWrap: function (fn) {
        if (typeof fn === "function") _wraps.push(fn);
      },
      wrapProtocol: function (h) {
        var out = h;
        for (var i = _wraps.length - 1; i >= 0; i--) {
          try {
            out = _wraps[i](out);
          } catch (e) {
            _log("protocol wrap failed: " + (e && e.message));
          }
        }
        return out;
      },
    };
    globalThis.__patchLoaderMainV2 = _api;
    try {
      _api.fs = require("fs");
      _api.path = require("path");
    } catch (e) {
      _log("main: fs/path unavailable, no-op (" + (e && e.message) + ")");
      return;
    }
    try {
      _api.electron = require("electron");
    } catch (_) {
      _api.electron = null;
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
      _log("main: no _patchmods manifest found, stock behavior");
      return;
    }
    _api.modulesDir = _dir;
    _api.localDataDir = _api.path.join(_dir, "..", "..");
    if (_api.fs.existsSync(_api.path.join(_dir, "DISABLE"))) {
      _log("main: DISABLE present, stock behavior");
      return;
    }
    var _manifest;
    try {
      _manifest = JSON.parse(_api.fs.readFileSync(_api.path.join(_dir, "manifest.json"), "utf8"));
    } catch (e) {
      _log("main: manifest unparseable, stock behavior (" + (e && e.message) + ")");
      return;
    }
    _api.manifest = _manifest;
    _api.stockPackage = _manifest.stockPackage || null;
    var _mods = (_manifest.modules || []).filter(function (m) {
      return m && m.file && m.contexts && m.contexts.indexOf("main") >= 0;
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
        _log("main: module " + _id + " failed: " + (e && e.message));
      }
    }
    _log("main: ready (" + _mods.length + " module(s) considered)");
    // Re-report on the next tick so the line also lands in the FE log
    // file after logger Init replaces console.* (see renderer snippet
    // for why userLog routing is needed: type "log" queue entries are
    // dropped by the FE transport, type "info" ones are not).
    setTimeout(function () {
      var _ready = "main: ready (" + _mods.length + " module(s) considered)";
      if (typeof console.userLog === "function") console.userLog("[patchmod] " + _ready);
      else _log(_ready);
    }, 0);
  } catch (e) {
    try {
      console.log("[patchmod] main loader error (stock behavior): " + (e && e.message));
    } catch (_) {}
  }
})();
