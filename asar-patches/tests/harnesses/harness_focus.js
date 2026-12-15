"use strict";
// harness-inputs: extracted
// harness-set: production
const assert = require("node:assert/strict");
const vm = require("node:vm");
const { readExtracted, cut } = require("./_lib");
const editor = readExtracted("js/editorview.fb057455.js");
const spans = readExtracted("js/common~EGD.b50e4727.js");
for (const s of [
  "fc-trial-build.jsonl",
  "__fcFocusProbe",
  "empty-hud",
  "__fcAutoPending",
  "EditorGen",
])
  assert(editor.includes(s), s);
for (const s of ["exportMainScene", "resourceExport", "atlas", "packScene", "compile"])
  assert(spans.includes(s), s);
const probe = cut(
  editor,
  "(()=>{\nif(typeof window==='undefined'||typeof document==='undefined'||globalThis.__fcFocusProbe",
  "(()=>{var e={106:",
);
let now = 1000,
  tick,
  frame,
  cleared = false;
const listeners = {},
  events = [];
const addEventListener = (name, callback) => {
  listeners[name] = callback;
};
const context = {
  Date: { now: () => now },
  window: {
    addEventListener,
    requestAnimationFrame: (f) => {
      frame = f;
    },
  },
  document: { hidden: false, hasFocus: () => !context.document.hidden, addEventListener },
  __fcTrialTime: (phase, t, ok, types) => events.push({ phase, ...types }),
  setInterval: (f) => {
    tick = f;
    return 1;
  },
  clearInterval: () => {
    cleared = true;
  },
};
vm.runInNewContext(probe, context);
context.__fcFocusProbe();
now += 1000;
tick();
frame();
context.document.hidden = true;
listeners.blur();
listeners.visibilitychange();
now += 4000;
tick();
assert.equal(events.at(-1).gap, 4000);
assert.equal(events.at(-1).frameAge, 4000);
assert.equal(events.at(-1).hidden, true);
context.document.hidden = false;
listeners.focus();
assert.equal(events.at(-1).focused, true);
now += 180001;
tick();
assert(cleared);
console.log("PASS RC3 focus, visibility, frame gap and build markers");
