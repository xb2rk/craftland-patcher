// warn-off: external replacement for asar-patches/specs/warn-off.spec.json.
// Stock static spec replaced, in common~E and gameview copies of module 93161:
//   console.warn("Send UpdateResourceByData to Unity", e.name, e.uuid, e.type, e.data?.substring(0, 64)) -> void 0
// Console-level filter: drop calls whose first argument is exactly that
// string. ALSO drop the FE-rewrapped form: the FE log Init (common~EGD)
// replaces console.warn AFTER this module installs (capturing this wrapper
// as its passthrough) and parseLog re-invokes it as
// ("WARNING:", "Send UpdateResourceByData to Unity", ...) - verified live
// 2026-12-12 via DevTools stack traces. Note the FE also writes its log
// file via electronLogModule.Report independently of console output, so
// suppressing FE-file lines still requires the static warn-off spec in
// the combined production asar; this module only silences the console
// duplicate. One global filter covers every present/future copy.
"use strict";
/** @param {PatchmodApi} api */
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return; // context guard: renderer-only
  if (typeof api.has === "function" && api.has("warn-off")) return; // idempotent
  /** @type {any} */
  const origWarn = (api.origConsole && api.origConsole.warn) || console.warn;
  if (typeof origWarn !== "function") return; // feature-detect: nothing to wrap
  if (origWarn.__patchmodWarnOff) {
    if (typeof api.mark === "function") api.mark("warn-off");
    return;
  }
  const wrapped = function (...args) {
    if (args[0] === "Send UpdateResourceByData to Unity") return undefined;
    // FE-rewrapped form (see header): parseLog calls the captured original
    // as ("WARNING:", ...originalArgs).
    if (args[0] === "WARNING:" && args[1] === "Send UpdateResourceByData to Unity")
      return undefined;
    return origWarn.apply(this, args);
  };
  wrapped.__patchmodWarnOff = true;
  wrapped.__patchmodOrig = origWarn;
  console.warn = wrapped;
  // Mark only after a successful install (loader also auto-marks on normal return
  // and rolls the mark back if this function throws).
  if (typeof api.mark === "function") api.mark("warn-off");
};
