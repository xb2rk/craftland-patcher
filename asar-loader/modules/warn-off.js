// warn-off (v2 loader prototype): external replacement for asar-patches/specs/warn-off.spec.json.
// Stock static spec replaced, in common~E and gameview copies of module 93161:
//   console.warn("Send UpdateResourceByData to Unity", e.name, e.uuid, e.type, e.data?.substring(0, 64)) -> void 0
// Equivalent console-level filter: drop console.warn calls whose first argument is
// exactly that string, pass everything else through untouched. One global filter
// covers every present/future copy and window where this loader is installed.
"use strict";
module.exports = function (api) {
  if (!api || api.ctx !== "renderer") return; // context guard: renderer-only
  if (typeof api.has === "function" && api.has("warn-off")) return; // idempotent
  const origWarn = (api.origConsole && api.origConsole.warn) || console.warn;
  if (typeof origWarn !== "function") return; // feature-detect: nothing to wrap
  if (origWarn.__patchmodWarnOff) { if (typeof api.mark === "function") api.mark("warn-off"); return; }
  const wrapped = function (...args) {
    if (args[0] === "Send UpdateResourceByData to Unity") return undefined;
    return origWarn.apply(this, args);
  };
  wrapped.__patchmodWarnOff = true;
  wrapped.__patchmodOrig = origWarn;
  console.warn = wrapped;
  // Mark only after a successful install (loader also auto-marks on normal return
  // and rolls the mark back if this function throws).
  if (typeof api.mark === "function") api.mark("warn-off");
};
