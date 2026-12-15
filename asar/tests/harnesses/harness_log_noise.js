"use strict";
// harness-inputs: embedded
// harness-set: production
// log-noise: FE logger queue filter for Unity missing-script warnings.
//
// Finding (2026-12-15, traced on the installed candidate + FE logs):
// the shipped filters (ignoreUnityLog for Unity print/printErr, the
// userLogWarning assignment guard, the HandleLogMsg locKey/locParams
// guard) do NOT cover the dominant emission path. The Unity WebGL
// framework dispatches engine warnings by type: type 2 (warning) goes
// to a DIRECT global console.warn(str) call in the framework glue
// (EditorApp.framework.js / GameApp.framework.js, switch on message
// type), bypassing Module.printErr and every bridge/userLog guard.
// The FE logger Init replaces console.warn with a queueing function;
// filtering there is the one choke point covering every caller, for
// both DevTools output and the FE log file (parseLog Reports after
// the passthrough call, so a loader-side console.warn wrapper alone
// would not clean the file).
//
// This embedded guard evals the stock and patched console.warn
// replacement texts (copies of the log-noise.spec.json EGD entry
// find/replace; refresh by hand if the spec changes) against stubs.
const assert = require("node:assert/strict");

const STOCK =
  'console.warn=function(){0!=t.enableDevWarning&&(t.enquePending([...arguments],r,"warn",u.FY.WARNING,!1,!1,u.nh.SYSTEM),t.triggerPendingLog())}';
const PATCHED =
  'console.warn=function(){if([...arguments].some(_a=>"string"==typeof _a&&_a.includes("is missing!")))return;0!=t.enableDevWarning&&(t.enquePending([...arguments],r,"warn",u.FY.WARNING,!1,!1,u.nh.SYSTEM),t.triggerPendingLog())}';

function install(text) {
  const queued = [];
  let triggered = 0;
  const t = {
    enableDevWarning: 1,
    enquePending: (...a) => queued.push(a),
    triggerPendingLog: () => triggered++,
  };
  const r = () => {};
  const u = { FY: { WARNING: "WARNING" }, nh: { SYSTEM: "SYSTEM" } };
  const make = new Function("t", "r", "u", '"use strict"; return (' + text + ");");
  const fn = make(t, r, u);
  return { fn, queued, t, triggered: () => triggered };
}

const MISSING =
  "The referenced script (COW.GamePlay.PlayerAudioComponent) on this Behaviour is missing!";

// Stock: queues everything (documents the bypass).
{
  const { fn, queued } = install(STOCK);
  fn(MISSING);
  assert.equal(queued.length, 1, "stock console.warn replacement must queue (bypass reproduction)");
  console.log("ok: stock queues missing-script warning (bypass reproduced)");
}

// Patched: drops missing-script in any string argument.
{
  const { fn, queued } = install(PATCHED);
  fn(MISSING);
  fn("WARNING:", MISSING);
  fn("prefix", "x is missing! y");
  assert.equal(queued.length, 0, "patched must drop is-missing warnings in any arg");
  console.log("ok: patched drops is-missing warnings in any string arg");
}

// Patched: unrelated warnings and non-string args still pass; the
// enableDevWarning gate is preserved.
{
  const { fn, queued, t } = install(PATCHED);
  fn("load respackage abc https://example.invalid/x");
  fn(123, { a: 1 });
  assert.equal(queued.length, 2, "unrelated warnings must still queue");
  t.enableDevWarning = 0;
  fn("hello");
  assert.equal(queued.length, 2, "enableDevWarning=0 gate must be preserved");
  console.log("ok: patched keeps unrelated warnings and the enableDevWarning gate");
}

console.log("HARNESS log-noise PASS");
